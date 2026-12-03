// Package compiler traduit l'AST Zix en bytecode pour la VM.
//
// Il couvre tout le langage exécutable, avec la même sémantique que
// l'interpréteur :
//   - portées de bloc (une variable déclarée dans un bloc y reste confinée) ;
//   - fonctions, récursion, lambdas et CLOSURES : une variable capturée vit
//     dans une cellule partagée (capture par référence, et variable fraîche à
//     chaque tour de boucle) ;
//   - emprunts ref / ref mut (pointeurs vers des cases) ;
//   - if / while / for / switch / break / continue / try / catch ;
//   - flottants, chaînes, tableaux, maps, structs, énums, a[i] = v ;
//   - toute la bibliothèque standard (déléguée à l'interpréteur : un seul
//     endroit définit ce que fait chaque builtin).
//
// Chaque fonction compilée porte une table « position -> ligne », consultée
// seulement quand une erreur survient (aucun coût à l'exécution).
package compiler

import (
	"fmt"

	"hafizbkrcompiler/ast"
	"hafizbkrcompiler/code"
	"hafizbkrcompiler/interp"
	"hafizbkrcompiler/object"
)

// Bytecode : le programme principal compilé + la table de constantes.
type Bytecode struct {
	Instructions code.Instructions
	Constants    []object.Object
	NumLocals    int               // locales du programme principal (blocs de premier niveau)
	Lines        []object.LineInfo // position -> ligne du programme principal
	GlobalNames  []string          // nom de chaque globale (messages d'erreur)
}

// --- symboles et portées --------------------------------------------------

type symKind int

const (
	symGlobal symKind = iota
	symLocal
	symFree
)

type symbol struct {
	name     string
	kind     symKind
	index    int
	boxed    bool       // stocké dans une cellule (capturé par une closure)
	ref      bool       // paramètre `ref` : contient un emprunt
	maybeRef bool       // peut contenir un emprunt (paramètre non typé, var r = ref x)
	fn       *funcState // fonction propriétaire
}

// blockScope : une portée lexicale. La portée racine d'une fonction a pour
// parent la portée où la fonction est définie (pour résoudre les captures).
type blockScope struct {
	names map[string]*symbol
	outer *blockScope
	fn    *funcState
	root  bool // portée de premier niveau du programme : ses noms sont globaux
}

// funcState : l'état de compilation d'une fonction (ou du programme principal).
type funcState struct {
	outer        *funcState
	numLocals    int
	free         []*symbol           // pour chaque cellule capturée : le symbole côté parent
	freeSyms     map[*symbol]*symbol // symbole d'origine -> symbole libre local
	captured     map[string]bool     // noms de cette fonction capturés par une fonction imbriquée
	instructions code.Instructions
	lines        []object.LineInfo
	lastLine     int
	tryDepth     int
}

type loopCtx struct {
	continueJumps []int
	breakJumps    []int
	tryDepth      int // profondeur de try à l'entrée de la boucle
}

// Compiler accumule le bytecode.
type Compiler struct {
	constants   []object.Object
	fn          *funcState
	scope       *blockScope
	globalNames []string
	loops       []*loopCtx
	structs     map[string]*ast.StructDeclaration
	enums       map[string]bool
	strConst    map[string]int
	intConst    map[int64]int
	tmpID       int
}

// New crée un compilateur vide.
func New() *Compiler {
	main := &funcState{freeSyms: map[*symbol]*symbol{}, captured: map[string]bool{}}
	return &Compiler{
		fn:       main,
		scope:    &blockScope{names: map[string]*symbol{}, fn: main, root: true},
		structs:  map[string]*ast.StructDeclaration{},
		enums:    map[string]bool{},
		strConst: map[string]int{},
		intConst: map[int64]int{},
	}
}

// Bytecode renvoie le code du programme principal.
func (c *Compiler) Bytecode() *Bytecode {
	return &Bytecode{
		Instructions: c.fn.instructions,
		Constants:    c.constants,
		NumLocals:    c.fn.numLocals,
		Lines:        c.fn.lines,
		GlobalNames:  c.globalNames,
	}
}

func (c *Compiler) addConstant(obj object.Object) int {
	c.constants = append(c.constants, obj)
	return len(c.constants) - 1
}

func (c *Compiler) strConstant(s string) int {
	if i, ok := c.strConst[s]; ok {
		return i
	}
	i := c.addConstant(&object.String{Value: s})
	c.strConst[s] = i
	return i
}

func (c *Compiler) intConstant(v int64) int {
	if i, ok := c.intConst[v]; ok {
		return i
	}
	i := c.addConstant(&object.Integer{Value: v})
	c.intConst[v] = i
	return i
}

func (c *Compiler) emit(op code.Opcode, operands ...int) int {
	ins := code.Make(op, operands...)
	pos := len(c.fn.instructions)
	c.fn.instructions = append(c.fn.instructions, ins...)
	return pos
}

func (c *Compiler) here() int { return len(c.fn.instructions) }

func (c *Compiler) patchJump(pos int) { c.patchTo(pos, c.here()) }

func (c *Compiler) patchTo(pos, target int) {
	code.PutUint16(c.fn.instructions, pos+1, uint16(target))
}

// setLine note que le code émis à partir d'ici provient de la ligne line
// (mêmes nœuds que ceux qui fixent la ligne courante dans l'interpréteur).
func (c *Compiler) setLine(line int) {
	if line == 0 || line == c.fn.lastLine {
		return
	}
	c.fn.lines = append(c.fn.lines, object.LineInfo{Pos: c.here(), Line: line})
	c.fn.lastLine = line
}

func (c *Compiler) pushScope() {
	c.scope = &blockScope{names: map[string]*symbol{}, outer: c.scope, fn: c.fn}
}
func (c *Compiler) popScope() { c.scope = c.scope.outer }

// define déclare name dans la portée courante : globale au premier niveau du
// programme, sinon nouvelle case locale. Redéclarer dans la MÊME portée
// réutilise la case (comme l'interpréteur, qui écrase la variable).
func (c *Compiler) define(name string) (*symbol, error) {
	if sym, ok := c.scope.names[name]; ok {
		return sym, nil
	}
	sym := &symbol{name: name, fn: c.fn}
	if c.scope.root {
		sym.kind = symGlobal
		sym.index = len(c.globalNames)
		c.globalNames = append(c.globalNames, name)
	} else {
		sym.kind = symLocal
		sym.index = c.fn.numLocals
		sym.boxed = c.fn.captured[name]
		c.fn.numLocals++
		if c.fn.numLocals > 255 {
			return nil, fmt.Errorf("too many local variables in one function (max 255)")
		}
	}
	c.scope.names[name] = sym
	return sym, nil
}

// resolve trouve le symbole visible pour name ; une locale d'une fonction
// englobante devient une variable libre (capturée) de la fonction courante.
func (c *Compiler) resolve(name string) (*symbol, error) {
	for s := c.scope; s != nil; s = s.outer {
		sym, ok := s.names[name]
		if !ok {
			continue
		}
		if sym.kind == symGlobal || sym.fn == c.fn {
			return sym, nil
		}
		return c.capture(c.fn, sym)
	}
	return nil, nil
}

// capture rend sym (locale d'une fonction englobante) accessible depuis fn,
// en le faisant passer par chaque fonction intermédiaire.
func (c *Compiler) capture(fn *funcState, sym *symbol) (*symbol, error) {
	if sym.fn == fn {
		return sym, nil
	}
	if free, ok := fn.freeSyms[sym]; ok {
		return free, nil
	}
	if !sym.boxed {
		return nil, fmt.Errorf("internal: captured variable '%s' is not boxed", sym.name)
	}
	parent, err := c.capture(fn.outer, sym)
	if err != nil {
		return nil, err
	}
	free := &symbol{name: sym.name, kind: symFree, index: len(fn.free), boxed: true,
		ref: sym.ref, maybeRef: sym.maybeRef, fn: fn}
	fn.free = append(fn.free, parent)
	fn.freeSyms[sym] = free
	return free, nil
}

// load pousse la valeur d'une variable (déréférencée si c'est un emprunt).
func (c *Compiler) load(sym *symbol) {
	switch sym.kind {
	case symGlobal:
		c.emit(code.OpGetGlobal, sym.index)
	case symLocal:
		c.emit(code.OpGetLocal, sym.index)
		if sym.boxed {
			c.emit(code.OpCellGet)
		}
	case symFree:
		c.emit(code.OpGetFree, sym.index)
		c.emit(code.OpCellGet)
	}
	if sym.ref {
		c.emit(code.OpDeref)
	} else if sym.maybeRef {
		c.emit(code.OpDerefIf)
	}
}

// storeNew range la valeur du sommet dans une variable qu'on vient de déclarer.
func (c *Compiler) storeNew(sym *symbol) {
	if sym.boxed {
		c.emit(code.OpNewCell) // nouvelle cellule (fraîche à chaque exécution)
	}
	if sym.kind == symGlobal {
		c.emit(code.OpSetGlobal, sym.index)
	} else {
		c.emit(code.OpSetLocal, sym.index)
	}
}

// store affecte la valeur du sommet à une variable existante (à travers
// l'emprunt si elle en contient un).
func (c *Compiler) store(sym *symbol) {
	name := c.strConstant(sym.name)
	switch sym.kind {
	case symGlobal:
		c.emit(code.OpSetGlobal, sym.index)
	case symLocal:
		switch {
		case sym.boxed:
			c.emit(code.OpGetLocal, sym.index)
			if sym.ref || sym.maybeRef {
				c.emit(code.OpCellSetMaybe, name)
			} else {
				c.emit(code.OpCellSet)
			}
		case sym.ref:
			c.emit(code.OpGetLocal, sym.index)
			c.emit(code.OpSetPtr, name)
		case sym.maybeRef:
			c.emit(code.OpSetLocalMaybe, sym.index, name)
		default:
			c.emit(code.OpSetLocal, sym.index)
		}
	case symFree:
		c.emit(code.OpGetFree, sym.index)
		if sym.ref || sym.maybeRef {
			c.emit(code.OpCellSetMaybe, name)
		} else {
			c.emit(code.OpCellSet)
		}
	}
}

// --- compilation ----------------------------------------------------------

// Compile traduit un programme entier.
func (c *Compiler) Compile(program *ast.Program) error {
	c.registerTypes(program.Statements)
	c.fn.captured = capturedNames(nil, program.Statements)
	// Les fonctions de premier niveau sont visibles avant leur définition
	// (appels vers une fonction définie plus bas), comme dans l'interpréteur.
	for _, s := range program.Statements {
		if fd, ok := s.(*ast.FunctionDeclaration); ok {
			if _, err := c.define(fd.Name); err != nil {
				return err
			}
		}
	}
	for _, s := range program.Statements {
		if err := c.stmt(s); err != nil {
			return err
		}
	}
	return nil
}

// registerTypes enregistre structures et énums (partout dans le programme).
func (c *Compiler) registerTypes(stmts []ast.Statement) {
	walkStmts(stmts, func(n ast.Node) {
		switch d := n.(type) {
		case *ast.StructDeclaration:
			c.structs[d.Name] = d
		case *ast.EnumDeclaration:
			c.enums[d.Name] = true
		}
	})
}

func (c *Compiler) block(b *ast.BlockStatement) error {
	c.pushScope()
	defer c.popScope()
	return c.stmts(b.Statements)
}

func (c *Compiler) stmts(list []ast.Statement) error {
	for _, s := range list {
		if err := c.stmt(s); err != nil {
			return err
		}
	}
	return nil
}

func (c *Compiler) stmt(s ast.Statement) error {
	switch n := s.(type) {
	case *ast.VariableDeclaration:
		c.setLine(n.Line)
		if _, ok := n.Value.(*ast.FunctionLiteral); ok {
			// Lambda récursive : son nom existe avant elle (en cellule si elle
			// se capture), puis reçoit la closure.
			sym, err := c.define(n.Name)
			if err != nil {
				return err
			}
			if sym.boxed {
				c.emit(code.OpNull)
				c.storeNew(sym)
			}
			if err := c.expr(n.Value); err != nil {
				return err
			}
			if sym.boxed {
				c.store(sym)
			} else {
				c.storeNew(sym)
			}
			return nil
		}
		if err := c.expr(n.Value); err != nil {
			return err
		}
		sym, err := c.define(n.Name)
		if err != nil {
			return err
		}
		if _, isBorrow := n.Value.(*ast.BorrowExpression); isBorrow {
			sym.maybeRef = true // `var r = ref x` : r se lit à travers l'emprunt
		}
		c.storeNew(sym)
	case *ast.AssignStatement:
		c.setLine(n.Line)
		if err := c.expr(n.Value); err != nil {
			return err
		}
		sym, err := c.resolve(n.Name)
		if err != nil {
			return err
		}
		if sym == nil {
			return fmt.Errorf("undefined variable: %s", n.Name)
		}
		c.store(sym)
	case *ast.ExpressionStatement:
		if err := c.expr(n.Expression); err != nil {
			return err
		}
		c.emit(code.OpPop)
	case *ast.ReturnStatement:
		if n.Value != nil {
			if err := c.expr(n.Value); err != nil {
				return err
			}
		}
		for k := 0; k < c.fn.tryDepth; k++ {
			c.emit(code.OpEndTry) // on quitte les try ouverts dans cette fonction
		}
		if n.Value == nil {
			c.emit(code.OpReturn)
		} else {
			c.emit(code.OpReturnValue)
		}
	case *ast.IfStatement:
		return c.compileIf(n)
	case *ast.WhileStatement:
		return c.compileWhile(n)
	case *ast.ForStatement:
		return c.compileFor(n)
	case *ast.BreakStatement, *ast.ContinueStatement:
		if len(c.loops) == 0 {
			return fmt.Errorf("'break' or 'continue' outside a loop")
		}
		lc := c.loops[len(c.loops)-1]
		for k := lc.tryDepth; k < c.fn.tryDepth; k++ {
			c.emit(code.OpEndTry)
		}
		pos := c.emit(code.OpJump, 9999)
		if _, isBreak := s.(*ast.BreakStatement); isBreak {
			lc.breakJumps = append(lc.breakJumps, pos)
		} else {
			lc.continueJumps = append(lc.continueJumps, pos)
		}
	case *ast.FunctionDeclaration:
		return c.compileFuncDecl(n)
	case *ast.StructDeclaration, *ast.EnumDeclaration, *ast.ImportStatement:
		// Types enregistrés en pré-passe ; imports résolus au chargement.
	case *ast.FieldAssignStatement:
		c.setLine(n.Line)
		if err := c.expr(n.Target); err != nil {
			return err
		}
		if err := c.expr(n.Value); err != nil {
			return err
		}
		c.emit(code.OpSetField, c.strConstant(n.Field))
	case *ast.IndexAssignStatement:
		c.setLine(n.Line)
		for _, e := range []ast.Expression{n.Target, n.Index, n.Value} {
			if err := c.expr(e); err != nil {
				return err
			}
		}
		c.emit(code.OpSetIndex)
	case *ast.SwitchStatement:
		return c.compileSwitch(n)
	case *ast.TryStatement:
		return c.compileTry(n)
	default:
		return fmt.Errorf("statement not supported by the VM backend: %T", s)
	}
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

func (c *Compiler) enterLoop() *loopCtx {
	lc := &loopCtx{tryDepth: c.fn.tryDepth}
	c.loops = append(c.loops, lc)
	return lc
}

func (c *Compiler) leaveLoop(lc *loopCtx, continueTarget int) {
	c.loops = c.loops[:len(c.loops)-1]
	for _, p := range lc.continueJumps {
		c.patchTo(p, continueTarget)
	}
}

func (c *Compiler) compileWhile(n *ast.WhileStatement) error {
	c.setLine(n.Line)
	start := c.here()
	if err := c.expr(n.Condition); err != nil {
		return err
	}
	jumpFalse := c.emit(code.OpJumpFalse, 9999)
	lc := c.enterLoop()
	if err := c.block(n.Body); err != nil {
		return err
	}
	c.leaveLoop(lc, start)
	c.emit(code.OpJump, start)
	c.patchJump(jumpFalse)
	for _, p := range lc.breakJumps {
		c.patchJump(p)
	}
	return nil
}

// hidden déclare une variable cachée (temporaire du compilateur).
func (c *Compiler) hidden(prefix string) (*symbol, error) {
	c.tmpID++
	return c.define(fmt.Sprintf("$%s%d", prefix, c.tmpID))
}

// compileFor désucre `for v in it` en boucle indexée ; v est une variable
// fraîche à chaque tour (nouvelle cellule si une closure la capture).
func (c *Compiler) compileFor(n *ast.ForStatement) error {
	c.setLine(n.Line)
	c.pushScope()
	defer c.popScope()
	iterSym, err := c.hidden("iter")
	if err != nil {
		return err
	}
	if err := c.expr(n.Iterable); err != nil {
		return err
	}
	c.storeNew(iterSym)
	idxSym, err := c.hidden("idx")
	if err != nil {
		return err
	}
	c.emit(code.OpConstant, c.intConstant(0))
	c.storeNew(idxSym)

	start := c.here()
	c.load(idxSym)
	c.load(iterSym)
	c.emit(code.OpLen)
	c.emit(code.OpLess)
	jumpFalse := c.emit(code.OpJumpFalse, 9999)

	c.pushScope() // portée du corps : la variable de boucle + ses déclarations
	vSym, err := c.define(n.Var)
	if err != nil {
		return err
	}
	c.load(iterSym)
	c.load(idxSym)
	c.emit(code.OpIndex)
	c.storeNew(vSym)
	lc := c.enterLoop()
	if err := c.stmts(n.Body.Statements); err != nil {
		return err
	}
	c.popScope()

	incr := c.here()
	c.leaveLoop(lc, incr)
	c.load(idxSym)
	c.emit(code.OpConstant, c.intConstant(1))
	c.emit(code.OpAdd)
	c.store(idxSym)
	c.emit(code.OpJump, start)
	c.patchJump(jumpFalse)
	for _, p := range lc.breakJumps {
		c.patchJump(p)
	}
	return nil
}

// compileSwitch : le sujet est évalué une fois ; chaque case compare par ==
// (même sémantique que l'interpréteur) ; pas de fallthrough.
func (c *Compiler) compileSwitch(n *ast.SwitchStatement) error {
	c.pushScope()
	defer c.popScope()
	subj, err := c.hidden("switch")
	if err != nil {
		return err
	}
	if err := c.expr(n.Subject); err != nil {
		return err
	}
	c.storeNew(subj)

	bodyJumps := make([][]int, len(n.Cases))
	defaultIdx := -1
	for i, cs := range n.Cases {
		if len(cs.Values) == 0 {
			defaultIdx = i
			continue
		}
		for _, v := range cs.Values {
			c.load(subj)
			if err := c.expr(v); err != nil {
				return err
			}
			c.emit(code.OpEqual)
			bodyJumps[i] = append(bodyJumps[i], c.emit(code.OpJumpTrue, 9999))
		}
	}
	noMatch := c.emit(code.OpJump, 9999)
	var endJumps []int
	for i, cs := range n.Cases {
		target := c.here()
		for _, p := range bodyJumps[i] {
			c.patchTo(p, target)
		}
		if i == defaultIdx {
			c.patchTo(noMatch, target)
		}
		if err := c.block(cs.Body); err != nil {
			return err
		}
		endJumps = append(endJumps, c.emit(code.OpJump, 9999))
	}
	if defaultIdx < 0 {
		c.patchJump(noMatch)
	}
	for _, p := range endJumps {
		c.patchJump(p)
	}
	return nil
}

// compileTry : un gestionnaire est installé pendant le corps ; une erreur
// déroule la pile jusqu'à lui et pousse son message (avec la ligne).
func (c *Compiler) compileTry(n *ast.TryStatement) error {
	handler := c.emit(code.OpTry, 9999)
	c.fn.tryDepth++
	if err := c.block(n.Body); err != nil {
		return err
	}
	c.fn.tryDepth--
	c.emit(code.OpEndTry)
	end := c.emit(code.OpJump, 9999)

	c.patchJump(handler) // ici : le message d'erreur est au sommet de la pile
	c.pushScope()
	if n.ErrVar != "" {
		sym, err := c.define(n.ErrVar)
		if err != nil {
			return err
		}
		c.storeNew(sym)
	} else {
		c.emit(code.OpPop)
	}
	if err := c.stmts(n.Handler.Statements); err != nil {
		return err
	}
	c.popScope()
	c.patchJump(end)
	return nil
}

func (c *Compiler) compileFuncDecl(n *ast.FunctionDeclaration) error {
	sym, err := c.resolveDeclared(n.Name)
	if err != nil {
		return err
	}
	if sym.boxed {
		// Cellule créée AVANT la closure : la fonction peut se capturer
		// elle-même (récursion d'une fonction locale).
		c.emit(code.OpNull)
		c.storeNew(sym)
	}
	if err := c.compileFunction(n.Name, n.Parameters, n.Body); err != nil {
		return err
	}
	if sym.boxed {
		c.store(sym)
	} else {
		c.storeNew(sym)
	}
	return nil
}

// resolveDeclared : symbole d'une déclaration de fonction (pré-déclaré au
// premier niveau, déclaré ici sinon).
func (c *Compiler) resolveDeclared(name string) (*symbol, error) {
	if sym, ok := c.scope.names[name]; ok {
		return sym, nil
	}
	return c.define(name)
}

// compileFunction compile une fonction et laisse sur la pile la fonction
// compilée (ou une closure si elle capture des variables).
func (c *Compiler) compileFunction(name string, params []*ast.Param, body *ast.BlockStatement) error {
	names := make([]string, len(params))
	for i, p := range params {
		names[i] = p.Name
	}
	fs := &funcState{
		outer:    c.fn,
		freeSyms: map[*symbol]*symbol{},
		captured: capturedNames(names, body.Statements),
	}
	savedScope, savedLoops := c.scope, c.loops
	c.fn = fs
	c.scope = &blockScope{names: map[string]*symbol{}, outer: savedScope, fn: fs}
	c.loops = nil

	for _, p := range params {
		sym, err := c.define(p.Name)
		if err != nil {
			return err
		}
		sym.ref = p.Ref
		sym.maybeRef = !p.Ref && p.Type == "" // non typé : peut recevoir un emprunt
	}
	for _, p := range params {
		if sym := c.scope.names[p.Name]; sym.boxed { // paramètre capturé : en cellule
			c.emit(code.OpGetLocal, sym.index)
			c.emit(code.OpNewCell)
			c.emit(code.OpSetLocal, sym.index)
		}
	}
	err := c.stmts(body.Statements)
	// Toujours émis : un return écrit en dernier peut être dans une branche
	// non prise (if sans else), et sortir du bytecode arrêterait la VM.
	if err == nil {
		c.emit(code.OpReturn)
	}

	c.fn, c.scope, c.loops = fs.outer, savedScope, savedLoops
	if err != nil {
		return err
	}
	fn := &object.CompiledFunction{
		Instructions: fs.instructions, NumLocals: fs.numLocals, NumParams: len(params),
		Name: name, Params: names, Lines: fs.lines,
	}
	idx := c.addConstant(fn)
	if len(fs.free) == 0 {
		c.emit(code.OpConstant, idx)
		return nil
	}
	for _, parent := range fs.free { // pousse les cellules capturées
		if parent.kind == symFree {
			c.emit(code.OpGetFree, parent.index)
		} else {
			c.emit(code.OpGetLocal, parent.index)
		}
	}
	c.emit(code.OpClosure, idx, len(fs.free))
	return nil
}

// --- expressions ----------------------------------------------------------

func (c *Compiler) expr(e ast.Expression) error {
	switch n := e.(type) {
	case *ast.IntegerLiteral:
		c.emit(code.OpConstant, c.intConstant(n.Value))
	case *ast.FloatLiteral:
		c.emit(code.OpConstant, c.addConstant(&object.Float{Value: n.Value}))
	case *ast.StringLiteral:
		c.emit(code.OpConstant, c.strConstant(n.Value))
	case *ast.NullLiteral:
		c.emit(code.OpNull)
	case *ast.BooleanLiteral:
		if n.Value {
			c.emit(code.OpTrue)
		} else {
			c.emit(code.OpFalse)
		}
	case *ast.Identifier:
		sym, err := c.resolve(n.Name)
		if err != nil {
			return err
		}
		if sym == nil {
			if interp.IsBuiltin(n.Name) {
				c.emit(code.OpGetBuiltin, c.strConstant(n.Name))
				return nil
			}
			return fmt.Errorf("undefined variable: %s", n.Name)
		}
		c.load(sym)
	case *ast.BorrowExpression:
		return c.compileBorrow(n)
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
		c.setLine(n.Line)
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
		if id, ok := n.Target.(*ast.Identifier); ok && c.enums[id.Name] {
			c.emit(code.OpConstant, c.strConstant(n.Field)) // Nom.MEMBRE -> "MEMBRE"
			return nil
		}
		if err := c.expr(n.Target); err != nil {
			return err
		}
		c.emit(code.OpGetField, c.strConstant(n.Field))
	case *ast.FunctionLiteral:
		return c.compileFunction("", n.Parameters, n.Body)
	case *ast.CallExpression:
		return c.compileCall(n)
	default:
		return fmt.Errorf("expression not supported by the VM backend: %T", e)
	}
	return nil
}

func (c *Compiler) compileBorrow(n *ast.BorrowExpression) error {
	sym, err := c.resolve(n.Name)
	if err != nil {
		return err
	}
	if sym == nil {
		return fmt.Errorf("undefined variable: %s", n.Name)
	}
	mut := 0
	if n.Mutable {
		mut = 1
	}
	switch {
	case sym.kind == symGlobal:
		c.emit(code.OpGetGlobalPtr, sym.index, mut)
	case sym.kind == symFree:
		c.emit(code.OpGetFree, sym.index)
		c.emit(code.OpCellPtr, mut)
	case sym.boxed:
		c.emit(code.OpGetLocal, sym.index)
		c.emit(code.OpCellPtr, mut)
	default:
		c.emit(code.OpGetLocalPtr, sym.index, mut)
	}
	return nil
}

// compileStructLiteral évalue les champs dans l'ordre du LITTÉRAL (comme
// l'interpréteur) ; la VM les range ensuite par nom.
func (c *Compiler) compileStructLiteral(n *ast.StructLiteral) error {
	decl, ok := c.structs[n.Name]
	if !ok {
		return fmt.Errorf("unknown struct: %s", n.Name)
	}
	order := make([]object.Object, len(n.Fields))
	for i, f := range n.Fields {
		if err := c.expr(f.Value); err != nil {
			return err
		}
		order[i] = &object.String{Value: f.Name}
	}
	tmpl := &object.Struct{TypeName: n.Name, FieldNames: decl.Fields}
	c.emit(code.OpStruct, c.addConstant(tmpl), c.addConstant(&object.Array{Elements: order}))
	return nil
}

func (c *Compiler) compileCall(n *ast.CallExpression) error {
	c.setLine(n.Line)
	sym, err := c.resolve(n.Callee)
	if err != nil {
		return err
	}
	if sym != nil { // fonction utilisateur (ou valeur fonction) : prioritaire
		c.load(sym)
		for _, a := range n.Arguments {
			if err := c.expr(a); err != nil {
				return err
			}
		}
		c.emit(code.OpCall, len(n.Arguments), c.strConstant(n.Callee))
		return nil
	}
	if n.Callee == "__call" && len(n.Arguments) > 0 { // appel d'une valeur calculée
		for _, a := range n.Arguments {
			if err := c.expr(a); err != nil {
				return err
			}
		}
		c.emit(code.OpCall, len(n.Arguments)-1, code.ValueCall)
		return nil
	}
	if !interp.IsBuiltin(n.Callee) {
		return fmt.Errorf("undefined function: %s", n.Callee)
	}
	for _, a := range n.Arguments {
		if err := c.expr(a); err != nil {
			return err
		}
	}
	switch {
	case n.Callee == "print":
		c.emit(code.OpPrint, len(n.Arguments))
	case n.Callee == "len" && len(n.Arguments) == 1:
		c.emit(code.OpLen)
	case n.Callee == "push" && len(n.Arguments) == 2:
		c.emit(code.OpPush)
	default:
		c.emit(code.OpCallBuiltin, c.strConstant(n.Callee), len(n.Arguments))
	}
	return nil
}

// compileAnd : a && b = a vrai ? !!b : false (court-circuit).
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

// compileOr : a || b = a vrai ? true : !!b (court-circuit).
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

var infixOps = map[string]code.Opcode{
	"+": code.OpAdd, "-": code.OpSub, "*": code.OpMul, "/": code.OpDiv, "%": code.OpMod,
	"==": code.OpEqual, "!=": code.OpNotEqual, "<": code.OpLess, "<=": code.OpLessEqual,
	">": code.OpGreater, ">=": code.OpGreaterEqual,
}

func (c *Compiler) compileInfix(n *ast.InfixExpression) error {
	switch n.Operator {
	case "&&":
		return c.compileAnd(n)
	case "||":
		return c.compileOr(n)
	}
	op, ok := infixOps[n.Operator]
	if !ok {
		return fmt.Errorf("unknown operator: %s", n.Operator)
	}
	if err := c.expr(n.Left); err != nil { // gauche puis droite, comme l'interpréteur
		return err
	}
	if err := c.expr(n.Right); err != nil {
		return err
	}
	c.emit(op)
	return nil
}

// --- analyse des captures -------------------------------------------------

// CapturedNames : noms déclarés par une fonction et capturés par une fonction
// imbriquée (voir capturedNames). Partagé avec le transpileur C.
func CapturedNames(params []string, body []ast.Statement) map[string]bool {
	return capturedNames(params, body)
}

// capturedNames renvoie les noms déclarés par une fonction (paramètres et
// déclarations de son corps, hors fonctions imbriquées) qui sont utilisés à
// l'intérieur d'une fonction imbriquée : ces variables vivront en cellule.
// L'analyse est faite par nom (prudente : au pire une variable est mise en
// cellule sans nécessité, ce qui ne change pas la sémantique).
func capturedNames(params []string, body []ast.Statement) map[string]bool {
	declared := map[string]bool{}
	for _, p := range params {
		declared[p] = true
	}
	used := map[string]bool{}
	var own func(stmts []ast.Statement)
	collectNested := func(n ast.Node) {
		walkNode(n, func(m ast.Node) {
			for _, name := range namesUsed(m) {
				used[name] = true
			}
		})
	}
	own = func(stmts []ast.Statement) {
		for _, s := range stmts {
			walkOwn(s, func(n ast.Node) {
				switch d := n.(type) {
				case *ast.VariableDeclaration:
					declared[d.Name] = true
				case *ast.FunctionDeclaration:
					declared[d.Name] = true
					collectNested(d.Body)
				case *ast.ForStatement:
					declared[d.Var] = true
				case *ast.TryStatement:
					if d.ErrVar != "" {
						declared[d.ErrVar] = true
					}
				case *ast.FunctionLiteral:
					collectNested(d.Body)
				}
			})
		}
	}
	own(body)
	out := map[string]bool{}
	for name := range declared {
		if used[name] {
			out[name] = true
		}
	}
	return out
}

// namesUsed : noms de variables lus ou écrits par un nœud.
func namesUsed(n ast.Node) []string {
	switch d := n.(type) {
	case *ast.Identifier:
		return []string{d.Name}
	case *ast.CallExpression:
		return []string{d.Callee}
	case *ast.BorrowExpression:
		return []string{d.Name}
	case *ast.AssignStatement:
		return []string{d.Name}
	}
	return nil
}

// walkOwn visite les nœuds d'une instruction SANS descendre dans le corps des
// fonctions imbriquées (le nœud fonction lui-même est visité).
func walkOwn(s ast.Node, visit func(ast.Node)) { walk(s, visit, false) }

// walkNode visite tous les nœuds, fonctions imbriquées comprises.
func walkNode(n ast.Node, visit func(ast.Node)) { walk(n, visit, true) }

func walkStmts(stmts []ast.Statement, visit func(ast.Node)) {
	for _, s := range stmts {
		walk(s, visit, true)
	}
}

func walk(n ast.Node, visit func(ast.Node), intoFuncs bool) {
	if n == nil {
		return
	}
	visit(n)
	w := func(m ast.Node) {
		if m != nil {
			walk(m, visit, intoFuncs)
		}
	}
	block := func(b *ast.BlockStatement) {
		if b != nil {
			for _, s := range b.Statements {
				w(s)
			}
		}
	}
	switch d := n.(type) {
	case *ast.BlockStatement:
		block(d)
	case *ast.VariableDeclaration:
		w(d.Value)
	case *ast.AssignStatement:
		w(d.Value)
	case *ast.ExpressionStatement:
		w(d.Expression)
	case *ast.ReturnStatement:
		if d.Value != nil {
			w(d.Value)
		}
	case *ast.IfStatement:
		w(d.Condition)
		block(d.Consequence)
		if d.Alternative != nil {
			block(d.Alternative)
		}
	case *ast.WhileStatement:
		w(d.Condition)
		block(d.Body)
	case *ast.ForStatement:
		w(d.Iterable)
		block(d.Body)
	case *ast.SwitchStatement:
		w(d.Subject)
		for _, cs := range d.Cases {
			for _, v := range cs.Values {
				w(v)
			}
			block(cs.Body)
		}
	case *ast.TryStatement:
		block(d.Body)
		block(d.Handler)
	case *ast.FieldAssignStatement:
		w(d.Target)
		w(d.Value)
	case *ast.IndexAssignStatement:
		w(d.Target)
		w(d.Index)
		w(d.Value)
	case *ast.FunctionDeclaration:
		if intoFuncs {
			block(d.Body)
		}
	case *ast.FunctionLiteral:
		if intoFuncs {
			block(d.Body)
		}
	case *ast.PrefixExpression:
		w(d.Right)
	case *ast.InfixExpression:
		w(d.Left)
		w(d.Right)
	case *ast.IndexExpression:
		w(d.Left)
		w(d.Index)
	case *ast.FieldAccess:
		w(d.Target)
	case *ast.ArrayLiteral:
		for _, el := range d.Elements {
			w(el)
		}
	case *ast.StructLiteral:
		for _, f := range d.Fields {
			w(f.Value)
		}
	case *ast.CallExpression:
		for _, a := range d.Arguments {
			w(a)
		}
	}
}
