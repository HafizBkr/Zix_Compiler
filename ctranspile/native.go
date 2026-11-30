package ctranspile

// Boucles natives (versionnement) : une boucle numérique est générée deux
// fois, en C natif (int64_t, double, éléments lus sans boîte) et en code
// générique. À l'entrée, des préconditions vérifiées à l'exécution (types des
// variables, homogénéité des tableaux, en O(1) grâce au cache ZArr.hom)
// choisissent la version. Les annotations de type ne servent que d'indices :
// si elles sont fausses, la version générique s'exécute, avec le même
// résultat. La version native reproduit l'ordre d'évaluation, les mises à jour
// de zline et les erreurs du code générique.

import (
	"fmt"
	"strconv"
	"strings"

	"hafizbkrcompiler/ast"
)

const (
	nNone = iota
	nInt
	nFloat
	nBool
	nStruct     // struct (variable de boucle sur un tableau de structs)
	nArr    = 8 // + type des éléments
)

var nCType = map[int]string{nInt: "int64_t", nFloat: "double", nBool: "int", nStruct: "V"}
var nTag = map[int]string{nInt: "ZINT", nFloat: "ZFLOAT", nBool: "ZBOOL"}
var nBox = map[int]string{nInt: "zr_int", nFloat: "zr_float", nBool: "zr_bool"}

// nvar : variable vue par la boucle native.
type nvar struct {
	t        int
	c        string                 // nom C natif (scalaire) ou ZArr * (tableau)
	outer    bool                   // déclarée avant la boucle (chargée puis réécrite)
	assigned bool                   // modifiée dans la boucle (réécrite à la sortie)
	access   string                 // valeur V d'origine (variable extérieure)
	ref      bool                   // tableau atteint à travers un emprunt
	vname    string                 // tableau : sa valeur V (après déréférencement)
	sdecl    *ast.StructDeclaration // structs : leur déclaration
	used     map[int]int            // tableau de structs : champs lus -> type natif
	src      *nvar                  // variable de boucle : le tableau parcouru
}

type nloop struct {
	g      *cdyn
	scopes []map[string]*nvar
	outer  map[string]*nvar
	order  []string // variables extérieures, dans l'ordre de rencontre
	lines  []string
	ind    int
	ok     bool
	why    string
}

// nativeHints : type probable de chaque variable d'une fonction (annotations,
// littéraux, push d'un littéral) ; vérifié à l'exécution, jamais supposé.
func nativeHints(params []*ast.Param, body []ast.Statement) map[string]string {
	h := map[string]string{}
	for _, p := range params {
		if p.Type != "" {
			h[p.Name] = p.Type
		}
	}
	var lit func(e ast.Expression) string
	lit = func(e ast.Expression) string {
		switch n := e.(type) {
		case *ast.Identifier:
			return h[n.Name]
		case *ast.CallExpression:
			switch n.Callee {
			case "len", "int", "ord", "floor", "ceil", "round", "random_int":
				return "int"
			case "float", "sqrt", "pow", "random":
				return "float"
			}
		case *ast.InfixExpression:
			l, r := lit(n.Left), lit(n.Right)
			switch n.Operator {
			case "<", "<=", ">", ">=", "==", "!=", "&&", "||":
				return "bool"
			}
			if (l == "int" || l == "float") && (r == "int" || r == "float") {
				if l == "float" || r == "float" {
					return "float"
				}
				return "int"
			}
		case *ast.IndexExpression:
			if t := lit(n.Left); strings.HasPrefix(t, "array[") {
				return strings.TrimSuffix(strings.TrimPrefix(t, "array["), "]")
			}
		case *ast.IntegerLiteral:
			return "int"
		case *ast.FloatLiteral:
			return "float"
		case *ast.BooleanLiteral:
			return "bool"
		case *ast.PrefixExpression:
			if n.Operator == "-" {
				return lit(n.Right)
			}
		case *ast.ArrayLiteral:
			if len(n.Elements) > 0 {
				if t := lit(n.Elements[0]); t == "int" || t == "float" || t == "bool" {
					return "array[" + t + "]"
				}
			}
			return "array"
		}
		return ""
	}
	set := func(name, t string) {
		if t == "" {
			return
		}
		if old, ok := h[name]; !ok || old == "array" && strings.HasPrefix(t, "array[") {
			h[name] = t
		}
	}
	var walk func([]ast.Statement)
	walk = func(list []ast.Statement) {
		for _, s := range list {
			switch n := s.(type) {
			case *ast.VariableDeclaration:
				if n.Type != "" {
					set(n.Name, n.Type)
				} else {
					set(n.Name, lit(n.Value))
				}
			case *ast.AssignStatement:
				if c, ok := n.Value.(*ast.CallExpression); ok && c.Callee == "push" && len(c.Arguments) == 2 {
					if t := lit(c.Arguments[1]); t == "int" || t == "float" || t == "bool" {
						set(n.Name, "array["+t+"]")
					}
				}
			case *ast.IfStatement:
				walk(n.Consequence.Statements)
				if n.Alternative != nil {
					walk(n.Alternative.Statements)
				}
			case *ast.WhileStatement:
				walk(n.Body.Statements)
			case *ast.ForStatement:
				walk(n.Body.Statements)
			case *ast.TryStatement:
				walk(n.Body.Statements)
				walk(n.Handler.Statements)
			case *ast.SwitchStatement:
				for _, cs := range n.Cases {
					walk(cs.Body.Statements)
				}
			}
		}
	}
	walk(body)
	return h
}

func hintType(t string) int {
	switch t {
	case "int":
		return nInt
	case "float":
		return nFloat
	case "bool":
		return nBool
	case "array[int]":
		return nArr + nInt
	case "array[float]":
		return nArr + nFloat
	case "array[bool]":
		return nArr + nBool
	case "array":
		return nArr + nInt // élément inconnu : entier supposé (vérifié)
	}
	return nNone
}

func (nl *nloop) fail(why string) {
	if nl.ok {
		nl.ok, nl.why = false, why
	}
}

func (nl *nloop) emit(format string, args ...any) {
	nl.lines = append(nl.lines, strings.Repeat("\t", nl.ind)+fmt.Sprintf(format, args...))
}

func (nl *nloop) tmp(t int, val string) string {
	nl.g.tmp++
	name := fmt.Sprintf("zn%d", nl.g.tmp)
	nl.emit("%s %s = %s;", nCType[t], name, val)
	return name
}

// pureLookup : comme lookup, sans créer de capture (une variable d'une
// fonction englobante n'est pas prise en charge).
func (g *cdyn) pureLookup(name string) *cvar {
	for k := len(g.scopes) - 1; k >= 0; k-- {
		if v, ok := g.scopes[k][name]; ok {
			if v.fn == nil || v.fn == g.fn {
				return v
			}
			return nil
		}
	}
	return nil
}

// resolve : variable de la boucle (locale native ou extérieure chargée).
func (nl *nloop) resolve(name string, wantArr bool) *nvar {
	for k := len(nl.scopes) - 1; k >= 0; k-- {
		if v, ok := nl.scopes[k][name]; ok {
			if (v.t >= nArr) != wantArr {
				nl.fail("usage mixte de " + name)
				return nil
			}
			return v
		}
	}
	if v, ok := nl.outer[name]; ok {
		if (v.t >= nArr) != wantArr {
			nl.fail("usage mixte de " + name)
			return nil
		}
		return v
	}
	cv := nl.g.pureLookup(name)
	if cv == nil || cv.boxed {
		nl.fail("variable non locale : " + name)
		return nil
	}
	hint := nl.g.fn.hints[name]
	t := hintType(hint)
	var sdecl *ast.StructDeclaration
	if inner, ok := strings.CutPrefix(hint, "array["); ok && t == nNone {
		if d, ok := nl.g.structs[strings.TrimSuffix(inner, "]")]; ok && len(d.Fields) > 0 {
			t, sdecl = nArr+nStruct, d
		}
	}
	if wantArr && t == nNone {
		t = nArr + nInt
	}
	if t == nNone || (t >= nArr) != wantArr || (!wantArr && cv.ref) {
		nl.fail("type inconnu : " + name)
		return nil
	}
	nl.g.tmp++
	v := &nvar{t: t, outer: true, access: cv.access, ref: cv.ref, sdecl: sdecl, used: map[int]int{}}
	if t >= nArr {
		v.c = fmt.Sprintf("za%d", nl.g.tmp)
		v.vname = fmt.Sprintf("zv%d", nl.g.tmp)
	} else {
		v.c = fmt.Sprintf("zn%d", nl.g.tmp)
	}
	nl.outer[name] = v
	nl.order = append(nl.order, name)
	return v
}

func (nl *nloop) line(n int) string { return fmt.Sprintf("zline = %d;", n) }

// expr : code natif de e (les calculs intermédiaires sont émis avant, dans
// l'ordre du code générique) ; renvoie l'expression C et son type.
func (nl *nloop) expr(e ast.Expression) (string, int) {
	if !nl.ok {
		return "0", nNone
	}
	switch n := e.(type) {
	case *ast.IntegerLiteral:
		return fmt.Sprintf("INT64_C(%d)", n.Value), nInt
	case *ast.FloatLiteral:
		return cFloat(n.Value), nFloat
	case *ast.BooleanLiteral:
		if n.Value {
			return "1", nBool
		}
		return "0", nBool
	case *ast.Identifier:
		v := nl.resolve(n.Name, false)
		if v == nil {
			return "0", nNone
		}
		if v.t == nStruct {
			nl.fail("struct entière")
			return "0", nNone
		}
		return v.c, v.t
	case *ast.FieldAccess:
		return nl.field(n)
	case *ast.IndexExpression:
		nl.emit("%s", nl.line(n.Line))
		id, ok := n.Left.(*ast.Identifier)
		if !ok {
			nl.fail("indexation complexe")
			return "0", nNone
		}
		a := nl.resolve(id.Name, true)
		if a == nil {
			return "0", nNone
		}
		i, it := nl.expr(n.Index)
		if it != nInt {
			nl.fail("indice non entier")
			return "0", nNone
		}
		el := a.t - nArr
		switch el {
		case nStruct:
			nl.fail("struct entière")
			return "0", nNone
		case nInt:
			return nl.tmp(nInt, fmt.Sprintf("zn_at(%s, %s)->u.i", a.c, i)), nInt
		case nFloat:
			return nl.tmp(nFloat, fmt.Sprintf("zn_at(%s, %s)->u.f", a.c, i)), nFloat
		default:
			return nl.tmp(nBool, fmt.Sprintf("zn_at(%s, %s)->u.i != 0", a.c, i)), nBool
		}
	case *ast.CallExpression:
		if n.Callee != "len" || len(n.Arguments) != 1 || nl.g.pureLookup("len") != nil {
			nl.fail("appel " + n.Callee)
			return "0", nNone
		}
		nl.emit("%s", nl.line(n.Line))
		id, ok := n.Arguments[0].(*ast.Identifier)
		if !ok {
			nl.fail("len complexe")
			return "0", nNone
		}
		a := nl.resolve(id.Name, true)
		if a == nil {
			return "0", nNone
		}
		return nl.tmp(nInt, a.c+"->len"), nInt
	case *ast.PrefixExpression:
		r, rt := nl.expr(n.Right)
		switch {
		case n.Operator == "-" && rt == nInt:
			return nl.tmp(nInt, "(int64_t)(0 - (uint64_t)"+r+")"), nInt
		case n.Operator == "-" && rt == nFloat:
			return nl.tmp(nFloat, "-"+r), nFloat
		case n.Operator == "!" && rt == nBool:
			return nl.tmp(nBool, "!"+r), nBool
		}
		nl.fail("préfixe")
		return "0", nNone
	case *ast.InfixExpression:
		if n.Operator == "&&" || n.Operator == "||" {
			l, lt := nl.expr(n.Left)
			if lt != nBool {
				nl.fail("&& non booléen")
				return "0", nNone
			}
			res := nl.tmp(nBool, l)
			if n.Operator == "&&" {
				nl.emit("if (%s) {", res)
			} else {
				nl.emit("if (!%s) {", res)
			}
			nl.ind++
			r, rt := nl.expr(n.Right)
			if rt != nBool {
				nl.fail("&& non booléen")
			}
			nl.emit("%s = %s;", res, r)
			nl.ind--
			nl.emit("}")
			return res, nBool
		}
		l, lt := nl.expr(n.Left)
		r, rt := nl.expr(n.Right)
		return nl.infix(n.Operator, l, lt, r, rt)
	}
	nl.fail(fmt.Sprintf("expression %T", e))
	return "0", nNone
}

// field : t[i].f (t tableau de structs) ou p.f (p variable de boucle) pour
// un champ annoté int, float ou bool ; la précondition vérifie ce champ sur
// tous les éléments du tableau.
func (nl *nloop) field(n *ast.FieldAccess) (string, int) {
	var arr *nvar
	var obj string
	switch t := n.Target.(type) {
	case *ast.IndexExpression:
		nl.emit("%s", nl.line(t.Line))
		id, ok := t.Left.(*ast.Identifier)
		if !ok {
			nl.fail("indexation complexe")
			return "0", nNone
		}
		arr = nl.resolve(id.Name, true)
		if arr == nil {
			return "0", nNone
		}
		i, it := nl.expr(t.Index)
		if it != nInt || arr.t != nArr+nStruct {
			nl.fail("champ d'un non-struct")
			return "0", nNone
		}
		obj = fmt.Sprintf("((ZStruct *)zn_at(%s, %s)->u.p)", arr.c, i)
	case *ast.Identifier:
		v := nl.resolve(t.Name, false)
		if v == nil || v.t != nStruct || v.src == nil {
			nl.fail("champ d'un non-struct")
			return "0", nNone
		}
		arr = v.src
		obj = fmt.Sprintf("((ZStruct *)%s.u.p)", v.c)
	default:
		nl.fail("champ complexe")
		return "0", nNone
	}
	j := -1
	for k, f := range arr.sdecl.Fields {
		if f == n.Field {
			j = k
		}
	}
	if j < 0 || j >= 64 || j >= len(arr.sdecl.FieldTypes) {
		nl.fail("champ inconnu")
		return "0", nNone
	}
	ft := hintType(arr.sdecl.FieldTypes[j])
	if ft != nInt && ft != nFloat && ft != nBool {
		nl.fail("champ non numérique")
		return "0", nNone
	}
	arr.used[j] = ft
	switch ft {
	case nFloat:
		return nl.tmp(nFloat, fmt.Sprintf("%s->vals[%d].u.f", obj, j)), nFloat
	case nBool:
		return nl.tmp(nBool, fmt.Sprintf("%s->vals[%d].u.i != 0", obj, j)), nBool
	}
	return nl.tmp(nInt, fmt.Sprintf("%s->vals[%d].u.i", obj, j)), nInt
}

// infix : mêmes règles que zinfix (int op int, sinon flottants).
func (nl *nloop) infix(op, l string, lt int, r string, rt int) (string, int) {
	cmp := map[string]bool{"<": true, "<=": true, ">": true, ">=": true, "==": true, "!=": true}
	if lt == nInt && rt == nInt {
		switch op {
		case "+", "-", "*":
			return nl.tmp(nInt, fmt.Sprintf("(int64_t)((uint64_t)%s %s (uint64_t)%s)", l, op, r)), nInt
		case "/":
			return nl.tmp(nInt, fmt.Sprintf("zn_div(%s, %s)", l, r)), nInt
		case "%":
			return nl.tmp(nInt, fmt.Sprintf("zn_mod(%s, %s)", l, r)), nInt
		}
		if cmp[op] {
			return nl.tmp(nBool, fmt.Sprintf("%s %s %s", l, op, r)), nBool
		}
	}
	if (lt == nInt || lt == nFloat) && (rt == nInt || rt == nFloat) {
		if lt == nInt {
			l = "(double)" + l
		}
		if rt == nInt {
			r = "(double)" + r
		}
		switch op {
		case "+", "-", "*":
			return nl.tmp(nFloat, fmt.Sprintf("%s %s %s", l, op, r)), nFloat
		case "/":
			return nl.tmp(nFloat, fmt.Sprintf("zn_fdiv(%s, %s)", l, r)), nFloat
		}
		if cmp[op] {
			return nl.tmp(nBool, fmt.Sprintf("%s %s %s", l, op, r)), nBool
		}
	}
	nl.fail("opérateur " + op)
	return "0", nNone
}

func (nl *nloop) push() { nl.scopes = append(nl.scopes, map[string]*nvar{}) }
func (nl *nloop) pop()  { nl.scopes = nl.scopes[:len(nl.scopes)-1] }

func (nl *nloop) declare(name string, t int, val string) {
	nl.g.tmp++
	c := fmt.Sprintf("zl%d", nl.g.tmp)
	nl.emit("%s %s = %s;", nCType[t], c, val)
	nl.scopes[len(nl.scopes)-1][name] = &nvar{t: t, c: c}
}

func (nl *nloop) block(list []ast.Statement) {
	nl.push()
	for _, s := range list {
		nl.stmt(s)
	}
	nl.pop()
}

func (nl *nloop) stmt(s ast.Statement) {
	if !nl.ok {
		return
	}
	switch n := s.(type) {
	case *ast.VariableDeclaration:
		if nl.g.fn.captured[n.Name] {
			nl.fail("variable capturée")
			return
		}
		nl.emit("%s", nl.line(n.Line))
		v, t := nl.expr(n.Value)
		if t == nNone || t >= nArr {
			nl.fail("déclaration non numérique")
			return
		}
		nl.declare(n.Name, t, v)
	case *ast.AssignStatement:
		nl.emit("%s", nl.line(n.Line))
		if c, ok := n.Value.(*ast.CallExpression); ok && c.Callee == "push" && len(c.Arguments) == 2 {
			nl.push1(n, c)
			return
		}
		v, t := nl.expr(n.Value)
		x := nl.resolve(n.Name, false)
		if x == nil || t != x.t {
			nl.fail("affectation de type différent : " + n.Name)
			return
		}
		x.assigned = true
		nl.emit("%s = %s;", x.c, v)
	case *ast.IndexAssignStatement:
		nl.emit("%s", nl.line(n.Line))
		id, ok := n.Target.(*ast.Identifier)
		if !ok {
			nl.fail("cible complexe")
			return
		}
		a := nl.resolve(id.Name, true)
		if a == nil {
			return
		}
		i, it := nl.expr(n.Index)
		v, vt := nl.expr(n.Value)
		if it != nInt || vt != a.t-nArr {
			nl.fail("élément de type différent")
			return
		}
		nl.emit("zr_setindex(%s, zr_int(%s), %s(%s));", a.vname, i, nBox[vt], v)
	case *ast.IfStatement:
		c, ct := nl.expr(n.Condition)
		if ct != nBool {
			nl.fail("condition non booléenne")
			return
		}
		nl.emit("if (%s) {", c)
		nl.ind++
		nl.block(n.Consequence.Statements)
		nl.ind--
		if n.Alternative != nil {
			nl.emit("} else {")
			nl.ind++
			nl.block(n.Alternative.Statements)
			nl.ind--
		}
		nl.emit("}")
	case *ast.WhileStatement:
		nl.emit("%s", nl.line(n.Line))
		nl.emit("for (;;) {")
		nl.ind++
		c, ct := nl.expr(n.Condition)
		if ct != nBool {
			nl.fail("condition non booléenne")
			return
		}
		nl.emit("if (!%s) break;", c)
		nl.block(n.Body.Statements)
		nl.ind--
		nl.emit("}")
	case *ast.ForStatement:
		nl.forStmt(n)
	case *ast.BreakStatement:
		nl.emit("break;")
	case *ast.ContinueStatement:
		nl.emit("continue;")
	default:
		nl.fail(fmt.Sprintf("instruction %T", s))
	}
}

// t = push(t, x) : ajout par le runtime (en place si t est seul
// propriétaire). La variable est réécrite aussitôt : si une erreur survient
// ensuite, le code de nettoyage libère la bonne valeur.
func (nl *nloop) push1(n *ast.AssignStatement, c *ast.CallExpression) {
	id, ok := c.Arguments[0].(*ast.Identifier)
	if !ok || id.Name != n.Name || nl.g.pureLookup("push") != nil {
		nl.fail("push")
		return
	}
	nl.emit("%s", nl.line(c.Line))
	a := nl.resolve(n.Name, true)
	if a == nil {
		return
	}
	if !a.outer || a.ref {
		nl.fail("push sur un emprunt")
		return
	}
	v, vt := nl.expr(c.Arguments[1])
	if vt != a.t-nArr {
		nl.fail("push de type différent")
		return
	}
	nl.emit("%s = zarr_append(%s, %s(%s));", a.access, a.access, nBox[vt], v)
	nl.emit("%s = %s; %s = ZA(%s);", a.vname, a.access, a.c, a.vname)
}

// for v in range(a[, b]) ou for v in t (t tableau natif).
func (nl *nloop) forStmt(n *ast.ForStatement) {
	if nl.g.fn.captured[n.Var] {
		nl.fail("variable capturée")
		return
	}
	nl.emit("%s", nl.line(n.Line))
	nl.g.tmp++
	k := fmt.Sprintf("zk%d", nl.g.tmp)
	if c, ok := n.Iterable.(*ast.CallExpression); ok && c.Callee == "range" && nl.g.pureLookup("range") == nil &&
		(len(c.Arguments) == 1 || len(c.Arguments) == 2) {
		nl.emit("%s", nl.line(c.Line))
		from, to := "INT64_C(0)", ""
		a, at := nl.expr(c.Arguments[0])
		to = a
		if len(c.Arguments) == 2 {
			b, bt := nl.expr(c.Arguments[1])
			if bt != nInt {
				nl.fail("range non entier")
			}
			from, to = a, b
		}
		if at != nInt {
			nl.fail("range non entier")
			return
		}
		end := nl.tmp(nInt, to)
		nl.emit("for (int64_t %s = %s; %s < %s; %s++) {", k, from, k, end, k)
		nl.ind++
		nl.push()
		nl.declare(n.Var, nInt, k)
	} else if id, ok := n.Iterable.(*ast.Identifier); ok {
		a := nl.resolve(id.Name, true)
		if a == nil {
			return
		}
		// comme le code générique : longueur et éléments fixés au départ
		end := nl.tmp(nInt, a.c+"->len")
		items := "zit" + k[2:]
		nl.emit("V *%s = %s->items;", items, a.c)
		nl.emit("for (int64_t %s = 0; %s < %s; %s++) {", k, k, end, k)
		nl.ind++
		nl.push()
		el := a.t - nArr
		val := fmt.Sprintf("%s[%s].u.i", items, k)
		switch el {
		case nFloat:
			val = fmt.Sprintf("%s[%s].u.f", items, k)
		case nBool:
			val = fmt.Sprintf("%s[%s].u.i != 0", items, k)
		case nStruct:
			val = fmt.Sprintf("%s[%s]", items, k)
		}
		nl.declare(n.Var, el, val)
		if el == nStruct {
			nl.scopes[len(nl.scopes)-1][n.Var].src = a
		}
	} else {
		nl.fail("itérable")
		return
	}
	for _, st := range n.Body.Statements {
		nl.stmt(st)
	}
	nl.pop()
	nl.ind--
	nl.emit("}")
}

// nativeLoop tente la version native d'une boucle ; renvoie false (rien
// d'émis) si elle sort du sous-ensemble pris en charge. Sinon il émet le
// début (préconditions, version native, « else { ») : l'appelant génère la
// version générique puis ferme avec nativeLoopEnd.
func (g *cdyn) nativeLoop(s ast.Statement) bool {
	if !g.nogc || g.fn == nil || g.fn.volatile || g.fn.hints == nil || g.inNative {
		return false
	}
	nl := &nloop{g: g, outer: map[string]*nvar{}, ok: true, ind: 1}
	savedTmp := g.tmp
	nl.push()
	nl.stmt(s)
	nl.pop()
	if !nl.ok || len(nl.order) == 0 {
		g.tmp = savedTmp
		return false
	}
	g.line("{ /* boucle native : préconditions vérifiées, sinon version générique */")
	g.indent++
	var conds []string
	for _, name := range nl.order {
		v := nl.outer[name]
		if v.t >= nArr {
			src := v.access
			if v.ref {
				src = "zr_deref(" + v.access + ")"
			}
			g.line("V %s = %s;", v.vname, src)
			if v.t == nArr+nStruct {
				c := fmt.Sprintf("%s.t == ZARR", v.vname)
				for j := 0; j < len(v.sdecl.Fields); j++ {
					if ft, ok := v.used[j]; ok {
						c += fmt.Sprintf(" && zarr_field_ok(ZA(%s), zsf_%s, %d, %s)", v.vname, v.sdecl.Name, j, nTag[ft])
					}
				}
				conds = append(conds, c)
			} else {
				conds = append(conds, fmt.Sprintf("%s.t == ZARR && zarr_hom(ZA(%s), %s)", v.vname, v.vname, nTag[v.t-nArr]))
			}
		} else {
			conds = append(conds, fmt.Sprintf("%s.t == %s", v.access, nTag[v.t]))
		}
	}
	g.line("if (%s) {", strings.Join(conds, " && "))
	g.indent++
	for _, name := range nl.order {
		v := nl.outer[name]
		if v.t >= nArr {
			g.line("ZArr *%s = ZA(%s);", v.c, v.vname)
		} else if v.t == nBool {
			g.line("int %s = %s.u.i != 0;", v.c, v.access)
		} else if v.t == nFloat {
			g.line("double %s = %s.u.f;", v.c, v.access)
		} else {
			g.line("int64_t %s = %s.u.i;", v.c, v.access)
		}
	}
	for _, l := range nl.lines {
		g.line("%s", l)
	}
	for _, name := range nl.order { // réécriture (l'ancienne valeur est un scalaire)
		if v := nl.outer[name]; v.assigned {
			g.line("%s = %s(%s);", v.access, nBox[v.t], v.c)
		}
	}
	g.indent--
	g.line("} else {")
	g.indent++
	g.inNative = true // la version générique ne se versionne pas à nouveau
	return true
}

func (g *cdyn) nativeLoopEnd() {
	g.inNative = false
	g.indent--
	g.line("}")
	g.indent--
	g.line("}")
}

var _ = strconv.Itoa
