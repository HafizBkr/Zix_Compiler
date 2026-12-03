// Package checker effectue une analyse sémantique statique sur l'AST avant
// exécution : variables/fonctions définies avant usage, arité des appels,
// cohérence de type des opérateurs quand elle est déterminable.
//
// L'analyse est volontairement permissive : un type Unknown ne déclenche aucune
// erreur, pour ne jamais rejeter un programme valide par excès de prudence.
package checker

import (
	"fmt"
	"strings"

	"hafizbkrcompiler/ast"
	"hafizbkrcompiler/types"
)

// Checker accumule les erreurs sémantiques d'un programme.
type Checker struct {
	scope     *types.Scope
	root      *types.Scope // portée globale
	errors    []string
	inFunc    bool                             // sommes-nous dans le corps d'une fonction ? (pour return)
	fnName    string                           // fonction en cours (pour vérifier ses return)
	fnRet     types.Type                       // ... et son type de retour déclaré
	loopDepth int                              // profondeur de boucle (pour break/continue)
	builtins  map[string]int                   // nom -> arité (-1 = variadique)
	structs   map[string][]string              // nom de structure -> champs
	fieldTyps map[string]map[string]types.Type // structure -> champ -> type annoté
	typeParms map[string][]string              // struct générique -> paramètres de type
	enums     map[string]map[string]bool       // nom d'énum -> membres
	line      int                              // ligne courante (dernier nœud situé visité)
}

// New crée un checker avec la portée globale et les builtins connus.
func New() *Checker {
	c := &Checker{
		scope: types.NewScope(),
		builtins: map[string]int{
			"print": -1, "len": 1, "push": 2, "slice": 3,
			"map": 0, "put": 3, "get": 2, "has": 2, "keys": 1, "read_file": 1,
			"str": 1, "int": 1, "float": 1, "upper": 1, "lower": 1, "trim": 1,
			"split": 2, "join": 2, "contains": 2, "replace": 3,
			"write_file": 2, "read_lines": 1, "input": 0,
			"cli_args": 0, "abs": 1, "min": -1, "max": -1, "range": -1,
			"reverse": 1, "sort": 1, "repeat": 2, "ord": 1, "chr": 1,
			"sqrt": 1, "floor": 1, "ceil": 1, "round": 1, "pow": 2,
			"random": 0, "random_int": 1, "now": 0, "getenv": 1, "exit": -1,
			"format": -1, "json_parse": 1, "json_str": 1,
			"exists": 1, "list_dir": 1, "match": 2, "find_all": 2, "http_get": 1,
			"type_of": 1, "type_name": 1, "select": 1, "parallel_map": 2, "clone": 1, "try_int": 1, "try_float": 1, "spawn": -1, "channel": -1, "send": 2, "recv": 1, "close": 1, "yield": 0, "starts_with": 2, "ends_with": 2, "is_dir": 1, "matches": 2, "json_pretty": 1, "raise": 1, "exec": 1, "date": 1, "sleep": 1,
			"path_join": 2, "path_base": 1, "path_dir": 1, "path_ext": 1,
			"mkdir": 1, "remove": 1, "date_format": 2, "parse_flags": 1, "equal": 2, "__call": -1,
		},
		structs:   map[string][]string{},
		fieldTyps: map[string]map[string]types.Type{},
		typeParms: map[string][]string{},
		enums:     map[string]map[string]bool{},
	}
	c.root = c.scope
	return c
}

// Errors renvoie les erreurs détectées.
func (c *Checker) Errors() []string { return c.errors }

func (c *Checker) errorf(format string, args ...any) {
	c.errors = append(c.errors, fmt.Sprintf("line %d: ", c.line)+fmt.Sprintf(format, args...))
}

// Check analyse un programme et renvoie true s'il est sémantiquement valide.
// Première passe : enregistrer les fonctions top-level (permet les appels avant
// définition). Seconde passe : analyser chaque instruction.
func (c *Checker) Check(prog *ast.Program) bool {
	declaredFn := map[string]bool{}
	declaredStruct := map[string]bool{}
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.FunctionDeclaration:
			if declaredFn[s.Name] {
				c.line = s.Line
				c.errorf("function %s is already declared", s.Name)
			}
			declaredFn[s.Name] = true
			c.scope.Declare(s.Name)
			c.scope.Define(funcSymbol(s))
		case *ast.StructDeclaration:
			if declaredStruct[s.Name] {
				c.line = s.Line
				c.errorf("struct %s is already declared", s.Name)
			}
			declaredStruct[s.Name] = true
			c.registerStruct(s)
		case *ast.EnumDeclaration:
			c.registerEnum(s)
		}
	}
	for _, stmt := range prog.Statements {
		c.checkStatement(stmt)
	}
	return len(c.errors) == 0
}

// stmtLine : ligne d'une instruction qui en porte une (0 sinon). Miroir de
// tc_stmt_line dans selfhost/check.zix.
func stmtLine(stmt ast.Statement) int {
	switch s := stmt.(type) {
	case *ast.VariableDeclaration:
		return s.Line
	case *ast.AssignStatement:
		return s.Line
	case *ast.FieldAssignStatement:
		return s.Line
	case *ast.IndexAssignStatement:
		return s.Line
	case *ast.ReturnStatement:
		return s.Line
	case *ast.BreakStatement:
		return s.Line
	case *ast.ContinueStatement:
		return s.Line
	case *ast.WhileStatement:
		return s.Line
	case *ast.ForStatement:
		return s.Line
	case *ast.SwitchStatement:
		return s.Line
	}
	return 0
}

func (c *Checker) checkStatement(stmt ast.Statement) {
	line := stmtLine(stmt)
	if line > 0 {
		c.line = line
	}
	switch s := stmt.(type) {
	case *ast.VariableDeclaration:
		if !c.scope.Declare(s.Name) {
			c.errorf("%s is already declared", s.Name)
		}
		if _, ok := s.Value.(*ast.FunctionLiteral); ok { // lambda récursive : son nom est visible dans son corps
			c.scope.Define(types.Symbol{Name: s.Name, Type: types.Func})
		}
		t := c.checkExpression(s.Value)
		if s.Type != "" {
			want := types.Type(s.Type)
			c.line = line
			c.checkMapKeys(want)
			c.checkTypeArgs(s.Type)
			if mismatch(want, t) {
				c.errorf("cannot assign %s to %s (%s)", t, s.Name, want)
			}
			c.checkElems(want, s.Value)
			t = want
		}
		c.scope.Define(types.Symbol{Name: s.Name, Type: t})
	case *ast.AssignStatement:
		sym, ok := c.scope.Resolve(s.Name)
		if !ok {
			c.errorf("assignment to undeclared variable: %s", s.Name)
		}
		vt := c.checkExpression(s.Value)
		c.line = line
		// Une variable garde son type (un entier peut aller dans un flottant).
		if ok && mismatch(sym.Type, vt) {
			c.errorf("cannot assign %s to %s (%s)", vt, s.Name, sym.Type)
		}
		if ok {
			c.checkElems(sym.Type, s.Value)
		}
	case *ast.ReturnStatement:
		if !c.inFunc {
			c.errorf("'return' outside a function")
		}
		if s.Value != nil {
			rt := c.checkExpression(s.Value)
			c.line = line
			if tp, ok := typeParam(c.fnRet); ok && scalarType(rt) {
				c.errorf("%s must return %s, got %s", strings.TrimSuffix(c.fnName, "__g"), tp, rt)
			} else if c.inFunc && mismatch(c.fnRet, rt) {
				c.errorf("%s must return %s, got %s", c.fnName, c.fnRet, rt)
			} else if c.inFunc {
				c.checkElems(c.fnRet, s.Value)
			}
		}
	case *ast.ExpressionStatement:
		c.checkExpression(s.Expression)
		c.checkUnusedPush(s.Expression)
	case *ast.BreakStatement:
		if c.loopDepth == 0 {
			c.errorf("'break' outside a loop")
		}
	case *ast.ContinueStatement:
		if c.loopDepth == 0 {
			c.errorf("'continue' outside a loop")
		}
	case *ast.FunctionDeclaration:
		if c.scope != c.root && !c.scope.Declare(s.Name) {
			c.line = s.Line
			c.errorf("%s is already declared", s.Name)
		}
		c.checkFunction(s)
	case *ast.IfStatement:
		c.checkExpression(s.Condition)
		c.checkBlock(s.Consequence)
		if s.Alternative != nil {
			c.checkBlock(s.Alternative)
		}
	case *ast.WhileStatement:
		c.checkExpression(s.Condition)
		c.loopDepth++
		c.checkBlock(s.Body)
		c.loopDepth--
	case *ast.ForStatement:
		it := c.checkExpression(s.Iterable)
		if it == types.Int || it == types.Float || it == types.Bool {
			c.line = line
			c.errorf("for: %s is not iterable (array or string expected)", it)
		}
		c.loopDepth++
		outer := c.scope
		c.scope = types.NewEnclosedScope(outer)
		vt := types.Unknown
		if el, ok := ElemType(it); ok {
			vt = el
		}
		c.scope.Define(types.Symbol{Name: s.Var, Type: vt})
		for _, st := range s.Body.Statements {
			c.checkStatement(st)
		}
		c.scope = outer
		c.loopDepth--
	case *ast.TryStatement:
		c.checkBlock(s.Body)
		outer := c.scope
		c.scope = types.NewEnclosedScope(outer)
		if s.ErrVar != "" {
			c.scope.Define(types.Symbol{Name: s.ErrVar, Type: types.String})
		}
		for _, st := range s.Handler.Statements {
			c.checkStatement(st)
		}
		c.scope = outer
	case *ast.SwitchStatement:
		c.checkExpression(s.Subject)
		for _, cs := range s.Cases {
			for _, v := range cs.Values {
				c.checkExpression(v)
			}
			c.checkBlock(cs.Body)
		}
	case *ast.ImportStatement:
		// Résolu au chargement ; rien à vérifier ici.
	case *ast.StructDeclaration:
		c.registerStruct(s)
		if s.Line > 0 {
			c.line = s.Line
		}
		for _, ft := range s.FieldTypes {
			c.checkTypeArgs(ft)
		}
	case *ast.EnumDeclaration:
		c.registerEnum(s)
	case *ast.FieldAssignStatement:
		tt := c.checkExpression(s.Target)
		vt := c.checkExpression(s.Value)
		c.line = line
		if ft := c.fieldType(tt, s.Field); mismatch(ft, vt) {
			c.errorf("field '%s' of %s expects %s, got %s", s.Field, tt, ft, vt)
		} else {
			c.checkElems(ft, s.Value)
		}
	case *ast.IndexAssignStatement:
		tt := c.checkExpression(s.Target)
		it := c.checkExpression(s.Index)
		vt := c.checkExpression(s.Value)
		c.line = line
		if el, ok := ElemType(tt); ok && mismatch(el, vt) {
			c.errorf("cannot store %s in %s", vt, tt)
		}
		if _, v, ok := MapTypes(tt); ok {
			if scalarType(it) && it != types.String {
				c.errorf("map key must be a string, got %s", it)
			}
			if mismatch(v, vt) {
				c.errorf("cannot store %s in %s", vt, tt)
			}
		}
	}
}

// checkUnusedPush : `push(a, x);` seul ne fait rien (les tableaux sont des
// valeurs) ; il faut réaffecter le résultat.
func (c *Checker) checkUnusedPush(e ast.Expression) {
	call, ok := e.(*ast.CallExpression)
	if !ok || call.Callee != "push" {
		return
	}
	if _, shadowed := c.scope.Resolve("push"); shadowed {
		return
	}
	c.line = call.Line
	if len(call.Arguments) > 0 {
		if id, ok := call.Arguments[0].(*ast.Identifier); ok {
			c.errorf("result of push is unused (write %s = push(%s, ...))", id.Name, id.Name)
			return
		}
	}
	c.errorf("result of push is unused (assign the result)")
}

func (c *Checker) registerEnum(e *ast.EnumDeclaration) {
	members := map[string]bool{}
	for _, m := range e.Members {
		members[m] = true
	}
	c.enums[e.Name] = members
}

func (c *Checker) checkFunction(fn *ast.FunctionDeclaration) {
	// S'assure que la fonction est visible dans sa propre portée (récursivité)
	// même si elle est imbriquée.
	c.scope.Define(funcSymbol(fn))

	outerScope, outerInFunc := c.scope, c.inFunc
	outerName, outerRet := c.fnName, c.fnRet
	c.scope = types.NewEnclosedScope(outerScope)
	c.inFunc = true
	c.fnName, c.fnRet = fn.Name, declType(fn, fn.ReturnType)
	if fn.Line > 0 {
		c.line = fn.Line
	}
	c.checkTypeArgs(fn.ReturnType)
	for _, p := range fn.Parameters {
		c.checkTypeArgs(p.Type)
	}
	for _, p := range fn.Parameters {
		c.scope.Define(types.Symbol{Name: p.Name, Type: types.ParamType(p.Type)})
	}
	for _, s := range fn.Body.Statements {
		c.checkStatement(s)
	}
	c.checkMissingReturn(fn.ReturnType, fn.Body, fn.Line)
	c.scope, c.inFunc = outerScope, outerInFunc
	c.fnName, c.fnRet = outerName, outerRet
}

// checkMissingReturn : une fonction qui déclare un type de retour doit finir
// chaque chemin par une instruction terminale (sinon elle renverrait null).
func (c *Checker) checkMissingReturn(ret string, body *ast.BlockStatement, line int) {
	if ret == "" || terminates(body.Statements) {
		return
	}
	if line > 0 {
		c.line = line
	}
	c.errorf("missing return: %s must return %s on every path", strings.TrimSuffix(c.fnName, "__g"), ret)
}

// terminates : la suite d'instructions ne peut pas se terminer normalement
// (règle des instructions terminales de Go) : elle finit par return, raise,
// exit, une boucle while true sans break, un bloc, un if / else, un switch
// avec default, un try / catch ou un match exhaustif dont toutes les
// branches sont terminales.
func terminates(stmts []ast.Statement) bool {
	return len(stmts) > 0 && terminal(stmts[len(stmts)-1])
}

func terminal(s ast.Statement) bool {
	switch n := s.(type) {
	case *ast.ReturnStatement:
		return true
	case *ast.ExpressionStatement:
		call, ok := n.Expression.(*ast.CallExpression)
		return ok && (call.Callee == "raise" || call.Callee == "exit")
	case *ast.BlockStatement:
		return terminates(n.Statements)
	case *ast.IfStatement:
		return terminalIf(n, n.Exhaustive)
	case *ast.WhileStatement:
		b, ok := n.Condition.(*ast.BooleanLiteral)
		return ok && b.Value && !breaks(n.Body.Statements)
	case *ast.TryStatement:
		return terminates(n.Body.Statements) && terminates(n.Handler.Statements)
	case *ast.SwitchStatement:
		hasDefault := false
		for _, cs := range n.Cases {
			if len(cs.Values) == 0 {
				hasDefault = true
			}
			if !terminates(cs.Body.Statements) {
				return false
			}
		}
		return hasDefault
	}
	return false
}

// terminalIf : toutes les branches sont terminales ; sans else, il faut une
// condition toujours vraie (if true) ou la chaîne d'un match exhaustif.
func terminalIf(n *ast.IfStatement, exhaustive bool) bool {
	if !terminates(n.Consequence.Statements) {
		return false
	}
	if n.Alternative == nil {
		b, ok := n.Condition.(*ast.BooleanLiteral)
		return exhaustive || (ok && b.Value)
	}
	if alt := n.Alternative.Statements; exhaustive && len(alt) == 1 {
		if inner, ok := alt[0].(*ast.IfStatement); ok {
			return terminalIf(inner, true)
		}
	}
	return terminates(n.Alternative.Statements)
}

// breaks : un break sort de la boucle courante (pas ceux des boucles
// imbriquées).
func breaks(stmts []ast.Statement) bool {
	for _, s := range stmts {
		switch n := s.(type) {
		case *ast.BreakStatement:
			return true
		case *ast.BlockStatement:
			if breaks(n.Statements) {
				return true
			}
		case *ast.IfStatement:
			if breaks(n.Consequence.Statements) || (n.Alternative != nil && breaks(n.Alternative.Statements)) {
				return true
			}
		case *ast.TryStatement:
			if breaks(n.Body.Statements) || breaks(n.Handler.Statements) {
				return true
			}
		case *ast.SwitchStatement:
			for _, cs := range n.Cases {
				if breaks(cs.Body.Statements) {
					return true
				}
			}
		}
	}
	return false
}

func (c *Checker) checkBlock(b *ast.BlockStatement) {
	outer := c.scope
	c.scope = types.NewEnclosedScope(outer)
	for _, s := range b.Statements {
		c.checkStatement(s)
	}
	c.scope = outer
}

// checkExpression renvoie le type statique d'une expression (Unknown si
// indéterminable) et signale les erreurs rencontrées.
func (c *Checker) checkExpression(expr ast.Expression) types.Type {
	switch e := expr.(type) {
	case *ast.IntegerLiteral:
		return types.Int
	case *ast.FloatLiteral:
		return types.Float
	case *ast.StringLiteral:
		return types.String
	case *ast.BooleanLiteral:
		return types.Bool
	case *ast.NullLiteral:
		return types.Unknown
	case *ast.ArrayLiteral:
		for _, el := range e.Elements {
			c.checkExpression(el)
		}
		return types.Array
	case *ast.Identifier:
		c.line = e.Line
		if sym, ok := c.scope.Resolve(e.Name); ok {
			return sym.Type
		}
		if _, ok := c.builtins[e.Name]; ok {
			return types.Func
		}
		c.errorf("undefined identifier: %s", e.Name)
		return types.Unknown
	case *ast.PrefixExpression:
		rt := c.checkExpression(e.Right)
		if e.Operator == "-" {
			if rt == types.Float {
				return types.Float
			}
			if rt != types.Int && rt != types.Unknown {
				c.errorf("unary operator '-' expects a number, got %s", rt)
			}
			return types.Int
		}
		return types.Bool
	case *ast.InfixExpression:
		return c.checkInfix(e)
	case *ast.CallExpression:
		c.line = e.Line
		return c.checkCall(e)
	case *ast.IndexExpression:
		c.line = e.Line
		lt := c.checkExpression(e.Left)
		it := c.checkExpression(e.Index)
		if el, ok := ElemType(lt); ok {
			return el // tableau typé : type de ses éléments
		}
		if _, v, ok := MapTypes(lt); ok {
			c.line = e.Line
			if scalarType(it) && it != types.String {
				c.errorf("map key must be a string, got %s", it)
			}
			return v // map typée : type de ses valeurs
		}
		return types.Unknown
	case *ast.StructLiteral:
		c.line = e.Line
		if t := c.checkStructLiteral(e); t != types.Unknown {
			return t
		}
		return types.Unknown
	case *ast.FunctionLiteral:
		outer := c.scope
		c.scope = types.NewEnclosedScope(outer)
		wasInFunc := c.inFunc
		outerName, outerRet := c.fnName, c.fnRet
		c.inFunc = true
		c.fnName, c.fnRet = "lambda", types.ParamType(e.ReturnType)
		for _, p := range e.Parameters {
			c.scope.Define(types.Symbol{Name: p.Name, Type: types.ParamType(p.Type)})
		}
		for _, s := range e.Body.Statements {
			c.checkStatement(s)
		}
		c.checkMissingReturn(e.ReturnType, e.Body, e.Line)
		c.scope, c.inFunc = outer, wasInFunc
		c.fnName, c.fnRet = outerName, outerRet
		return types.Func
	case *ast.FieldAccess:
		c.line = e.Line
		// Cas énum : `Nom.MEMBRE` — on valide le membre, la cible n'est pas une variable.
		if id, ok := e.Target.(*ast.Identifier); ok {
			if members, ok := c.enums[id.Name]; ok {
				if !members[e.Field] {
					c.errorf("unknown member '%s' for enum %s", e.Field, id.Name)
				}
				return types.String
			}
		}
		tt := c.checkExpression(e.Target)
		base, _, _ := types.SplitType(string(tt))
		if fields, ok := c.structs[base]; ok && !contains(fields, e.Field) {
			c.line = e.Line
			c.errorf("unknown field '%s' for struct %s", e.Field, base)
			return types.Unknown
		}
		return c.fieldType(tt, e.Field)
	}
	return types.Unknown
}

func (c *Checker) registerStruct(s *ast.StructDeclaration) {
	c.structs[s.Name] = s.Fields
	c.typeParms[s.Name] = s.TypeParams
	ft := map[string]types.Type{}
	for k, f := range s.Fields {
		if k < len(s.FieldTypes) && s.FieldTypes[k] != "" {
			ft[f] = types.Type(s.FieldTypes[k])
		}
	}
	c.fieldTyps[s.Name] = ft
}

// fieldType : type annoté du champ f d'une struct de type t (Unknown sinon).
// Pour une struct générique `Pile[int]`, les paramètres de type sont remplacés
// par les arguments (Unknown s'ils ne sont pas connus).
func (c *Checker) fieldType(t types.Type, f string) types.Type {
	base, args, _ := types.SplitType(string(t))
	ft, ok := c.fieldTyps[base][f]
	if !ok {
		return types.Unknown
	}
	return types.Type(types.Subst(string(ft), c.typeParms[base], args))
}

// checkTypeArgs : dans un type annoté, chaque struct générique reçoit le bon
// nombre d'arguments de type (`Pile[int]`), et une struct ordinaire aucun.
func (c *Checker) checkTypeArgs(t string) {
	base, args, ok := types.SplitType(t)
	if !ok {
		return
	}
	for _, a := range args {
		c.checkTypeArgs(a)
	}
	if _, isStruct := c.structs[base]; !isStruct {
		return
	}
	c.checkArity(base, len(args))
}

// checkArity : nombre d'arguments de type donnés à la struct base.
func (c *Checker) checkArity(base string, n int) bool {
	ps := c.typeParms[base]
	switch {
	case len(ps) == 0:
		c.errorf("struct %s is not generic (write %s, without [...])", base, base)
		return false
	case n != len(ps):
		c.errorf("struct %s expects %d type argument(s) [%s], got %d", base, len(ps), strings.Join(ps, ", "), n)
		return false
	}
	return true
}

// sameInstance : deux instances d'une même struct générique, aux arguments
// connus et différents (Pile[int] et Pile[string]).
func sameInstanceMismatch(want, got types.Type) bool {
	wb, wa, wok := types.SplitType(string(want))
	gb, ga, gok := types.SplitType(string(got))
	if !wok || !gok || wb != gb || len(wa) != len(ga) || wb == "array" || wb == "map" || wb == "chan" {
		return false
	}
	for k := range wa {
		if wa[k] != ga[k] && !types.HasUnknown(wa[k]) && !types.HasUnknown(ga[k]) {
			return true
		}
	}
	return false
}

// ElemType : type des éléments d'un tableau typé array[T].
func ElemType(t types.Type) (types.Type, bool) {
	s, ok := strings.CutPrefix(string(t), "array[")
	if !ok || !strings.HasSuffix(s, "]") {
		return "", false
	}
	return types.Type(strings.TrimSuffix(s, "]")), true
}

// mismatch : want et got sont connus et incompatibles. Un tableau non typé
// (array) est compatible avec tout tableau typé ; un entier va dans un flottant.
func mismatch(want, got types.Type) bool {
	_, wv, wm := MapTypes(want)
	_, gv, gm := MapTypes(got)
	switch {
	case wm && gm:
		return wv != gv && wv != types.Unknown && gv != types.Unknown && checkable(wv) && checkable(gv)
	case wm:
		return checkable(got)
	case gm:
		return checkable(want)
	}
	we, wok := ElemType(want)
	ge, gok := ElemType(got)
	switch {
	case wok && gok:
		return we != ge && we != types.Unknown && ge != types.Unknown && checkable(we) && checkable(ge)
	case wok:
		return scalarType(got) && got != types.Array
	case gok:
		return scalarType(want) && want != types.Array
	}
	if sameInstanceMismatch(want, got) {
		return true
	}
	return scalarType(want) && scalarType(got) && want != got && !(want == types.Float && got == types.Int)
}

// checkable : type dont la compatibilité est vérifiée (scalaire ou tableau).
func checkable(t types.Type) bool {
	_, arr := ElemType(t)
	_, _, m := MapTypes(t)
	return scalarType(t) || arr || m
}

func firstArg(ts []types.Type) types.Type {
	if len(ts) == 0 {
		return types.Unknown
	}
	return ts[0]
}

// MapTypes : clé et valeurs d'une map typée map[K, V].
func MapTypes(t types.Type) (key, val types.Type, ok bool) {
	s, ok := strings.CutPrefix(string(t), "map[")
	if !ok || !strings.HasSuffix(s, "]") {
		return "", "", false
	}
	s = strings.TrimSuffix(s, "]")
	depth := 0
	for i, ch := range s {
		switch ch {
		case '[':
			depth++
		case ']':
			depth--
		case ',':
			if depth == 0 {
				return types.Type(strings.TrimSpace(s[:i])), types.Type(strings.TrimSpace(s[i+1:])), true
			}
		}
	}
	return "", "", false
}

// checkMapKeys : les clés d'une map sont des chaînes (map[string, V]).
func (c *Checker) checkMapKeys(t types.Type) {
	if k, v, ok := MapTypes(t); ok {
		if k != types.String {
			c.errorf("map keys are strings: use map[string, %s]", v)
		}
		c.checkMapKeys(v)
	} else if el, ok := ElemType(t); ok {
		c.checkMapKeys(el)
	}
}

// checkElems : un littéral [a, b] destiné à un array[T] ne contient que des T.
func (c *Checker) checkElems(want types.Type, v ast.Expression) {
	el, ok := ElemType(want)
	lit, isLit := v.(*ast.ArrayLiteral)
	if !ok || !isLit {
		return
	}
	for _, x := range lit.Elements {
		xt := c.typeQuiet(x)
		if mismatch(el, xt) {
			c.errorf("array of %s cannot contain %s", el, xt)
			return
		}
		c.checkElems(el, x)
	}
}

// typeQuiet : type d'une expression déjà vérifiée (sans nouvelle erreur).
func (c *Checker) typeQuiet(e ast.Expression) types.Type {
	saved, line := c.errors, c.line
	t := c.checkExpression(e)
	c.errors, c.line = saved, line
	return t
}

// checkStructLiteral vérifie que la structure existe, que ses champs
// correspondent exactement à ceux déclarés et que leurs valeurs ont le type
// annoté. Renvoie le type du littéral : `Pile[int]` pour une struct générique
// dont les arguments sont donnés ou déduits des champs, Unknown si la
// structure n'existe pas.
func (c *Checker) checkStructLiteral(e *ast.StructLiteral) types.Type {
	fields, ok := c.structs[e.Name]
	if !ok {
		c.errorf("unknown struct: %s", e.Name)
		return types.Unknown
	}
	params := c.typeParms[e.Name]
	args := e.TypeArgs
	if args != nil {
		if !c.checkArity(e.Name, len(args)) {
			args = nil
		}
		for _, a := range args {
			c.checkTypeArgs(a)
		}
	}
	declared := map[string]bool{}
	for _, f := range fields {
		declared[f] = true
	}
	seen := map[string]bool{}
	vals := map[string]types.Type{}
	for _, f := range e.Fields {
		vals[f.Name] = c.checkExpression(f.Value)
		c.line = e.Line
		if !declared[f.Name] {
			c.errorf("unknown field '%s' for struct %s", f.Name, e.Name)
		}
		seen[f.Name] = true
	}
	for _, f := range fields {
		if !seen[f] {
			c.errorf("missing field '%s' for struct %s", f, e.Name)
		}
	}
	if len(params) > 0 && args == nil && e.TypeArgs == nil {
		args = c.inferTypeArgs(e.Name, params, e.Fields, vals)
	}
	name := types.JoinType(e.Name, args)
	for _, f := range e.Fields {
		raw, ok := c.fieldTyps[e.Name][f.Name]
		if !ok {
			continue
		}
		want := types.Type(types.Subst(string(raw), params, args))
		if mismatch(want, vals[f.Name]) {
			c.errorf("field '%s' of %s expects %s, got %s", f.Name, name, want, vals[f.Name])
			continue
		}
		c.checkElems(want, f.Value)
	}
	if len(params) > 0 && len(args) != len(params) {
		return types.Type(e.Name) // arguments inconnus : vérification partielle
	}
	return types.Type(name)
}

// inferTypeArgs déduit les arguments de type d'un littéral `Boite{valeur: 3}`
// à partir des champs déclarés `T` ou `array[T]`. Renvoie nil si un paramètre
// reste inconnu (le littéral est alors vérifié sans eux).
func (c *Checker) inferTypeArgs(name string, params []string, fields []*ast.StructField, vals map[string]types.Type) []string {
	bound := map[string]string{}
	for _, f := range fields {
		raw := string(c.fieldTyps[name][f.Name])
		vt := vals[f.Name]
		if vt == types.Unknown || types.HasUnknown(string(vt)) {
			continue
		}
		for _, p := range params {
			if _, done := bound[p]; done {
				continue
			}
			if raw == p {
				bound[p] = string(vt)
			} else if raw == "array["+p+"]" {
				if el, ok := ElemType(vt); ok && el != types.Unknown {
					bound[p] = string(el)
				}
			}
		}
	}
	args := make([]string, len(params))
	for k, p := range params {
		a, ok := bound[p]
		if !ok {
			return nil
		}
		args[k] = a
	}
	return args
}

func (c *Checker) checkInfix(e *ast.InfixExpression) types.Type {
	lt := c.checkExpression(e.Left)
	rt := c.checkExpression(e.Right)

	if e.Operator == "&&" || e.Operator == "||" {
		return types.Bool
	}
	isCompare := map[string]bool{"<": true, ">": true, "<=": true, ">=": true, "==": true, "!=": true}
	if isCompare[e.Operator] {
		return types.Bool
	}
	// Concaténation : dès qu'un opérande est une chaîne, `+` donne une chaîne
	// (permissif si l'autre est de type inconnu, ex. résultat d'un builtin).
	if e.Operator == "+" && (lt == types.String || rt == types.String) {
		if lt == types.Int || rt == types.Int {
			c.errorf("invalid operator '+' between %s and %s", lt, rt)
			return types.Unknown
		}
		return types.String
	}
	// Concaténation de tableaux : `[1] + [2]` ; array[T] + array[T] garde T.
	isArr := func(t types.Type) bool { _, ok := ElemType(t); return ok || t == types.Array }
	if e.Operator == "+" && isArr(lt) && isArr(rt) {
		if lt == rt {
			return lt
		}
		return types.Array
	}
	// Arithmétique numérique : int et float (result float si un flottant).
	numeric := func(t types.Type) bool { return t == types.Int || t == types.Float }
	if lt != types.Unknown && rt != types.Unknown {
		if !numeric(lt) || !numeric(rt) {
			c.errorf("invalid operator '%s' between %s and %s", e.Operator, lt, rt)
			return types.Unknown
		}
		if lt == types.Float || rt == types.Float {
			return types.Float
		}
		return types.Int
	}
	return types.Unknown // au moins un type inconnu : permissif
}

func (c *Checker) checkCall(e *ast.CallExpression) types.Type {
	argTypes := make([]types.Type, len(e.Arguments))
	for k, a := range e.Arguments {
		argTypes[k] = c.checkExpression(a)
	}
	if arity, ok := c.builtins[e.Callee]; ok {
		if arity >= 0 && len(e.Arguments) != arity {
			c.errorf("%s expects %d argument(s), got %d", e.Callee, arity, len(e.Arguments))
		}
		if t, ok := c.chanCall(e, argTypes); ok {
			return t
		}
		if _, v, ok := MapTypes(firstArg(argTypes)); ok {
			switch e.Callee {
			case "get":
				return v
			case "keys":
				return "array[string]"
			case "put":
				if len(argTypes) == 3 && mismatch(v, argTypes[2]) {
					c.errorf("put: map of %s, got %s", v, argTypes[2])
				}
			}
		}
		if e.Callee == "push" && len(argTypes) == 2 {
			if el, ok := ElemType(argTypes[0]); ok {
				if mismatch(el, argTypes[1]) {
					c.errorf("push: array of %s, got %s", el, argTypes[1])
				}
				return argTypes[0] // le tableau garde son type
			}
		}
		if t, ok := builtinResult[e.Callee]; ok {
			return t
		}
		return types.Unknown
	}
	sym, ok := c.scope.Resolve(e.Callee)
	if !ok {
		c.errorf("undefined function: %s", e.Callee)
		return types.Unknown
	}
	// Type inconnu (ex. paramètre non typé contenant une fonction) : permissif.
	if sym.Type == types.Unknown {
		return types.Unknown
	}
	if sym.Type != types.Func {
		c.errorf("%s is not a function", e.Callee)
		return types.Unknown
	}
	// L'arité n'est fiable que pour les fonctions déclarées (pas les lambdas
	// stockées dans une variable) ; le runtime vérifie de toute façon.
	if sym.Arity > 0 && len(e.Arguments) != sym.Arity {
		c.errorf("%s expects %d argument(s), got %d", e.Callee, sym.Arity, len(e.Arguments))
	}
	bound := map[types.Type]types.Type{} // paramètre de type -> type de l'argument
	for k, pt := range sym.Params {
		if tp, ok := typeParam(pt); ok && k < len(argTypes) && sym.Cons[tp] != "" && scalarType(argTypes[k]) {
			c.errorf("%s does not implement %s", argTypes[k], sym.Cons[tp])
		}
		if tp, ok := typeParam(pt); ok && k < len(argTypes) && scalarType(argTypes[k]) {
			if b, seen := bound[pt]; seen && b != argTypes[k] {
				c.errorf("%s: %s cannot be both %s and %s", e.Callee, tp, b, argTypes[k])
			}
			bound[pt] = argTypes[k]
		}
		if k < len(argTypes) && strings.HasPrefix(string(pt), "chan[") &&
			strings.HasPrefix(string(argTypes[k]), "chan[") && pt != argTypes[k] {
			c.errorf("%s expects %s as argument %d, got %s", e.Callee, pt, k+1, argTypes[k])
		}
		if k < len(argTypes) && mismatch(pt, argTypes[k]) {
			c.errorf("%s expects %s as argument %d, got %s", e.Callee, pt, k+1, argTypes[k])
		} else if k < len(e.Arguments) {
			c.checkElems(pt, e.Arguments[k])
		}
	}
	if _, ok := typeParam(sym.Ret); ok {
		if b, seen := bound[sym.Ret]; seen {
			return b
		}
		return types.Unknown
	}
	if sym.Ret != "" {
		return sym.Ret
	}
	return types.Unknown
}

// chanCall : types des canaux typés (channel[T] = channel(n, "T")).
func (c *Checker) chanCall(e *ast.CallExpression, argTypes []types.Type) (types.Type, bool) {
	elemOf := func(t types.Type) (types.Type, bool) {
		s, ok := strings.CutPrefix(string(t), "chan[")
		if !ok {
			return "", false
		}
		return types.Type(strings.TrimSuffix(s, "]")), true
	}
	switch e.Callee {
	case "channel":
		if len(e.Arguments) == 2 {
			if s, ok := e.Arguments[1].(*ast.StringLiteral); ok {
				return types.Type("chan[" + s.Value + "]"), true
			}
		}
	case "send":
		if len(argTypes) == 2 {
			if el, ok := elemOf(argTypes[0]); ok && scalarType(el) && scalarType(argTypes[1]) && el != argTypes[1] {
				c.errorf("send: channel of %s, got %s", el, argTypes[1])
			}
		}
	case "recv":
		if len(argTypes) == 1 {
			if el, ok := elemOf(argTypes[0]); ok && scalarType(el) {
				return el, true
			}
		}
	case "select":
		return types.Array, true
	}
	return "", false
}

// declType : type déclaré ; un paramètre de type T devient "type:T".
func declType(fn *ast.FunctionDeclaration, t string) types.Type {
	for _, tp := range fn.TypeParams {
		if tp == t {
			return types.Type("type:" + t)
		}
	}
	return types.ParamType(t)
}

// typeParam : le type est-il un paramètre de type (et lequel) ?
func typeParam(t types.Type) (string, bool) {
	return strings.CutPrefix(string(t), "type:")
}

// funcSymbol : symbole d'une fonction déclarée (arité, types déclarés).
func funcSymbol(fn *ast.FunctionDeclaration) types.Symbol {
	sym := types.Symbol{Name: fn.Name, Type: types.Func, Arity: len(fn.Parameters),
		Ret: declType(fn, fn.ReturnType), Cons: fn.Constraints}
	for _, p := range fn.Parameters {
		sym.Params = append(sym.Params, declType(fn, p.Type))
	}
	return sym
}

// scalarType : types dont on vérifie la cohérence (les autres annotations,
// comme un nom de struct, ne sont pas vérifiées).
func scalarType(t types.Type) bool {
	return t == types.Int || t == types.Float || t == types.String || t == types.Bool || t == types.Array
}

// builtinResult : type du résultat des builtins dont il est toujours le même.
var builtinResult = map[string]types.Type{
	"len": types.Int, "str": types.String, "int": types.Int, "float": types.Float,
	"upper": types.String, "lower": types.String, "trim": types.String, "join": types.String,
	"replace": types.String, "repeat": types.String, "chr": types.String, "format": types.String,
	"read_file": types.String, "json_str": types.String, "date": types.String, "exec": types.String,
	"contains": types.Bool, "has": types.Bool, "exists": types.Bool, "match": types.Bool,
	"ord": types.Int, "now": types.Int, "random_int": types.Int, "floor": types.Int,
	"ceil": types.Int, "round": types.Int, "sqrt": types.Float, "pow": types.Float,
	"random": types.Float, "split": types.Array, "keys": types.Array, "range": types.Array,
	"sort": types.Array, "push": types.Array, "read_lines": types.Array, "find_all": types.Array,
	"list_dir": types.Array, "cli_args": types.Array, "type_of": types.String,
	"type_name": types.String, "parallel_map": types.Array,
	"json_pretty": types.String, "starts_with": types.Bool, "ends_with": types.Bool, "equal": types.Bool,
	"is_dir": types.Bool, "matches": types.Bool,
}

func contains(list []string, s string) bool {
	for _, x := range list {
		if x == s {
			return true
		}
	}
	return false
}
