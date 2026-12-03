// Package lsp implémente un serveur de langage minimal pour Zix (JSON-RPC 2.0
// sur stdio). Ce fichier contient l'analyse pure (diagnostics, complétion),
// testable sans la boucle d'entrée/sortie.
package lsp

import (
	"regexp"
	"sort"
	"strconv"
	"strings"

	"hafizbkrcompiler/ast"
	"hafizbkrcompiler/checker"
	"hafizbkrcompiler/lexer"
	"hafizbkrcompiler/ownership"
	"hafizbkrcompiler/parser"
)

// Diagnostic est un diagnostic LSP (positions à base 0).
type Diagnostic struct {
	Range    Range  `json:"range"`
	Severity int    `json:"severity"`
	Source   string `json:"source"`
	Message  string `json:"message"`
}

// Range suit la spécification LSP.
type Range struct {
	Start Position `json:"start"`
	End   Position `json:"end"`
}

// Position suit la spécification LSP.
type Position struct {
	Line      int `json:"line"`
	Character int `json:"character"`
}

var linePrefix = regexp.MustCompile(`^line (\d+):\s*(.*)$`)

// Keywords sont les mots-clés de Zix proposés en complétion.
var Keywords = []string{
	"var", "func", "return", "if", "else", "while", "for", "in", "struct",
	"enum", "import", "break", "continue", "try", "catch", "switch", "case",
	"default", "true", "false", "ref", "mut",
}

// Builtins liste les fonctions natives (table `builtins` de interp/interp.go).
var Builtins = []string{
	"print", "len", "push", "slice", "map", "put", "get", "has", "keys",
	"read_file", "str", "int", "float", "upper", "lower", "trim", "split",
	"join", "contains", "replace", "write_file", "read_lines", "input",
	"cli_args", "abs", "min", "max", "range", "reverse", "sort", "repeat",
	"ord", "chr", "sqrt", "floor", "ceil", "round", "pow", "random",
	"random_int", "now", "getenv", "exit", "format", "json_parse", "json_str",
	"exists", "list_dir", "match", "find_all", "http_get", "type_of", "type_name", "spawn", "select", "parallel_map", "clone", "try_int", "try_float", "channel", "send", "recv", "close", "yield", "starts_with", "ends_with", "is_dir", "matches", "json_pretty", "equal", "exec",
	"date", "sleep", "raise", "path_join", "path_base", "path_dir", "path_ext",
	"mkdir", "remove", "date_format", "parse_flags",
}

// splitLine extrait « line N: msg » ; sans préfixe, renvoie la ligne 1.
func splitLine(s string) (line int, msg string) {
	m := linePrefix.FindStringSubmatch(s)
	if m == nil {
		return 1, s
	}
	n, _ := strconv.Atoi(m[1])
	if n < 1 {
		n = 1
	}
	return n, m[2]
}

func lineRange(src string, line int) Range {
	lines := strings.Split(src, "\n")
	idx := line - 1
	if idx >= len(lines) {
		idx = len(lines) - 1
	}
	if idx < 0 {
		idx = 0
	}
	end := len(strings.TrimRight(lines[idx], "\r"))
	return Range{Start: Position{idx, 0}, End: Position{idx, end}}
}

func mkDiag(src string, raw string) Diagnostic {
	line, msg := splitLine(raw)
	return Diagnostic{Range: lineRange(src, line), Severity: 1, Source: "zix", Message: msg}
}

func hasImport(prog *ast.Program) bool {
	for _, s := range prog.Statements {
		if _, ok := s.(*ast.ImportStatement); ok {
			return true
		}
	}
	return false
}

func isUndefined(msg string) bool {
	return strings.Contains(msg, "undefined identifier") || strings.Contains(msg, "undefined function")
}

// Diagnostics analyse un fichier source unique.
func Diagnostics(src string) []Diagnostic {
	out := []Diagnostic{}
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		return append(out, mkDiag(src, errs[0]))
	}
	skip := hasImport(prog)
	c := checker.New()
	c.Check(prog)
	for _, e := range c.Errors() {
		if skip && isUndefined(e) {
			continue
		}
		out = append(out, mkDiag(src, e))
	}
	own := ownership.NewStrict() // mode strict par défaut, comme zix
	for _, l := range strings.Split(src, "\n") {
		if strings.HasPrefix(strings.TrimSpace(l), "// zix:shared") {
			own = ownership.New()
			break
		}
	}
	own.Check(prog)
	for _, e := range own.Errors() {
		if skip && isUndefined(e) {
			continue
		}
		out = append(out, mkDiag(src, e))
	}
	return out
}

// CompletionItem est un élément de complétion LSP.
type CompletionItem struct {
	Label  string `json:"label"`
	Kind   int    `json:"kind"`
	Detail string `json:"detail,omitempty"`
}

// Kinds LSP (CompletionItemKind).
const (
	kindFunction = 3
	kindVariable = 6
	kindEnum     = 13
	kindKeyword  = 14
	kindStruct   = 22
)

// Completions renvoie mots-clés, builtins et symboles de premier niveau du
// document (si le source ne se parse pas, ce qui a été parsé suffit).
func Completions(src string) []CompletionItem {
	var items []CompletionItem
	seen := map[string]bool{}
	add := func(label string, kind int, detail string) {
		if seen[label] {
			return
		}
		seen[label] = true
		items = append(items, CompletionItem{Label: label, Kind: kind, Detail: detail})
	}
	for _, k := range Keywords {
		add(k, kindKeyword, "keyword")
	}
	for _, b := range Builtins {
		add(b, kindFunction, "builtin")
	}
	prog := parser.New(lexer.New(src)).ParseProgram()
	var locals []CompletionItem
	for _, s := range prog.Statements {
		switch n := s.(type) {
		case *ast.FunctionDeclaration:
			locals = append(locals, CompletionItem{n.Name, kindFunction, "func"})
		case *ast.VariableDeclaration:
			locals = append(locals, CompletionItem{n.Name, kindVariable, "var"})
		case *ast.StructDeclaration:
			locals = append(locals, CompletionItem{n.Name, kindStruct, "struct"})
		case *ast.EnumDeclaration:
			locals = append(locals, CompletionItem{n.Name, kindEnum, "enum"})
		}
	}
	sort.SliceStable(locals, func(i, j int) bool { return locals[i].Label < locals[j].Label })
	for _, l := range locals {
		add(l.Label, l.Kind, l.Detail)
	}
	return items
}
