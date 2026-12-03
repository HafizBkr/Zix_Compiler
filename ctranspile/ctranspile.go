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
	// edge : génération de la copie zx_ d'une fonction (ou de main), qui
	// enregistre nom et ligne d'appel pour la pile ; voir emitDepthHelpers.
	edge bool
}

// Generate renvoie le source C d'un programme et la liste d'erreurs.
//
// Mode TYPÉ (C natif, int64 : la vitesse de C) pour les programmes qu'il
// traduit à l'identique ; mode DYNAMIQUE (runtime zrt.c) pour tout le reste.
// Le résultat a toujours la sémantique de l'interpréteur.
func Generate(prog *ast.Program) (string, []string) {
	if transpile.TypedSafe(prog) && !usesCReserved(prog.Statements) {
		if src, errs := generateTyped(prog); len(errs) == 0 {
			return src, nil
		}
	}
	return generateDynamic(prog)
}

// cReserved : noms que le C typé ne peut pas reprendre tels quels (mots-clés
// et identifiants de la bibliothèque C ou du code généré) : un programme qui
// en utilise passe en mode dynamique, où les noms sont préfixés.
var cReserved = map[string]bool{
	"auto": true, "break": true, "case": true, "char": true, "const": true, "continue": true,
	"default": true, "do": true, "double": true, "else": true, "enum": true, "extern": true,
	"float": true, "for": true, "goto": true, "if": true, "inline": true, "int": true,
	"long": true, "register": true, "restrict": true, "return": true, "short": true,
	"signed": true, "sizeof": true, "static": true, "struct": true, "switch": true,
	"typedef": true, "union": true, "unsigned": true, "void": true, "volatile": true,
	"while": true, "bool": true, "true": true, "false": true, "main": true,
	"printf": true, "fprintf": true, "puts": true, "exit": true, "abs": true, "labs": true,
	"stdout": true, "stderr": true, "NULL": true, "errno": true,
	"zd": true, "zl0": true, "zfn": true, "zcl": true, "zoverflow": true,
}

// usesCReserved : un nom déclaré (fonction, paramètre, variable, boucle)
// est réservé en C, ou commence par le préfixe zx_ des copies générées.
func usesCReserved(stmts []ast.Statement) bool {
	bad := func(name string) bool { return cReserved[name] || strings.HasPrefix(name, "zx_") }
	for _, s := range stmts {
		switch n := s.(type) {
		case *ast.FunctionDeclaration:
			if bad(n.Name) || usesCReserved(n.Body.Statements) {
				return true
			}
			for _, p := range n.Parameters {
				if bad(p.Name) {
					return true
				}
			}
		case *ast.VariableDeclaration:
			if bad(n.Name) {
				return true
			}
		case *ast.ForStatement:
			if bad(n.Var) || usesCReserved(n.Body.Statements) {
				return true
			}
		case *ast.WhileStatement:
			if usesCReserved(n.Body.Statements) {
				return true
			}
		case *ast.IfStatement:
			if usesCReserved(n.Consequence.Statements) || (n.Alternative != nil && usesCReserved(n.Alternative.Statements)) {
				return true
			}
		case *ast.BlockStatement:
			if usesCReserved(n.Statements) {
				return true
			}
		}
	}
	return false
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

	g.line(0, "/* Zix -> C (mode typé). Compiler avec -fwrapv : un entier qui déborde")
	g.line(0, " * boucle, comme dans les autres moteurs (gcc -O2 -fwrapv prog.c). */")
	g.line(0, "#include <stdio.h>")
	if len(funcs) > 0 {
		g.line(0, "#include <stdlib.h>")
		g.emitDepthHelpers()
	}
	g.line(0, "")
	for _, fn := range funcs { // prototypes (appels avant définition)
		g.line(0, g.signature(fn, "")+";")
		g.line(0, "static "+g.signature(fn, "zx_")+";")
	}
	g.line(0, "")
	for _, fn := range funcs {
		g.genFunc(fn, false)
		g.line(0, "")
		g.genFunc(fn, true)
		g.line(0, "")
	}
	g.line(0, "int main(void) {")
	if len(funcs) > 0 {
		g.line(1, "const int zd = 1;")
	}
	g.edge = true // main appelle les copies zx_ (profondeur 2 : enregistrée)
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

// signature : la profondeur d'appel zd et la ligne de l'appel zl0 précèdent
// les paramètres Zix (limite de profondeur et pile des erreurs).
func (g *gen) signature(fn *ast.FunctionDeclaration, prefix string) string {
	params := []string{"int zd", "int zl0"}
	for _, p := range fn.Parameters {
		if p.Ref {
			g.errorf("C transpiler: reference parameters (ref) not supported yet (%s)", fn.Name)
		}
		params = append(params, cType(p.Type)+" "+p.Name)
	}
	return fmt.Sprintf("%s %s%s(%s)", cType(fn.ReturnType), prefix, fn.Name, strings.Join(params, ", "))
}

// emitDepthHelpers : limite de profondeur commune aux moteurs ; au-delà, le
// message et la pile de l'interpréteur.
//
// La pile d'un dépassement compte toujours 16 384 lignes, donc est toujours
// abrégée : seuls les frames de profondeur < ZLOW et > ZHIGH sont affichés.
// Chaque fonction a deux copies : f (rapide : un seul test, de borne haute,
// sortie par appel terminal) et zx_f, qui enregistre nom et ligne d'appel
// (zfn[d] / zcl[d], profondeur d, main : 1) et vérifie la limite. zx_f est
// appelée de main, des autres zx_ aux profondeurs < ZLOW, et par f elle-même
// au-delà de ZHIGH. Écrire à chaque appel coûterait ×2,5 sur fib.
func (g *gen) emitDepthHelpers() {
	for _, l := range []string{
		"",
		"#define ZMAXD 16384 /* interp.MaxCallDepth */",
		"#define ZLOW 12 /* 10 frames externes affichés : profondeurs 2..11 */",
		"#define ZHIGH (ZMAXD - 10) /* 10 frames profonds affichés */",
		"static const char *zfn[ZMAXD + 2];",
		"static int zcl[ZMAXD + 2];",
		"",
		"/* L'appelé de profondeur zd, qui détecte le dépassement, n'est pas dans la pile. */",
		"__attribute__((noinline, cold, noreturn)) static void zoverflow(int zd, int line) {",
		"    fprintf(stderr, \"line %d: stack overflow (too much recursion)\\n\", line);",
		"    int total = zd - 1; /* frames 2..zd-1, puis main */",
		"    for (int i = 0; i < total; i++) {",
		"        if (total > 20 && i >= 10 && i < total - 10) {",
		"            if (i == 10) fprintf(stderr, \"  ... (%d more calls)\\n\", total - 20);",
		"            continue;",
		"        }",
		"        int k = zd - 1 - i; /* frame affiché ; sa ligne : l'appel qu'il a fait */",
		"        int at = k == zd - 1 ? line : zcl[k + 1];",
		"        if (k >= 2) fprintf(stderr, \"  in %s, line %d\\n\", zfn[k], at);",
		"        else fprintf(stderr, \"  in main, line %d\\n\", at);",
		"    }",
		"    exit(1);",
		"}",
	} {
		g.line(0, l)
	}
}

// genFunc écrit la copie rapide f, ou (edge) la copie zx_f qui enregistre.
func (g *gen) genFunc(fn *ast.FunctionDeclaration, edge bool) {
	g.edge = edge
	args := []string{"zd", "zl0"}
	for _, p := range fn.Parameters {
		args = append(args, p.Name)
	}
	if edge {
		g.line(0, "__attribute__((noinline, cold)) static "+g.signature(fn, "zx_")+" {")
		g.line(1, "if (zd > ZMAXD) zoverflow(zd, zl0);")
		g.line(1, fmt.Sprintf("zfn[zd] = %q; zcl[zd] = zl0;", fn.Name))
	} else {
		g.line(0, g.signature(fn, "")+" {")
		call := fmt.Sprintf("zx_%s(%s)", fn.Name, strings.Join(args, ", "))
		if cType(fn.ReturnType) == "void" {
			call = "{ " + call + "; return; }"
		} else {
			call = "return " + call + ";"
		}
		g.line(1, "if (__builtin_expect(zd > ZHIGH, 0)) "+call)
	}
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
		args := []string{"zd + 1", fmt.Sprint(n.Line)}
		for _, a := range n.Arguments {
			args = append(args, g.genExpr(a))
		}
		callee := n.Callee
		if g.edge { // copie zx_ : l'appelé enregistre aussi s'il est près d'un bord
			callee = fmt.Sprintf("(zd + 1 < ZLOW || zd + 1 > ZHIGH ? zx_%s : %s)", n.Callee, n.Callee)
		}
		return callee + "(" + strings.Join(args, ", ") + ")"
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
