package main

import (
	"testing"

	"hafizbkrcompiler/ast"
	"hafizbkrcompiler/checker"
	"hafizbkrcompiler/interp"
	"hafizbkrcompiler/object"
	"hafizbkrcompiler/ownership"
)

// runFile exécute un fichier Zix avec la pipeline complète (imports, types,
// ownership, interpréteur) et renvoie sa sortie.
func runFile(t *testing.T, path string, args ...string) string {
	t.Helper()
	names := map[string]bool{}
	collectStructNames(path, map[string]bool{}, names)
	stmts, errs := loadFile(path, map[string]bool{}, names)
	if len(errs) > 0 {
		t.Fatalf("%s: erreurs de syntaxe : %v", path, errs)
	}
	prog := &ast.Program{Statements: stmts}
	if c := checker.New(); !c.Check(prog) {
		t.Fatalf("%s: erreurs sémantiques : %v", path, c.Errors())
	}
	if o := ownership.New(); !o.Check(prog) {
		t.Fatalf("%s: erreurs d'ownership : %v", path, o.Errors())
	}
	m := interp.New()
	m.Args = args
	res := m.Run(prog)
	if e, ok := res.(*object.Error); ok {
		t.Fatalf("%s: erreur d'exécution : %s", path, e.Message)
	}
	return m.Output()
}

// TestSelfHosting : l'interpréteur Zix écrit en Zix (selfhost/zix.zix) doit
// produire EXACTEMENT la même sortie que l'interpréteur natif, sur chaque
// exemple du dépôt et sur le banc d'essai selfhost/full.zix.
func TestSelfHosting(t *testing.T) {
	programs := []string{
		"selfhost/demo.zix", "selfhost/full.zix",
		"examples/borrows.zix", "examples/demo.zix", "examples/drops.zix",
		"examples/features.zix", "examples/loops.zix", // mathlib.zix : module (importé par scripting.zix)
		"examples/mini_lexer.zix", "examples/scripting.zix", "examples/script.zix",
		"examples/selfhost_calc.zix", "examples/showcase.zix",
		"examples/structs.zix", "examples/vm.zix",
	}
	for _, prog := range programs {
		t.Run(prog, func(t *testing.T) {
			native := runFile(t, prog)
			hosted := runFile(t, "selfhost/zix.zix", prog)
			if native != hosted {
				t.Fatalf("sorties différentes\n--- natif ---\n%s\n--- zix.zix ---\n%s", native, hosted)
			}
			if native == "" {
				t.Fatal("sortie vide")
			}
		})
	}
}
