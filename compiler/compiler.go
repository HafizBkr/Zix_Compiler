// Package compiler traduit l'AST Zix en bytecode pour la VM.
//
// Backend compilé (interprété par la VM). Gère : expressions, variables globales
// et locales, if/else, tableaux, print, et les FONCTIONS (appels, variables
// locales, return) via une table des symboles à portées et des scopes de
// compilation. Non géré : while/for, structs, maps, énums, emprunts, closures
// sur des variables locales externes (erreur claire).
package compiler

import (
	"fmt"

	"hafizbkrcompiler/ast"
	"hafizbkrcompiler/code"
	"hafizbkrcompiler/object"
)

// Bytecode : instructions du programme principal + table de constantes.
type Bytecode struct {
	Instructions code.Instructions
	Constants    []object.Object
}

// --- table des symboles (portées) ----------------------------------------

type symbolScope string

const (
	globalScope symbolScope = "GLOBAL"
	localScope  symbolScope = "LOCAL"
)

type symbol struct {
	Name  string
	Scope symbolScope
	Index int
	IsRef bool // paramètre référence (pointeur) : lecture déréférencée, écriture write-through
}

type symbolTable struct {
	outer   *symbolTable
	store   map[string]symbol
	numDefs int
}

func newSymbolTable() *symbolTable { return &symbolTable{store: map[string]symbol{}} }

func newEnclosed(outer *symbolTable) *symbolTable {
	s := newSymbolTable()
	s.outer = outer
	return s
}

func (s *symbolTable) define(name string) symbol {
	sym := symbol{Name: name, Index: s.numDefs}
	if s.outer == nil {
		sym.Scope = globalScope
	} else {
		sym.Scope = localScope
	}
	s.store[name] = sym
	s.numDefs++
	return sym
}

func (s *symbolTable) defineRef(name string) symbol {
	sym := s.define(name)
	sym.IsRef = true
	s.store[name] = sym
	return sym
}

// resolve renvoie le symbole et un booléen "variable libre" (définie dans une
// portée de fonction externe — non supporté sans closures).
func (s *symbolTable) resolve(name string) (symbol, bool, bool) {
	sym, ok := s.store[name]
	if ok {
		return sym, true, false
	}
	if s.outer != nil {
		sym, found, _ := s.outer.resolve(name)
		if !found {
			return sym, false, false
		}
		// Trouvé dans une portée externe : libre si locale.
		free := sym.Scope == localScope
		return sym, true, free
	}
	return sym, false, false
}

// --- scopes de compilation (un flux d'instructions par fonction) ----------

type compScope struct {
	instructions code.Instructions
	lastOp       code.Opcode
}

// loopCtx : contexte d'une boucle pour break/continue (sauts à corriger).
type loopCtx struct {
	continueJumps []int // `continue` -> condition (while) ou incrément (for)
	breakJumps    []int // `break` -> fin de boucle
}

// Compiler accumule le bytecode.
type Compiler struct {
	constants  []object.Object
	symbols    *symbolTable
	scopes     []compScope
	scopeIndex int
	loops      []*loopCtx
	loopID     int                               // pour nommer les variables cachées des boucles for
	structs    map[string]*ast.StructDeclaration // pour l'ordre des champs
	enums      map[string]bool                   // Nom.MEMBRE -> chaîne
}

// New crée un compilateur vide.
func New() *Compiler {
	return &Compiler{
		symbols: newSymbolTable(),
		scopes:  []compScope{{}},
		structs: map[string]*ast.StructDeclaration{},
		enums:   map[string]bool{},
	}
}

// Bytecode renvoie le code du programme principal.
func (c *Compiler) Bytecode() *Bytecode {
	return &Bytecode{Instructions: c.current().instructions, Constants: c.constants}
}

func (c *Compiler) current() *compScope { return &c.scopes[c.scopeIndex] }

func (c *Compiler) addConstant(obj object.Object) int {
	c.constants = append(c.constants, obj)
	return len(c.constants) - 1
}

func (c *Compiler) emit(op code.Opcode, operands ...int) int {
	ins := code.Make(op, operands...)
	s := c.current()
	pos := len(s.instructions)
	s.instructions = append(s.instructions, ins...)
	s.lastOp = op
	return pos
}

func (c *Compiler) patchJump(pos int) {
	code.PutUint16(c.current().instructions, pos+1, uint16(len(c.current().instructions)))
}

func (c *Compiler) enterScope() {
	c.scopes = append(c.scopes, compScope{})
	c.scopeIndex++
	c.symbols = newEnclosed(c.symbols)
}

func (c *Compiler) leaveScope() code.Instructions {
	ins := c.current().instructions
	c.scopes = c.scopes[:len(c.scopes)-1]
	c.scopeIndex--
	c.symbols = c.symbols.outer
	return ins
}

// --- compilation ----------------------------------------------------------

// Compile traduit un programme entier.
func (c *Compiler) Compile(program *ast.Program) error {
	c.registerTypes(program) // structs/énums connus avant usage
	for _, s := range program.Statements {
		if err := c.stmt(s); err != nil {
			return err
		}
	}
	return nil
}

// registerTypes enregistre structures et énums (déclarées avant usage).
func (c *Compiler) registerTypes(program *ast.Program) {
	var walk func([]ast.Statement)
	walk = func(stmts []ast.Statement) {
		for _, s := range stmts {
			switch n := s.(type) {
			case *ast.StructDeclaration:
				c.structs[n.Name] = n
			case *ast.EnumDeclaration:
				c.enums[n.Name] = true
			case *ast.FunctionDeclaration:
				walk(n.Body.Statements)
			}
		}
	}
	walk(program.Statements)
}

func (c *Compiler) stmt(s ast.Statement) error {
	switch n := s.(type) {
	case *ast.VariableDeclaration:
		if err := c.expr(n.Value); err != nil {
			return err
		}
		sym := c.symbols.define(n.Name)
		c.emitStore(sym)
	case *ast.AssignStatement:
		if err := c.expr(n.Value); err != nil {
			return err
		}
		sym, ok, _ := c.symbols.resolve(n.Name)
		if !ok {
			return fmt.Errorf("undefined variable: %s", n.Name)
		}
		if sym.IsRef { // écriture à travers la référence (write-through)
			c.emit(code.OpGetLocal, sym.Index) // pousse le pointeur
			c.emit(code.OpSetPtr)
		} else {
			c.emitStore(sym)
		}
	case *ast.ExpressionStatement:
		if err := c.expr(n.Expression); err != nil {
			return err
		}
		c.emit(code.OpPop) // l'instruction-expression ne laisse rien sur la pile
	case *ast.ReturnStatement:
		if n.Value == nil {
			c.emit(code.OpReturn)
			return nil
		}
		if err := c.expr(n.Value); err != nil {
			return err
		}
		c.emit(code.OpReturnValue)
	case *ast.IfStatement:
		return c.compileIf(n)
	case *ast.WhileStatement:
		return c.compileWhile(n)
	case *ast.ForStatement:
		return c.compileFor(n)
	case *ast.BreakStatement:
		if len(c.loops) == 0 {
			return fmt.Errorf("'break' outside a loop")
		}
		lc := c.loops[len(c.loops)-1]
		lc.breakJumps = append(lc.breakJumps, c.emit(code.OpJump, 9999))
	case *ast.ContinueStatement:
		if len(c.loops) == 0 {
			return fmt.Errorf("'continue' outside a loop")
		}
		lc := c.loops[len(c.loops)-1]
		lc.continueJumps = append(lc.continueJumps, c.emit(code.OpJump, 9999))
	case *ast.FunctionDeclaration:
		return c.compileFunc(n)
	case *ast.StructDeclaration, *ast.EnumDeclaration:
		// Types enregistrés en pré-passe ; rien à émettre.
	case *ast.FieldAssignStatement:
		if err := c.expr(n.Target); err != nil {
			return err
		}
		if err := c.expr(n.Value); err != nil {
			return err
		}
		c.emit(code.OpSetField, c.addConstant(&object.String{Value: n.Field}))
	default:
		return fmt.Errorf("statement not supported by the VM backend: %T", s)
	}
	return nil
}

func (c *Compiler) patchTo(pos, target int) {
	code.PutUint16(c.current().instructions, pos+1, uint16(target))
}

func (c *Compiler) here() int { return len(c.current().instructions) }

func (c *Compiler) emitLoad(sym symbol) {
	if sym.Scope == globalScope {
		c.emit(code.OpGetGlobal, sym.Index)
	} else {
		c.emit(code.OpGetLocal, sym.Index)
	}
}

func (c *Compiler) compileWhile(n *ast.WhileStatement) error {
	startPos := c.here()
	if err := c.expr(n.Condition); err != nil {
		return err
	}
	jumpFalse := c.emit(code.OpJumpFalse, 9999)
	c.loops = append(c.loops, &loopCtx{})
	if err := c.block(n.Body); err != nil {
		return err
	}
	lc := c.loops[len(c.loops)-1]
	c.loops = c.loops[:len(c.loops)-1]
	for _, cp := range lc.continueJumps {
		c.patchTo(cp, startPos) // continue -> ré-évalue la condition
	}
	c.emit(code.OpJump, startPos) // reboucle vers la condition
	c.patchJump(jumpFalse)        // condition fausse -> ici (fin)
	for _, bp := range lc.breakJumps {
		c.patchJump(bp)
	}
	return nil
}

// compileFor désucre `for v in it` en une boucle indexée :
//
//	$iter = it ; $idx = 0 ; while $idx < len($iter) { v = $iter[$idx]; <body>; $idx++ }
func (c *Compiler) compileFor(n *ast.ForStatement) error {
	c.loopID++
	id := fmt.Sprintf("%d", c.loopID)

	iterSym := c.symbols.define("$iter" + id)
	if err := c.expr(n.Iterable); err != nil {
		return err
	}
	c.emitStore(iterSym)

	idxSym := c.symbols.define("$idx" + id)
	c.emit(code.OpConstant, c.addConstant(&object.Integer{Value: 0}))
	c.emitStore(idxSym)

	startPos := c.here()
	// condition : $idx < len($iter)  ==  len($iter) > $idx
	c.emitLoad(iterSym)
	c.emit(code.OpLen)
	c.emitLoad(idxSym)
	c.emit(code.OpGreater)
	jumpFalse := c.emit(code.OpJumpFalse, 9999)

	// v = $iter[$idx]
	vSym := c.symbols.define(n.Var)
	c.emitLoad(iterSym)
	c.emitLoad(idxSym)
	c.emit(code.OpIndex)
	c.emitStore(vSym)

	c.loops = append(c.loops, &loopCtx{})
	if err := c.block(n.Body); err != nil {
		return err
	}
	lc := c.loops[len(c.loops)-1]
	c.loops = c.loops[:len(c.loops)-1]

	incrPos := c.here()
	for _, cp := range lc.continueJumps {
		c.patchTo(cp, incrPos) // continue -> incrément
	}
	// $idx = $idx + 1
	c.emitLoad(idxSym)
	c.emit(code.OpConstant, c.addConstant(&object.Integer{Value: 1}))
	c.emit(code.OpAdd)
	c.emitStore(idxSym)
	c.emit(code.OpJump, startPos)
	c.patchJump(jumpFalse)
	for _, bp := range lc.breakJumps {
		c.patchJump(bp)
	}
	return nil
}

func (c *Compiler) emitStore(sym symbol) {
	if sym.Scope == globalScope {
		c.emit(code.OpSetGlobal, sym.Index)
	} else {
		c.emit(code.OpSetLocal, sym.Index)
	}
}

func (c *Compiler) compileFunc(n *ast.FunctionDeclaration) error {
	sym := c.symbols.define(n.Name) // défini d'abord (récursion)
	c.enterScope()
	for _, p := range n.Parameters {
		if p.Ref {
			c.symbols.defineRef(p.Name)
		} else {
			c.symbols.define(p.Name)
		}
	}
	for _, s := range n.Body.Statements {
		if err := c.stmt(s); err != nil {
			return err
		}
	}
	if last := c.current().lastOp; last != code.OpReturnValue && last != code.OpReturn {
		c.emit(code.OpReturn)
	}
	numLocals := c.symbols.numDefs
	instructions := c.leaveScope()
	fn := &object.CompiledFunction{Instructions: instructions, NumLocals: numLocals, NumParams: len(n.Parameters)}
	c.emit(code.OpConstant, c.addConstant(fn))
	c.emitStore(sym)
	return nil
}

func (c *Compiler) compileIf(n *ast.IfStatement) error {
	if err := c.expr(n.Condition); err != nil {
		return err
	}
	jumpFalse := c.emit(code.OpJumpFalse, 9999)
	if err := c.block(n.Consequence); err != nil {
		return err
	}
	if n.Alternative == nil {
		c.patchJump(jumpFalse)
		return nil
	}
	jumpEnd := c.emit(code.OpJump, 9999)
	c.patchJump(jumpFalse)
	if err := c.block(n.Alternative); err != nil {
		return err
	}
	c.patchJump(jumpEnd)
	return nil
}

func (c *Compiler) block(b *ast.BlockStatement) error {
	for _, s := range b.Statements {
		if err := c.stmt(s); err != nil {
			return err
		}
	}
	return nil
}

func (c *Compiler) expr(e ast.Expression) error {
	switch n := e.(type) {
	case *ast.IntegerLiteral:
		c.emit(code.OpConstant, c.addConstant(&object.Integer{Value: n.Value}))
	case *ast.StringLiteral:
		c.emit(code.OpConstant, c.addConstant(&object.String{Value: n.Value}))
	case *ast.BooleanLiteral:
		if n.Value {
			c.emit(code.OpTrue)
		} else {
			c.emit(code.OpFalse)
		}
	case *ast.Identifier:
		sym, ok, free := c.symbols.resolve(n.Name)
		if !ok {
			return fmt.Errorf("undefined variable: %s", n.Name)
		}
		if free {
			return fmt.Errorf("the VM backend does not support closures over outer local variables (%s)", n.Name)
		}
		if sym.Scope == globalScope {
			c.emit(code.OpGetGlobal, sym.Index)
		} else {
			c.emit(code.OpGetLocal, sym.Index)
		}
		if sym.IsRef {
			c.emit(code.OpDeref) // lire un paramètre référence déréférence
		}
	case *ast.BorrowExpression:
		sym, ok, free := c.symbols.resolve(n.Name)
		if !ok {
			return fmt.Errorf("undefined variable: %s", n.Name)
		}
		if free {
			return fmt.Errorf("the VM backend does not support closures (%s)", n.Name)
		}
		if sym.Scope == globalScope {
			c.emit(code.OpGetGlobalPtr, sym.Index)
		} else {
			c.emit(code.OpGetLocalPtr, sym.Index)
		}
	case *ast.PrefixExpression:
		if err := c.expr(n.Right); err != nil {
			return err
		}
		switch n.Operator {
		case "-":
			c.emit(code.OpMinus)
		case "!":
			c.emit(code.OpBang)
		default:
			return fmt.Errorf("unknown unary operator: %s", n.Operator)
		}
	case *ast.InfixExpression:
		return c.compileInfix(n)
	case *ast.ArrayLiteral:
		for _, el := range n.Elements {
			if err := c.expr(el); err != nil {
				return err
			}
		}
		c.emit(code.OpArray, len(n.Elements))
	case *ast.IndexExpression:
		if err := c.expr(n.Left); err != nil {
			return err
		}
		if err := c.expr(n.Index); err != nil {
			return err
		}
		c.emit(code.OpIndex)
	case *ast.StructLiteral:
		return c.compileStructLiteral(n)
	case *ast.FieldAccess:
		// Cas énum : Nom.MEMBRE -> la chaîne "MEMBRE".
		if id, ok := n.Target.(*ast.Identifier); ok && c.enums[id.Name] {
			c.emit(code.OpConstant, c.addConstant(&object.String{Value: n.Field}))
			return nil
		}
		if err := c.expr(n.Target); err != nil {
			return err
		}
		c.emit(code.OpGetField, c.addConstant(&object.String{Value: n.Field}))
	case *ast.CallExpression:
		return c.compileCall(n)
	default:
		return fmt.Errorf("expression not supported by the VM backend: %T", e)
	}
	return nil
}

func (c *Compiler) compileStructLiteral(n *ast.StructLiteral) error {
	decl, ok := c.structs[n.Name]
	if !ok {
		return fmt.Errorf("unknown struct: %s", n.Name)
	}
	// Pousse les valeurs dans l'ordre de déclaration des champs.
	for _, field := range decl.Fields {
		var val ast.Expression
		for _, f := range n.Fields {
			if f.Name == field {
				val = f.Value
			}
		}
		if val == nil {
			return fmt.Errorf("missing field '%s' for struct %s", field, n.Name)
		}
		if err := c.expr(val); err != nil {
			return err
		}
	}
	tmpl := &object.Struct{TypeName: n.Name, FieldNames: decl.Fields}
	c.emit(code.OpStruct, c.addConstant(tmpl))
	return nil
}

// compileAnd : a && b = a truthy ? !!b : false (court-circuit). `!!b` coerce en
// booléen (comme l'interpréteur).
func (c *Compiler) compileAnd(n *ast.InfixExpression) error {
	if err := c.expr(n.Left); err != nil {
		return err
	}
	jf := c.emit(code.OpJumpFalse, 9999)
	if err := c.expr(n.Right); err != nil {
		return err
	}
	c.emit(code.OpBang)
	c.emit(code.OpBang)
	jmp := c.emit(code.OpJump, 9999)
	c.patchJump(jf)
	c.emit(code.OpFalse)
	c.patchJump(jmp)
	return nil
}

// compileOr : a || b = a truthy ? true : !!b (court-circuit).
func (c *Compiler) compileOr(n *ast.InfixExpression) error {
	if err := c.expr(n.Left); err != nil {
		return err
	}
	jf := c.emit(code.OpJumpFalse, 9999)
	c.emit(code.OpTrue)
	jmp := c.emit(code.OpJump, 9999)
	c.patchJump(jf)
	if err := c.expr(n.Right); err != nil {
		return err
	}
	c.emit(code.OpBang)
	c.emit(code.OpBang)
	c.patchJump(jmp)
	return nil
}

// mapBuiltin associe un builtin de map à son opcode et son arité.
func mapBuiltin(name string) (code.Opcode, int, bool) {
	switch name {
	case "map":
		return code.OpMap, 0, true
	case "put":
		return code.OpMapPut, 3, true
	case "get":
		return code.OpMapGet, 2, true
	case "has":
		return code.OpMapHas, 2, true
	case "keys":
		return code.OpMapKeys, 1, true
	}
	return 0, 0, false
}

func (c *Compiler) compileCall(n *ast.CallExpression) error {
	if n.Callee == "print" {
		for _, a := range n.Arguments {
			if err := c.expr(a); err != nil {
				return err
			}
		}
		c.emit(code.OpPrint, len(n.Arguments))
		return nil
	}
	if n.Callee == "len" {
		if len(n.Arguments) != 1 {
			return fmt.Errorf("len expects 1 argument")
		}
		if err := c.expr(n.Arguments[0]); err != nil {
			return err
		}
		c.emit(code.OpLen)
		return nil
	}
	if n.Callee == "push" {
		if len(n.Arguments) != 2 {
			return fmt.Errorf("push expects 2 arguments")
		}
		if err := c.expr(n.Arguments[0]); err != nil {
			return err
		}
		if err := c.expr(n.Arguments[1]); err != nil {
			return err
		}
		c.emit(code.OpPush)
		return nil
	}
	if n.Callee == "slice" {
		if len(n.Arguments) != 3 {
			return fmt.Errorf("slice expects 3 arguments")
		}
		for _, a := range n.Arguments {
			if err := c.expr(a); err != nil {
				return err
			}
		}
		c.emit(code.OpSlice)
		return nil
	}
	if mapOp, arity, ok := mapBuiltin(n.Callee); ok {
		if len(n.Arguments) != arity {
			return fmt.Errorf("%s expects %d argument(s)", n.Callee, arity)
		}
		for _, a := range n.Arguments {
			if err := c.expr(a); err != nil {
				return err
			}
		}
		c.emit(mapOp)
		return nil
	}
	sym, ok, free := c.symbols.resolve(n.Callee)
	if !ok {
		return fmt.Errorf("the VM backend only supports 'print' and user functions (not '%s')", n.Callee)
	}
	if free {
		return fmt.Errorf("the VM backend does not support closures (%s)", n.Callee)
	}
	if sym.Scope == globalScope {
		c.emit(code.OpGetGlobal, sym.Index)
	} else {
		c.emit(code.OpGetLocal, sym.Index)
	}
	for _, a := range n.Arguments {
		if err := c.expr(a); err != nil {
			return err
		}
	}
	c.emit(code.OpCall, len(n.Arguments))
	return nil
}

// compileInfix gère aussi `<`/`<=` via `>`/`>=` (opérandes inversées), et les
// opérateurs logiques `&&`/`||` avec court-circuit.
func (c *Compiler) compileInfix(n *ast.InfixExpression) error {
	if n.Operator == "&&" {
		return c.compileAnd(n)
	}
	if n.Operator == "||" {
		return c.compileOr(n)
	}
	if n.Operator == "<" || n.Operator == "<=" {
		if err := c.expr(n.Right); err != nil {
			return err
		}
		if err := c.expr(n.Left); err != nil {
			return err
		}
		if n.Operator == "<" {
			c.emit(code.OpGreater)
		} else {
			c.emit(code.OpGreaterEqual)
		}
		return nil
	}
	if err := c.expr(n.Left); err != nil {
		return err
	}
	if err := c.expr(n.Right); err != nil {
		return err
	}
	switch n.Operator {
	case "+":
		c.emit(code.OpAdd)
	case "-":
		c.emit(code.OpSub)
	case "*":
		c.emit(code.OpMul)
	case "/":
		c.emit(code.OpDiv)
	case "%":
		c.emit(code.OpMod)
	case ">":
		c.emit(code.OpGreater)
	case ">=":
		c.emit(code.OpGreaterEqual)
	case "==":
		c.emit(code.OpEqual)
	case "!=":
		c.emit(code.OpNotEqual)
	default:
		return fmt.Errorf("unknown operator: %s", n.Operator)
	}
	return nil
}
