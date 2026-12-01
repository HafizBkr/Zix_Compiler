package transpile

// Choix du mode TYPÉ : il produit du Go natif (int64, string, bool), donc la
// vitesse de Go, mais il ne connaît qu'une partie du langage et traduit les
// valeurs Zix en types Go statiques. Ce fichier décide, de façon prudente,
// qu'un programme peut l'utiliser : seulement si l'on peut garantir que le Go
// typé compile et se comporte exactement comme l'interpréteur. Sinon, le mode
// dynamique (qui couvre tout) est utilisé.

import "hafizbkrcompiler/ast"

func init() {
	typedSafe = func(prog *ast.Program) (bool, bool) {
		c := checkTyped(prog, true)
		return c.ok, c.usesDiv
	}
}

// TypedSafe : le programme n'utilise que des scalaires de types connus (int,
// bool, string) et des constructions que les modes typés (Go, C) traduisent
// à l'identique. Partagé avec le transpileur C.
func TypedSafe(prog *ast.Program) bool { return checkTyped(prog, false).ok }

// Noms interdits dans le Go généré : mots-clés et identifiants prédéclarés.
var goReserved = map[string]bool{
	"break": true, "case": true, "chan": true, "const": true, "continue": true,
	"default": true, "defer": true, "else": true, "fallthrough": true, "for": true,
	"func": true, "go": true, "goto": true, "if": true, "import": true,
	"interface": true, "map": true, "package": true, "range": true, "return": true,
	"select": true, "struct": true, "switch": true, "type": true, "var": true,
	"append": true, "bool": true, "byte": true, "cap": true, "close": true,
	"complex": true, "copy": true, "delete": true, "error": true, "false": true,
	"float32": true, "float64": true, "imag": true, "int": true, "int8": true,
	"int16": true, "int32": true, "int64": true, "iota": true, "len": true,
	"make": true, "new": true, "nil": true, "panic": true, "print": true,
	"println": true, "real": true, "recover": true, "rune": true, "string": true,
	"true": true, "uint": true, "uint8": true, "uint16": true, "uint32": true,
	"uint64": true, "uintptr": true, "any": true, "min": true, "max": true,
	"clear": true, "main": true, "fmt": true, "init": true,
}

type typedCheck struct {
	ok     bool
	funcs  map[string]*ast.FunctionDeclaration
	scopes []map[string]string // nom -> "int" | "string" | "bool"
	inFunc *ast.FunctionDeclaration
	// allowDiv : / et % entiers acceptés (Go : division par zéro vérifiée
	// avec la ligne de l'interpréteur) ; usesDiv : le programme en contient.
	allowDiv, usesDiv bool
}

func checkTyped(prog *ast.Program, allowDiv bool) *typedCheck {
	c := &typedCheck{ok: true, funcs: map[string]*ast.FunctionDeclaration{}, allowDiv: allowDiv}
	no := &typedCheck{}
	for _, s := range prog.Statements {
		if fn, ok := s.(*ast.FunctionDeclaration); ok {
			if !c.validSignature(fn) {
				return no
			}
			c.funcs[fn.Name] = fn
		}
	}
	// Corps des fonctions : seuls leurs paramètres et locales sont visibles.
	for _, fn := range c.funcs {
		c.scopes = []map[string]string{{}}
		for _, p := range fn.Parameters {
			c.scopes[0][p.Name] = p.Type
		}
		c.inFunc = fn
		c.stmts(fn.Body.Statements)
		if fn.ReturnType != "" && !endsWithReturn(fn.Body) {
			return no // Go exige une instruction terminale
		}
	}
	// Programme principal.
	c.scopes = []map[string]string{{}}
	c.inFunc = nil
	for _, s := range prog.Statements {
		if _, ok := s.(*ast.FunctionDeclaration); !ok {
			c.stmt(s)
		}
	}
	if goReserved["zl"] || c.funcs["zl"] != nil || c.funcs["zdiv"] != nil || c.funcs["zmod"] != nil || c.funcs["zfail"] != nil {
		return no
	}
	return c
}

func endsWithReturn(b *ast.BlockStatement) bool {
	if len(b.Statements) == 0 {
		return false
	}
	_, ok := b.Statements[len(b.Statements)-1].(*ast.ReturnStatement)
	return ok
}

func scalar(t string) bool { return t == "int" || t == "string" || t == "bool" }

func (c *typedCheck) validSignature(fn *ast.FunctionDeclaration) bool {
	if goReserved[fn.Name] || (fn.ReturnType != "" && !scalar(fn.ReturnType)) {
		return false
	}
	for _, p := range fn.Parameters {
		if p.Ref || !scalar(p.Type) || goReserved[p.Name] {
			return false
		}
	}
	return true
}

func (c *typedCheck) lookup(name string) string {
	for k := len(c.scopes) - 1; k >= 0; k-- {
		if t, ok := c.scopes[k][name]; ok {
			return t
		}
	}
	return ""
}

func (c *typedCheck) stmts(list []ast.Statement) {
	c.scopes = append(c.scopes, map[string]string{})
	for _, s := range list {
		c.stmt(s)
	}
	c.scopes = c.scopes[:len(c.scopes)-1]
}

func (c *typedCheck) stmt(s ast.Statement) {
	if !c.ok {
		return
	}
	switch n := s.(type) {
	case *ast.VariableDeclaration:
		t := c.expr(n.Value)
		scope := c.scopes[len(c.scopes)-1]
		if !scalar(t) || goReserved[n.Name] || scope[n.Name] != "" {
			c.ok = false // type inconnu, nom réservé ou redéclaration (Go l'interdit)
			return
		}
		scope[n.Name] = t
	case *ast.AssignStatement:
		if t := c.lookup(n.Name); t == "" || c.expr(n.Value) != t {
			c.ok = false // variable inconnue ou changement de type
		}
	case *ast.ExpressionStatement:
		call, ok := n.Expression.(*ast.CallExpression)
		if !ok {
			c.ok = false
			return
		}
		c.call(call, true)
	case *ast.ReturnStatement:
		if c.inFunc == nil {
			c.ok = false
			return
		}
		if n.Value == nil {
			c.ok = c.ok && c.inFunc.ReturnType == ""
			return
		}
		c.ok = c.ok && c.expr(n.Value) == c.inFunc.ReturnType
	case *ast.IfStatement:
		if c.expr(n.Condition) != "bool" {
			c.ok = false
			return
		}
		c.stmts(n.Consequence.Statements)
		if n.Alternative != nil {
			c.stmts(n.Alternative.Statements)
		}
	case *ast.WhileStatement:
		if c.expr(n.Condition) != "bool" {
			c.ok = false
			return
		}
		c.stmts(n.Body.Statements)
	case *ast.ForStatement: // for i in range(…) : boucle compteur, sans tableau
		call, ok := n.Iterable.(*ast.CallExpression)
		if !ok || call.Callee != "range" || c.funcs["range"] != nil || c.lookup("range") != "" ||
			len(call.Arguments) < 1 || len(call.Arguments) > 2 || goReserved[n.Var] {
			c.ok = false
			return
		}
		for _, a := range call.Arguments {
			if c.expr(a) != "int" {
				c.ok = false
				return
			}
		}
		c.scopes = append(c.scopes, map[string]string{n.Var: "int"})
		c.stmts(n.Body.Statements)
		c.scopes = c.scopes[:len(c.scopes)-1]
	case *ast.BreakStatement, *ast.ContinueStatement:
	default:
		c.ok = false
	}
}

// expr renvoie le type Go (scalaire) de l'expression, ou "" si elle sort du
// sous-ensemble sûr.
func (c *typedCheck) expr(e ast.Expression) string {
	if !c.ok {
		return ""
	}
	switch n := e.(type) {
	case *ast.IntegerLiteral:
		return "int"
	case *ast.StringLiteral:
		return "string"
	case *ast.BooleanLiteral:
		return "bool"
	case *ast.Identifier:
		if t := c.lookup(n.Name); t != "" {
			return t
		}
	case *ast.PrefixExpression:
		t := c.expr(n.Right)
		if (n.Operator == "-" && t == "int") || (n.Operator == "!" && t == "bool") {
			return t
		}
	case *ast.InfixExpression:
		l, r := c.expr(n.Left), c.expr(n.Right)
		if l == "" || l != r {
			break
		}
		switch n.Operator {
		case "+":
			if l == "int" || l == "string" {
				return l
			}
		case "-", "*":
			if l == "int" {
				return "int"
			}
		case "/", "%": // Go seulement : zdiv / zmod vérifient la division par zéro
			if l == "int" && c.allowDiv {
				c.usesDiv = true
				return "int"
			}
		case "==", "!=":
			return "bool"
		case "<", "<=", ">", ">=":
			if l != "bool" {
				return "bool"
			}
		case "&&", "||":
			if l == "bool" {
				return "bool"
			}
		}
	case *ast.CallExpression:
		return c.call(n, false)
	}
	c.ok = false
	return ""
}

func (c *typedCheck) call(n *ast.CallExpression, statement bool) string {
	if n.Callee == "print" && statement {
		for _, a := range n.Arguments {
			if !scalar(c.expr(a)) {
				c.ok = false
			}
		}
		return ""
	}
	fn, ok := c.funcs[n.Callee]
	if !ok || c.lookup(n.Callee) != "" || len(n.Arguments) != len(fn.Parameters) {
		c.ok = false
		return ""
	}
	for k, a := range n.Arguments {
		if c.expr(a) != fn.Parameters[k].Type {
			c.ok = false
		}
	}
	if fn.ReturnType == "" && !statement {
		c.ok = false
	}
	return fn.ReturnType
}
