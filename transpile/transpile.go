// Package transpile génère du code Go à partir d'un AST Zix.
//
// C'est le backend « natif » : au lieu d'interpréter, on émet du Go que le
// toolchain Go compile et optimise. Un programme Zix transpilé tourne donc à la
// vitesse de Go.
//
// Couvre : fonctions, variables, if/else, while, break/continue, arithmétique,
// comparaisons, logique, print, et les tableaux (`[]T`, len, push, index `x[i]`).
// Pas encore : structures, maps, énums, emprunts, for..in (erreur claire).
package transpile

import (
	"fmt"
	"strings"

	"hafizbkrcompiler/ast"
)

type Transpiler struct {
	buf    strings.Builder
	errs   []string
	scopes []map[string]string // nom -> type Go (pour l'inférence)

	structs     map[string]*ast.StructDeclaration // nom -> déclaration (ordre des champs)
	structOrder []string                          // noms dans l'ordre de déclaration
	fieldTypes  map[string]map[string]string      // struct -> champ -> type Go inféré
	enums       map[string]bool                   // noms des énums (Nom.MEMBRE -> "MEMBRE")
	usesMaps    bool                              // le programme utilise map() : émettre le helper
	refParams   map[string]bool                   // paramètres référence (pointeurs Go) à déréférencer
	// lines : le programme divise (zdiv / zmod) ; la ligne courante zl est
	// alors tenue exactement comme dans le mode dynamique (zrt.L), pour que
	// « line N: division by zero » soit identique.
	lines bool
	ntmp  int // temporaires générés (bornes de range)
}

// Generate renvoie le source Go d'un programme et la liste d'erreurs.
//
// Deux modes : le mode TYPÉ (Go natif, int64/string : la vitesse de Go) pour
// les programmes qu'il traduit exactement, et le mode DYNAMIQUE (valeurs Zix +
// runtime zrt) pour tout le reste. Le résultat a toujours la sémantique de
// l'interpréteur.
func Generate(prog *ast.Program) (string, []string) {
	if ok, div := typedSafe(prog); ok {
		return generateTyped(prog, div)
	}
	return generateDynamic(prog)
}

// GenerateDynamic force le mode dynamique (tests, comparaisons).
func GenerateDynamic(prog *ast.Program) (string, []string) { return generateDynamic(prog) }

// typedSafe : le mode typé est réservé aux programmes qu'il traduit à
// l'identique (pour l'instant : aucun ; voir typed_safe.go).
var typedSafe = func(prog *ast.Program) (ok, div bool) { return false, false }

func generateTyped(prog *ast.Program, div bool) (string, []string) {
	t := &Transpiler{
		lines:      div,
		structs:    map[string]*ast.StructDeclaration{},
		fieldTypes: map[string]map[string]string{},
		enums:      map[string]bool{},
		refParams:  map[string]bool{},
	}
	t.push()
	t.collectStructs(prog) // infère les types (champs, énums, maps) avant de générer

	var funcs []*ast.FunctionDeclaration
	var top []ast.Statement
	for _, s := range prog.Statements {
		if fn, ok := s.(*ast.FunctionDeclaration); ok {
			funcs = append(funcs, fn)
			t.scope()[fn.Name] = goType(fn.ReturnType) // type de retour, pour inférer un appel
		} else {
			top = append(top, s)
		}
	}

	t.line(0, "package main")
	t.line(0, "")
	// Profondeur d'appel bornée (comme l'interpréteur) dès qu'il y a des
	// fonctions : la pile Zix est relevée sur la pile Go en cas d'erreur.
	traced := t.lines || len(funcs) > 0
	if traced {
		t.line(0, `import (`)
		t.line(1, `"fmt"`)
		t.line(1, `"os"`)
		t.line(1, `"runtime"`)
		t.line(1, `"strings"`)
		t.line(0, `)`)
	} else {
		t.line(0, `import "fmt"`)
	}
	t.line(0, "")
	t.line(0, "var _ = fmt.Println")
	t.line(0, "")
	if traced {
		t.emitTraceHelpers(funcs)
	}
	if t.lines {
		t.line(0, "var zl int // ligne courante (messages d'erreur)")
		t.line(0, "")
		t.line(0, "func zfail(msg string) {")
		t.line(1, "if zl > 0 {")
		t.line(2, `msg = fmt.Sprintf("line %d: %s", zl, msg)`)
		t.line(1, "}")
		t.line(1, "tr, _ := ztrace(0, zl)")
		t.line(1, "fmt.Fprintln(os.Stderr, msg+tr)")
		t.line(1, "os.Exit(1)")
		t.line(0, "}")
		t.line(0, "")
		t.line(0, "func zdiv(a, b int) int {")
		t.line(1, "if b == 0 {")
		t.line(2, `zfail("division by zero")`)
		t.line(1, "}")
		t.line(1, "return a / b")
		t.line(0, "}")
		t.line(0, "")
		t.line(0, "func zmod(a, b int) int {")
		t.line(1, "if b == 0 {")
		t.line(2, `zfail("modulo by zero")`)
		t.line(1, "}")
		t.line(1, "return a % b")
		t.line(0, "}")
		t.line(0, "")
	}
	if t.usesMaps {
		t.emitMapHelper()
	}
	for _, name := range t.structOrder { // définitions de structures
		decl := t.structs[name]
		t.line(0, "type "+name+" struct {")
		for _, f := range decl.Fields {
			ft := t.fieldTypes[name][f]
			if ft == "" {
				ft = "any"
			}
			t.line(1, f+" "+ft)
		}
		t.line(0, "}")
		t.line(0, "")
	}
	for _, fn := range funcs {
		t.genFunc(fn)
		t.line(0, "")
	}
	t.line(0, "func main() {")
	if len(funcs) > 0 {
		t.line(1, "const zd = 1")
	}
	t.push()
	t.genBody(top, 1)
	t.pop()
	t.line(0, "}")

	return t.buf.String(), t.errs
}

// emitMapHelper écrit un dictionnaire générique qui PRÉSERVE l'ordre d'insertion
// (comme les maps de Zix), contrairement aux maps natives de Go.
func (t *Transpiler) emitMapHelper() {
	for _, l := range []string{
		"type zixMap[V any] struct {",
		"\tkeys []string",
		"\tvals map[string]V",
		"}",
		"func newZixMap[V any]() *zixMap[V] { return &zixMap[V]{vals: map[string]V{}} }",
		"func (m *zixMap[V]) put(k string, v V) {",
		"\tif _, ok := m.vals[k]; !ok {",
		"\t\tm.keys = append(m.keys, k)",
		"\t}",
		"\tm.vals[k] = v",
		"}",
		"func (m *zixMap[V]) get(k string) V     { return m.vals[k] }",
		"func (m *zixMap[V]) has(k string) bool  { _, ok := m.vals[k]; return ok }",
		"func (m *zixMap[V]) keysList() []string { return m.keys }",
		"func (m *zixMap[V]) length() int        { return len(m.keys) }",
	} {
		t.line(0, l)
	}
	t.line(0, "")
}

// mapValType extrait V de "*zixMap[V]".
func mapValType(ty string) string {
	ty = strings.TrimPrefix(ty, "*zixMap[")
	return strings.TrimSuffix(ty, "]")
}

// literalType renvoie le type Go d'un littéral scalaire, ou "" sinon.
func literalType(e ast.Expression) string {
	switch e.(type) {
	case *ast.IntegerLiteral:
		return "int"
	case *ast.StringLiteral:
		return "string"
	case *ast.BooleanLiteral:
		return "bool"
	default:
		return ""
	}
}

// collectStructs parcourt l'AST pour enregistrer les structures et inférer le
// type de chaque champ depuis ses littéraux de construction (any sinon).
func (t *Transpiler) collectStructs(prog *ast.Program) {
	record := func(sl *ast.StructLiteral) {
		ft, ok := t.fieldTypes[sl.Name]
		if !ok {
			ft = map[string]string{}
			t.fieldTypes[sl.Name] = ft
		}
		for _, f := range sl.Fields {
			lt := literalType(f.Value)
			if lt == "" {
				ft[f.Name] = "any" // alimenté par une variable/expression : type dynamique
			} else if cur, seen := ft[f.Name]; !seen {
				ft[f.Name] = lt
			} else if cur != lt && cur != "any" {
				ft[f.Name] = "any"
			}
		}
	}

	var walkExpr func(ast.Expression)
	walkExpr = func(e ast.Expression) {
		switch n := e.(type) {
		case *ast.StructLiteral:
			record(n)
			for _, f := range n.Fields {
				walkExpr(f.Value)
			}
		case *ast.InfixExpression:
			walkExpr(n.Left)
			walkExpr(n.Right)
		case *ast.PrefixExpression:
			walkExpr(n.Right)
		case *ast.IndexExpression:
			walkExpr(n.Left)
			walkExpr(n.Index)
		case *ast.FieldAccess:
			walkExpr(n.Target)
		case *ast.ArrayLiteral:
			for _, el := range n.Elements {
				walkExpr(el)
			}
		case *ast.CallExpression:
			if n.Callee == "map" {
				t.usesMaps = true
			}
			for _, a := range n.Arguments {
				walkExpr(a)
			}
		}
	}

	var walkStmts func([]ast.Statement)
	walkStmts = func(stmts []ast.Statement) {
		for _, s := range stmts {
			switch n := s.(type) {
			case *ast.StructDeclaration:
				if _, seen := t.structs[n.Name]; !seen {
					t.structOrder = append(t.structOrder, n.Name)
				}
				t.structs[n.Name] = n
				if t.fieldTypes[n.Name] == nil {
					t.fieldTypes[n.Name] = map[string]string{}
				}
			case *ast.EnumDeclaration:
				t.enums[n.Name] = true
			case *ast.VariableDeclaration:
				walkExpr(n.Value)
			case *ast.AssignStatement:
				walkExpr(n.Value)
			case *ast.FieldAssignStatement:
				walkExpr(n.Target)
				walkExpr(n.Value)
			case *ast.ReturnStatement:
				if n.Value != nil {
					walkExpr(n.Value)
				}
			case *ast.ExpressionStatement:
				walkExpr(n.Expression)
			case *ast.IfStatement:
				walkExpr(n.Condition)
				walkStmts(n.Consequence.Statements)
				if n.Alternative != nil {
					walkStmts(n.Alternative.Statements)
				}
			case *ast.WhileStatement:
				walkExpr(n.Condition)
				walkStmts(n.Body.Statements)
			case *ast.ForStatement:
				walkExpr(n.Iterable)
				walkStmts(n.Body.Statements)
			case *ast.FunctionDeclaration:
				walkStmts(n.Body.Statements)
			}
		}
	}
	walkStmts(prog.Statements)
}

// --- portées -------------------------------------------------------------

func (t *Transpiler) push()                    { t.scopes = append(t.scopes, map[string]string{}) }
func (t *Transpiler) pop()                     { t.scopes = t.scopes[:len(t.scopes)-1] }
func (t *Transpiler) scope() map[string]string { return t.scopes[len(t.scopes)-1] }

func (t *Transpiler) lookup(name string) string {
	for i := len(t.scopes) - 1; i >= 0; i-- {
		if ty, ok := t.scopes[i][name]; ok {
			return ty
		}
	}
	return ""
}

func (t *Transpiler) errorf(format string, a ...any) {
	t.errs = append(t.errs, fmt.Sprintf(format, a...))
}

func (t *Transpiler) line(depth int, s string) {
	t.buf.WriteString(strings.Repeat("\t", depth))
	t.buf.WriteString(s)
	t.buf.WriteString("\n")
}

// goType traduit un type Zix en type Go.
func goType(zix string) string {
	switch zix {
	case "int":
		return "int"
	case "string":
		return "string"
	case "bool":
		return "bool"
	default:
		return ""
	}
}

func (t *Transpiler) genFunc(fn *ast.FunctionDeclaration) {
	t.push()
	params := make([]string, len(fn.Parameters))
	for i, p := range fn.Parameters {
		bt := goParamType(p.Type)
		t.scope()[p.Name] = bt
		if p.Ref {
			params[i] = p.Name + " *" + bt // emprunt -> pointeur Go
			t.refParams[p.Name] = true
		} else {
			params[i] = p.Name + " " + bt
		}
	}
	ret := goType(fn.ReturnType)
	if ret != "" {
		ret = " " + ret
	}
	if t.lines { // zrt.Call fixe la ligne de l'appel, arguments évalués
		params = append([]string{"zl0 int"}, params...)
	}
	params = append([]string{"zd int"}, params...) // profondeur d'appel (main : 1)
	t.line(0, fmt.Sprintf("func %s(%s)%s {", fn.Name, strings.Join(params, ", "), ret))
	t.line(1, "if zd > zmaxd {")
	t.line(2, "zoverflow()")
	t.line(1, "}")
	if t.lines {
		t.line(1, "zl = zl0")
	}
	t.genBody(fn.Body.Statements, 1)
	for _, p := range fn.Parameters {
		if p.Ref {
			delete(t.refParams, p.Name)
		}
	}
	t.pop()
	t.line(0, "}")
}

// goParamType : type Go d'un paramètre (int/string/bool, ou un nom de structure).
func goParamType(zix string) string {
	if g := goType(zix); g != "" {
		return g
	}
	return zix
}

// genBody enregistre d'abord le type des tableaux déclarés (pour les tableaux
// vides, via le premier push), puis génère les instructions.
func (t *Transpiler) genBody(stmts []ast.Statement, depth int) {
	t.registerArrayTypes(stmts)
	for _, s := range stmts {
		t.genStmt(s, depth)
	}
}

// registerArrayTypes infère le type Go des variables tableau : depuis le premier
// élément, ou (tableau vide) depuis le premier `push(x, v)` trouvé plus loin.
func (t *Transpiler) registerArrayTypes(stmts []ast.Statement) {
	for i, s := range stmts {
		vd, ok := s.(*ast.VariableDeclaration)
		if !ok {
			continue
		}
		switch v := vd.Value.(type) {
		case *ast.ArrayLiteral:
			if len(v.Elements) > 0 {
				t.scope()[vd.Name] = "[]" + t.inferType(v.Elements[0])
			} else if et := t.findPushElemType(vd.Name, stmts[i+1:]); et != "" {
				t.scope()[vd.Name] = "[]" + et
			} else {
				t.scope()[vd.Name] = "[]" // élément inconnu : signalé à la génération
			}
		case *ast.CallExpression:
			if v.Callee == "map" {
				vt := t.findPutValType(vd.Name, stmts[i+1:])
				if vt == "" {
					vt = "any"
				}
				t.scope()[vd.Name] = "*zixMap[" + vt + "]"
			}
		}
	}
}

// findPutValType cherche `put(m, k, v)` et renvoie le type Go de v.
func (t *Transpiler) findPutValType(name string, stmts []ast.Statement) string {
	var fromCall func(ast.Expression) string
	fromCall = func(e ast.Expression) string {
		call, ok := e.(*ast.CallExpression)
		if !ok || call.Callee != "put" || len(call.Arguments) != 3 {
			return ""
		}
		if id, ok := call.Arguments[0].(*ast.Identifier); ok && id.Name == name {
			return t.inferType(call.Arguments[2])
		}
		return ""
	}
	for _, s := range stmts {
		switch n := s.(type) {
		case *ast.ExpressionStatement:
			if vt := fromCall(n.Expression); vt != "" {
				return vt
			}
		case *ast.IfStatement:
			if vt := t.findPutValType(name, n.Consequence.Statements); vt != "" {
				return vt
			}
			if n.Alternative != nil {
				if vt := t.findPutValType(name, n.Alternative.Statements); vt != "" {
					return vt
				}
			}
		case *ast.WhileStatement:
			if vt := t.findPutValType(name, n.Body.Statements); vt != "" {
				return vt
			}
		case *ast.ForStatement:
			if vt := t.findPutValType(name, n.Body.Statements); vt != "" {
				return vt
			}
		}
	}
	return ""
}

// findPushElemType cherche `x = push(x, v)` ou `push(x, v)` (même en boucle/if)
// et renvoie le type Go de v.
func (t *Transpiler) findPushElemType(name string, stmts []ast.Statement) string {
	for _, s := range stmts {
		switch n := s.(type) {
		case *ast.AssignStatement:
			if n.Name == name {
				if et := t.pushElem(n.Value); et != "" {
					return et
				}
			}
		case *ast.ExpressionStatement:
			if et := t.pushElem(n.Expression); et != "" {
				return et
			}
		case *ast.IfStatement:
			if et := t.findPushElemType(name, n.Consequence.Statements); et != "" {
				return et
			}
			if n.Alternative != nil {
				if et := t.findPushElemType(name, n.Alternative.Statements); et != "" {
					return et
				}
			}
		case *ast.WhileStatement:
			if et := t.findPushElemType(name, n.Body.Statements); et != "" {
				return et
			}
		case *ast.ForStatement:
			if et := t.findPushElemType(name, n.Body.Statements); et != "" {
				return et
			}
		}
	}
	return ""
}

// pushElem : si e est `push(_, v)`, renvoie le type de v.
func (t *Transpiler) pushElem(e ast.Expression) string {
	call, ok := e.(*ast.CallExpression)
	if !ok || call.Callee != "push" || len(call.Arguments) != 2 {
		return ""
	}
	return t.inferType(call.Arguments[1])
}

func (t *Transpiler) genStmt(s ast.Statement, depth int) {
	switch n := s.(type) {
	case *ast.VariableDeclaration:
		if al, ok := n.Value.(*ast.ArrayLiteral); ok {
			gt := t.lookup(n.Name)
			elem := strings.TrimPrefix(gt, "[]")
			if elem == "" {
				t.errorf("Go transpiler: cannot infer element type of empty array '%s' (push to it)", n.Name)
				elem = "any"
			}
			t.line(depth, fmt.Sprintf("%s := []%s{%s}", n.Name, elem, t.exprList(al.Elements)))
			return
		}
		if call, ok := n.Value.(*ast.CallExpression); ok && call.Callee == "map" {
			vt := mapValType(t.lookup(n.Name))
			if vt == "" {
				vt = "any"
			}
			t.line(depth, fmt.Sprintf("%s := newZixMap[%s]()", n.Name, vt))
			return
		}
		t.scope()[n.Name] = t.inferType(n.Value)
		t.setl(depth, n.Line)
		t.line(depth, n.Name+" := "+t.genExpr(n.Value))
		t.line(depth, "_ = "+n.Name) // Go refuse une variable déclarée mais inutilisée
	case *ast.AssignStatement:
		t.setl(depth, n.Line)
		if t.refParams[n.Name] { // écriture à travers la référence mutable
			t.line(depth, "*"+n.Name+" = "+t.genExpr(n.Value))
		} else {
			t.line(depth, n.Name+" = "+t.genExpr(n.Value))
		}
	case *ast.ReturnStatement:
		if n.Value == nil {
			t.line(depth, "return")
		} else {
			t.setl(depth, trackedLine(n.Value))
			t.line(depth, "return "+t.genExpr(n.Value))
		}
	case *ast.ExpressionStatement:
		t.setl(depth, trackedLine(n.Expression))
		if call, ok := n.Expression.(*ast.CallExpression); ok {
			t.line(depth, t.genExpr(n.Expression))
			if call.Callee == "print" {
				t.setl(depth, call.Line) // zrt.CallB : ligne fixée après les arguments
			}
		} else {
			t.line(depth, "_ = "+t.genExpr(n.Expression))
		}
	case *ast.BreakStatement:
		t.line(depth, "break")
	case *ast.ContinueStatement:
		t.line(depth, "continue")
	case *ast.IfStatement:
		t.setl(depth, trackedLine(n.Condition))
		t.line(depth, "if "+t.genExpr(n.Condition)+" {")
		t.push()
		t.genBody(n.Consequence.Statements, depth+1)
		t.pop()
		if n.Alternative != nil {
			t.line(depth, "} else {")
			t.push()
			t.genBody(n.Alternative.Statements, depth+1)
			t.pop()
		}
		t.line(depth, "}")
	case *ast.WhileStatement:
		t.setl(depth, n.Line)
		if cl := trackedLine(n.Condition); t.lines && cl > 0 {
			t.line(depth, "for {")
			t.setl(depth+1, cl)
			t.line(depth+1, "if !("+t.genExpr(n.Condition)+") {")
			t.line(depth+2, "break")
			t.line(depth+1, "}")
		} else {
			t.line(depth, "for "+t.genExpr(n.Condition)+" {")
		}
		t.push()
		t.genBody(n.Body.Statements, depth+1)
		t.pop()
		t.line(depth, "}")
	case *ast.ForStatement:
		t.genFor(n, depth)
	case *ast.StructDeclaration, *ast.EnumDeclaration:
		// Structures émises en en-tête ; énums = constantes chaînes à l'usage.
	case *ast.FieldAssignStatement:
		t.line(depth, t.genExpr(n.Target)+"."+n.Field+" = "+t.genExpr(n.Value))
	case *ast.IndexAssignStatement:
		t.line(depth, t.genExpr(n.Target)+"["+t.genExpr(n.Index)+"] = "+t.genExpr(n.Value))
	default:
		t.errorf("Go transpiler: unsupported statement: %T", s)
	}
}

// genFor traduit `for v in it` en `for _, v := range it`. Pour une chaîne, la
// variable de boucle est convertie en chaîne d'un caractère (sémantique Zix).
func (t *Transpiler) genFor(n *ast.ForStatement, depth int) {
	if call, ok := n.Iterable.(*ast.CallExpression); ok && call.Callee == "range" {
		t.genRange(n, call, depth)
		return
	}
	it := t.inferType(n.Iterable)
	t.push()
	if it == "string" {
		rune := fmt.Sprintf("_r%d", depth)
		t.scope()[n.Var] = "string"
		t.line(depth, "for _, "+rune+" := range "+t.genExpr(n.Iterable)+" {")
		t.line(depth+1, n.Var+" := string("+rune+")")
		t.line(depth+1, "_ = "+n.Var)
		t.genBody(n.Body.Statements, depth+1)
	} else {
		elem := strings.TrimPrefix(it, "[]")
		if elem == "" || elem == it {
			elem = "int"
		}
		t.scope()[n.Var] = elem
		t.line(depth, "for _, "+n.Var+" := range "+t.genExpr(n.Iterable)+" {")
		t.line(depth+1, "_ = "+n.Var)
		t.genBody(n.Body.Statements, depth+1)
	}
	t.pop()
	t.line(depth, "}")
}

func (t *Transpiler) exprList(es []ast.Expression) string {
	parts := make([]string, len(es))
	for i, e := range es {
		parts[i] = t.genExpr(e)
	}
	return strings.Join(parts, ", ")
}

func (t *Transpiler) genExpr(e ast.Expression) string {
	switch n := e.(type) {
	case *ast.IntegerLiteral:
		return fmt.Sprintf("%d", n.Value)
	case *ast.StringLiteral:
		return fmt.Sprintf("%q", n.Value)
	case *ast.BooleanLiteral:
		if n.Value {
			return "true"
		}
		return "false"
	case *ast.Identifier:
		if t.refParams[n.Name] {
			return "(*" + n.Name + ")" // déréférencement auto d'un paramètre référence
		}
		return n.Name
	case *ast.BorrowExpression:
		return "&" + n.Name // ref x / ref mut x -> &x
	case *ast.PrefixExpression:
		return "(" + n.Operator + t.genExpr(n.Right) + ")"
	case *ast.InfixExpression:
		if t.lines && (n.Operator == "/" || n.Operator == "%") {
			f := "zdiv"
			if n.Operator == "%" {
				f = "zmod"
			}
			return f + "(" + t.genExpr(n.Left) + ", " + t.genExpr(n.Right) + ")"
		}
		return "(" + t.genExpr(n.Left) + " " + n.Operator + " " + t.genExpr(n.Right) + ")"
	case *ast.ArrayLiteral:
		if len(n.Elements) == 0 {
			t.errorf("Go transpiler: empty array literal needs a typed variable")
			return "nil"
		}
		return "[]" + t.inferType(n.Elements[0]) + "{" + t.exprList(n.Elements) + "}"
	case *ast.IndexExpression:
		if t.inferType(n.Left) == "string" {
			// Zix: s[i] renvoie une chaîne d'un caractère ; Go: byte -> string(...)
			return "string(" + t.genExpr(n.Left) + "[" + t.genExpr(n.Index) + "])"
		}
		return t.genExpr(n.Left) + "[" + t.genExpr(n.Index) + "]"
	case *ast.StructLiteral:
		parts := make([]string, len(n.Fields))
		for i, f := range n.Fields {
			parts[i] = f.Name + ": " + t.genExpr(f.Value)
		}
		return n.Name + "{" + strings.Join(parts, ", ") + "}"
	case *ast.FieldAccess:
		if id, ok := n.Target.(*ast.Identifier); ok && t.enums[id.Name] {
			return fmt.Sprintf("%q", n.Field) // Nom.MEMBRE -> "MEMBRE"
		}
		return t.genExpr(n.Target) + "." + n.Field
	case *ast.CallExpression:
		return t.genCall(n)
	default:
		t.errorf("Go transpiler: unsupported expression: %T", e)
		return "/* unsupported */ 0"
	}
}

func (t *Transpiler) genCall(n *ast.CallExpression) string {
	switch n.Callee {
	case "print":
		return "fmt.Println(" + t.exprList(n.Arguments) + ")"
	case "len":
		if len(n.Arguments) == 1 && strings.HasPrefix(t.inferType(n.Arguments[0]), "*zixMap[") {
			return t.genExpr(n.Arguments[0]) + ".length()"
		}
		return "len(" + t.exprList(n.Arguments) + ")"
	case "map":
		return "newZixMap[any]()" // cas hors `var m = map()` : type dynamique
	case "put":
		return t.genExpr(n.Arguments[0]) + ".put(" + t.genExpr(n.Arguments[1]) + ", " + t.genExpr(n.Arguments[2]) + ")"
	case "get":
		return t.genExpr(n.Arguments[0]) + ".get(" + t.genExpr(n.Arguments[1]) + ")"
	case "has":
		return t.genExpr(n.Arguments[0]) + ".has(" + t.genExpr(n.Arguments[1]) + ")"
	case "keys":
		return t.genExpr(n.Arguments[0]) + ".keysList()"
	case "push":
		return "append(" + t.exprList(n.Arguments) + ")"
	case "slice":
		if len(n.Arguments) != 3 {
			t.errorf("Go transpiler: slice expects 3 arguments")
			return "nil"
		}
		return t.genExpr(n.Arguments[0]) + "[" + t.genExpr(n.Arguments[1]) + ":" + t.genExpr(n.Arguments[2]) + "]"
	default: // fonction Zix (seuls appels admis par le mode typé)
		args := t.exprList(n.Arguments)
		if args != "" {
			args = ", " + args
		}
		if t.lines {
			args = fmt.Sprintf(", %d", n.Line) + args
		}
		// /*line*/ : la pile Go donne la ligne Zix de l'appel (traces d'erreur).
		return fmt.Sprintf("/*line zix:%d:1*/%s(zd + 1%s)", n.Line, n.Callee, args)
	}
}

// emitTraceHelpers écrit la limite de profondeur et le relevé de la pile Zix
// (noms et lignes d'appel, lus sur la pile Go grâce aux directives /*line*/),
// au même format que l'interpréteur (milieu abrégé au-delà de 20 lignes).
func (t *Transpiler) emitTraceHelpers(funcs []*ast.FunctionDeclaration) {
	names := make([]string, len(funcs))
	for k, fn := range funcs {
		names[k] = fmt.Sprintf("%q: true", fn.Name)
	}
	for _, l := range []string{
		"const zmaxd = 16384 // interp.MaxCallDepth",
		"",
		"var zfuncs = map[string]bool{" + strings.Join(names, ", ") + "}",
		"",
		"// ztrace : pile Zix (la plus profonde d'abord), sans ses skip premiers",
		"// frames ; top (si > 0) remplace la ligne du plus profond. Renvoie aussi",
		"// la ligne du plus profond.",
		"func ztrace(skip, top int) (string, int) {",
		"\tpcs := make([]uintptr, 1024)",
		"\tfor runtime.Callers(1, pcs) == len(pcs) {",
		"\t\tpcs = make([]uintptr, 2*len(pcs))",
		"\t}",
		"\tframes := runtime.CallersFrames(pcs[:runtime.Callers(1, pcs)])",
		"\tvar tr []string",
		"\tfor {",
		"\t\tf, more := frames.Next()",
		"\t\tname := strings.TrimPrefix(f.Function, \"main.\")",
		"\t\tif zfuncs[name] || name == \"main\" {",
		"\t\t\tif skip > 0 {",
		"\t\t\t\tskip--",
		"\t\t\t} else {",
		"\t\t\t\tline := f.Line",
		"\t\t\t\tif len(tr) == 0 {",
		"\t\t\t\t\tif top > 0 {",
		"\t\t\t\t\t\tline = top",
		"\t\t\t\t\t}",
		"\t\t\t\t\ttop = line",
		"\t\t\t\t}",
		"\t\t\t\ttr = append(tr, fmt.Sprintf(\"\\n  in %s, line %d\", name, line))",
		"\t\t\t}",
		"\t\t}",
		"\t\tif !more {",
		"\t\t\tbreak",
		"\t\t}",
		"\t}",
		"\tif len(tr) <= 1 { // erreur dans le programme principal : pas de pile",
		"\t\treturn \"\", top",
		"\t}",
		"\tif len(tr) > 20 {",
		"\t\tmid := fmt.Sprintf(\"\\n  ... (%d more calls)\", len(tr)-20)",
		"\t\ttr = append(append(append([]string{}, tr[:10]...), mid), tr[len(tr)-10:]...)",
		"\t}",
		"\treturn strings.Join(tr, \"\"), top",
		"}",
		"",
		"// zoverflow : appel au-delà de zmaxd (l'appelé, qui l'a détecté, n'est",
		"// pas dans la pile, comme pour l'interpréteur).",
		"//",
		"//go:noinline",
		"func zoverflow() {",
		"\ttr, line := ztrace(1, 0)",
		"\tfmt.Fprintln(os.Stderr, fmt.Sprintf(\"line %d: stack overflow (too much recursion)\", line)+tr)",
		"\tos.Exit(1)",
		"}",
		"",
	} {
		t.buf.WriteString(l + "\n")
	}
}

// genRange : for v in range(a, b) devient une boucle compteur (même ordre
// d'évaluation que l'interpréteur : bornes une fois, puis le corps). La
// variable de boucle est une copie : la modifier ne change pas l'itération.
func (t *Transpiler) genRange(n *ast.ForStatement, call *ast.CallExpression, depth int) {
	t.setl(depth, n.Line)
	t.ntmp++
	a, b := fmt.Sprintf("zra%d", t.ntmp), fmt.Sprintf("zrb%d", t.ntmp)
	start, end := "0", t.genExpr(call.Arguments[0])
	if len(call.Arguments) == 2 {
		start, end = t.genExpr(call.Arguments[0]), t.genExpr(call.Arguments[1])
	}
	t.line(depth, fmt.Sprintf("%s, %s := %s, %s", a, b, start, end))
	t.setl(depth, call.Line) // zrt.CallB(range) : ligne fixée après les arguments
	t.line(depth, fmt.Sprintf("for ; %s < %s; %s++ {", a, b, a))
	t.push()
	t.scope()[n.Var] = "int"
	t.line(depth+1, n.Var+" := "+a)
	t.line(depth+1, "_ = "+n.Var)
	t.genBody(n.Body.Statements, depth+1)
	t.pop()
	t.line(depth, "}")
}

// setl reproduit zrt.L du mode dynamique (mode typé avec divisions).
func (t *Transpiler) setl(depth, line int) {
	if t.lines && line > 0 {
		t.line(depth, fmt.Sprintf("zl = %d", line))
	}
}

// inferType devine le type Go d'une expression.
func (t *Transpiler) inferType(e ast.Expression) string {
	switch n := e.(type) {
	case *ast.IntegerLiteral:
		return "int"
	case *ast.StringLiteral:
		return "string"
	case *ast.BooleanLiteral:
		return "bool"
	case *ast.Identifier:
		if ty := t.lookup(n.Name); ty != "" {
			return ty
		}
		return "int"
	case *ast.PrefixExpression:
		if n.Operator == "!" {
			return "bool"
		}
		return "int"
	case *ast.InfixExpression:
		switch n.Operator {
		case "==", "!=", "<", ">", "<=", ">=", "&&", "||":
			return "bool"
		case "+":
			if t.inferType(n.Left) == "string" {
				return "string"
			}
			return "int"
		default:
			return "int"
		}
	case *ast.ArrayLiteral:
		if len(n.Elements) > 0 {
			return "[]" + t.inferType(n.Elements[0])
		}
		return "[]int"
	case *ast.IndexExpression:
		lt := t.inferType(n.Left)
		if lt == "string" {
			return "string"
		}
		return strings.TrimPrefix(lt, "[]")
	case *ast.BorrowExpression:
		return t.lookup(n.Name) // type de base de la variable empruntée
	case *ast.StructLiteral:
		return n.Name
	case *ast.FieldAccess:
		if id, ok := n.Target.(*ast.Identifier); ok && t.enums[id.Name] {
			return "string" // Nom.MEMBRE est une chaîne
		}
		if ft, ok := t.fieldTypes[t.inferType(n.Target)]; ok {
			if ty := ft[n.Field]; ty != "" {
				return ty
			}
		}
		return "any"
	case *ast.CallExpression:
		switch n.Callee {
		case "len":
			return "int"
		case "has":
			return "bool"
		case "keys":
			return "[]string"
		case "map":
			return "*zixMap[any]"
		case "get":
			if len(n.Arguments) > 0 {
				return mapValType(t.inferType(n.Arguments[0]))
			}
		case "push", "slice":
			if len(n.Arguments) > 0 {
				return t.inferType(n.Arguments[0])
			}
		default:
			if ty := t.lookup(n.Callee); ty != "" {
				return ty
			}
		}
		return "int"
	default:
		return "int"
	}
}
