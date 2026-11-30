// Package ctranspile génère du C à partir d'un AST Zix.
//
// But : viser la vitesse de C/Rust (pas de ramasse-miettes, compilé par gcc -O2).
// Comme le backend Go, il réutilise le front-end (lexer/parser/checker/ownership)
// et émet du code source, ici du C.
//
// Première version : cœur impératif numérique (fonctions, variables, if/while,
// arithmétique, comparaisons, logique, print des int/bool/chaînes littérales).
// Pas encore : structures, tableaux, maps, énums, emprunts, concaténation de
// chaînes (erreur claire).
package ctranspile

import (
	"fmt"
	"strconv"
	"strings"

	"hafizbkrcompiler/ast"
	"hafizbkrcompiler/transpile"
)

type gen struct {
	buf    strings.Builder
	errs   []string
	scopes []map[string]string // nom -> type C (pile de portées)
}

// Generate renvoie le source C d'un programme et la liste d'erreurs.
//
// Mode TYPÉ (C natif, int64 : la vitesse de C) pour les programmes qu'il
// traduit à l'identique ; mode DYNAMIQUE (runtime zrt.c) pour tout le reste.
// Le résultat a toujours la sémantique de l'interpréteur.
func Generate(prog *ast.Program) (string, []string) {
	if transpile.TypedSafe(prog) {
		if src, errs := generateTyped(prog); len(errs) == 0 {
			return src, nil
		}
	}
	return generateDynamic(prog)
}

// GenerateDynamic force le mode dynamique (tests, comparaisons).
func GenerateDynamic(prog *ast.Program) (string, []string) { return generateDynamic(prog) }

func generateTyped(prog *ast.Program) (string, []string) {
	g := &gen{}
	g.push()

	var funcs []*ast.FunctionDeclaration
	var top []ast.Statement
	for _, s := range prog.Statements {
		if fn, ok := s.(*ast.FunctionDeclaration); ok {
			funcs = append(funcs, fn)
			g.scope()[fn.Name] = cType(fn.ReturnType) // pour inférer le type d'un appel
		} else {
			top = append(top, s)
		}
	}

	g.line(0, "#include <stdio.h>")
	g.line(0, "")
	for _, fn := range funcs { // prototypes (appels avant définition)
		g.line(0, g.signature(fn)+";")
	}
	g.line(0, "")
	for _, fn := range funcs {
		g.genFunc(fn)
		g.line(0, "")
	}
	g.line(0, "int main(void) {")
	g.push()
	for _, s := range top {
		g.genStmt(s, 1)
	}
	g.pop()
	g.line(1, "return 0;")
	g.line(0, "}")

	return g.buf.String(), g.errs
}

// --- portées (pour inférer les types) -------------------------------------

func (g *gen) push()                    { g.scopes = append(g.scopes, map[string]string{}) }
func (g *gen) pop()                     { g.scopes = g.scopes[:len(g.scopes)-1] }
func (g *gen) scope() map[string]string { return g.scopes[len(g.scopes)-1] }

func (g *gen) lookup(name string) (string, bool) {
	for i := len(g.scopes) - 1; i >= 0; i-- {
		if t, ok := g.scopes[i][name]; ok {
			return t, true
		}
	}
	return "", false
}

func (g *gen) errorf(format string, a ...any) {
	g.errs = append(g.errs, fmt.Sprintf(format, a...))
}

func (g *gen) line(depth int, s string) {
	g.buf.WriteString(strings.Repeat("    ", depth))
	g.buf.WriteString(s)
	g.buf.WriteString("\n")
}

// cType traduit un type Zix en type C.
func cType(zix string) string {
	switch zix {
	case "int":
		return "long"
	case "bool":
		return "int"
	case "string":
		return "const char*"
	default:
		return "void"
	}
}

func (g *gen) signature(fn *ast.FunctionDeclaration) string {
	params := make([]string, len(fn.Parameters))
	for i, p := range fn.Parameters {
		if p.Ref {
			g.errorf("C transpiler: reference parameters (ref) not supported yet (%s)", fn.Name)
		}
		params[i] = cType(p.Type) + " " + p.Name
	}
	ps := strings.Join(params, ", ")
	if ps == "" {
		ps = "void"
	}
	return fmt.Sprintf("%s %s(%s)", cType(fn.ReturnType), fn.Name, ps)
}

func (g *gen) genFunc(fn *ast.FunctionDeclaration) {
	g.line(0, g.signature(fn)+" {")
	g.push()
	for _, p := range fn.Parameters {
		g.scope()[p.Name] = cType(p.Type)
	}
	for _, s := range fn.Body.Statements {
		g.genStmt(s, 1)
	}
	g.pop()
	g.line(0, "}")
}

func (g *gen) genStmt(s ast.Statement, depth int) {
	switch n := s.(type) {
	case *ast.VariableDeclaration:
		t := g.inferType(n.Value)
		g.scope()[n.Name] = t
		g.line(depth, fmt.Sprintf("%s %s = %s;", t, n.Name, g.genExpr(n.Value)))
	case *ast.AssignStatement:
		g.line(depth, fmt.Sprintf("%s = %s;", n.Name, g.genExpr(n.Value)))
	case *ast.ReturnStatement:
		if n.Value == nil {
			g.line(depth, "return;")
		} else {
			g.line(depth, "return "+g.genExpr(n.Value)+";")
		}
	case *ast.ExpressionStatement:
		if _, ok := n.Expression.(*ast.CallExpression); ok {
			g.line(depth, g.genExpr(n.Expression)+";")
		} else {
			g.line(depth, "(void)("+g.genExpr(n.Expression)+");")
		}
	case *ast.IfStatement:
		g.line(depth, "if ("+g.genExpr(n.Condition)+") {")
		g.push()
		for _, b := range n.Consequence.Statements {
			g.genStmt(b, depth+1)
		}
		g.pop()
		if n.Alternative != nil {
			g.line(depth, "} else {")
			g.push()
			for _, b := range n.Alternative.Statements {
				g.genStmt(b, depth+1)
			}
			g.pop()
		}
		g.line(depth, "}")
	case *ast.WhileStatement:
		g.line(depth, "while ("+g.genExpr(n.Condition)+") {")
		g.push()
		for _, b := range n.Body.Statements {
			g.genStmt(b, depth+1)
		}
		g.pop()
		g.line(depth, "}")
	case *ast.BreakStatement:
		g.line(depth, "break;")
	case *ast.ContinueStatement:
		g.line(depth, "continue;")
	default:
		g.errorf("C transpiler: unsupported statement: %T", s)
	}
}

func (g *gen) genExpr(e ast.Expression) string {
	switch n := e.(type) {
	case *ast.IntegerLiteral:
		return fmt.Sprintf("%dL", n.Value)
	case *ast.StringLiteral:
		return strconv.Quote(n.Value)
	case *ast.BooleanLiteral:
		if n.Value {
			return "1"
		}
		return "0"
	case *ast.Identifier:
		return n.Name
	case *ast.PrefixExpression:
		return "(" + n.Operator + g.genExpr(n.Right) + ")"
	case *ast.InfixExpression:
		if n.Operator == "+" && g.inferType(n.Left) == "const char*" {
			g.errorf("C transpiler: string concatenation not supported yet")
		}
		return "(" + g.genExpr(n.Left) + " " + n.Operator + " " + g.genExpr(n.Right) + ")"
	case *ast.CallExpression:
		if n.Callee == "print" {
			return g.genPrint(n)
		}
		args := make([]string, len(n.Arguments))
		for i, a := range n.Arguments {
			args[i] = g.genExpr(a)
		}
		return n.Callee + "(" + strings.Join(args, ", ") + ")"
	default:
		g.errorf("C transpiler: unsupported expression: %T", e)
		return "0"
	}
}

// genPrint émet un printf, en choisissant le format selon le type inféré.
func (g *gen) genPrint(call *ast.CallExpression) string {
	specs := make([]string, 0, len(call.Arguments))
	args := make([]string, 0, len(call.Arguments))
	for _, a := range call.Arguments {
		switch g.inferType(a) {
		case "const char*":
			specs = append(specs, "%s")
			args = append(args, g.genExpr(a))
		case "int": // bool
			specs = append(specs, "%s")
			args = append(args, "("+g.genExpr(a)+" ? \"true\" : \"false\")")
		default: // long
			specs = append(specs, "%ld")
			args = append(args, g.genExpr(a))
		}
	}
	format := strconv.Quote(strings.Join(specs, " ") + "\n")
	all := append([]string{format}, args...)
	return "printf(" + strings.Join(all, ", ") + ")"
}

// inferType devine le type C d'une expression (pour les déclarations et print).
func (g *gen) inferType(e ast.Expression) string {
	switch n := e.(type) {
	case *ast.IntegerLiteral:
		return "long"
	case *ast.StringLiteral:
		return "const char*"
	case *ast.BooleanLiteral:
		return "int"
	case *ast.Identifier:
		if t, ok := g.lookup(n.Name); ok {
			return t
		}
		return "long"
	case *ast.PrefixExpression:
		if n.Operator == "!" {
			return "int"
		}
		return "long"
	case *ast.InfixExpression:
		switch n.Operator {
		case "==", "!=", "<", ">", "<=", ">=", "&&", "||":
			return "int"
		default:
			return "long"
		}
	case *ast.CallExpression:
		if t, ok := g.lookup(n.Callee); ok {
			return t
		}
		return "long"
	default:
		return "long"
	}
}
