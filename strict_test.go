package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"hafizbkrcompiler/ast"
	"hafizbkrcompiler/checker"
	"hafizbkrcompiler/compiler"
	"hafizbkrcompiler/ctranspile"
	"hafizbkrcompiler/interp"
	"hafizbkrcompiler/ownership"
	"hafizbkrcompiler/transpile"
	"hafizbkrcompiler/vm"
)

// loadStrict charge un programme et applique le mode strict (vérification +
// réécriture) ; renvoie aussi le rapport d'erreurs ("" si valide).
func loadStrict(t *testing.T, path string) (*ast.Program, string) {
	t.Helper()
	prog := loadRaw(t, path)
	if c := checker.New(); !c.Check(prog) {
		t.Fatalf("%s: %v", path, c.Errors())
	}
	o := ownership.NewStrict()
	if SharedPragma(path) { // `// zix:shared` : mode partagé, comme zix
		o = ownership.New()
	}
	if !o.Check(prog) {
		return prog, "Ownership errors:\n  - " + strings.Join(o.Errors(), "\n  - ") + "\n"
	}
	return prog, ""
}

// strictPrograms : programmes valides en mode strict.
var strictPrograms = []string{
	"examples/strict.zix", "examples/features.zix", "examples/script.zix", "examples/structs.zix",
	"examples/showcase.zix", "examples/concurrence.zix", "examples/parallele.zix",
	"examples/methods.zix", "examples/interfaces.zix", "selfhost/full.zix", "selfhost/demo.zix",
	"examples/tableaux_types.zix", "examples/boucles_natives.zix", "examples/emprunts.zix",
}

// TestStrictParity : en mode strict, interpréteur, VM, Go et C donnent la même
// sortie ; un programme sans partage donne la même sortie qu'en mode normal.
func TestStrictParity(t *testing.T) {
	dir := t.TempDir()
	for _, path := range strictPrograms {
		prog, diag := loadStrict(t, path)
		if diag != "" {
			t.Fatalf("%s refusé en mode strict :\n%s", path, diag)
		}
		m := interp.New()
		if res := m.Run(prog); res != nil {
			if e, ok := res.(interface{ Inspect() string }); ok && strings.HasPrefix(e.Inspect(), "ERROR") {
				t.Fatalf("%s: %s", path, e.Inspect())
			}
		}
		want := m.Output()
		if path != "examples/strict.zix" { // sans partage observable : même sortie qu'en mode partagé
			sp := loadRaw(t, path)
			checker.New().Check(sp)
			ownership.New().Check(sp)
			sm := interp.New()
			sm.Run(sp)
			if sm.Output() != want {
				t.Errorf("%s : sortie différente du mode partagé\n--- partagé ---\n%s\n--- strict ---\n%s", path, sm.Output(), want)
			}
		}
		comp := compiler.New()
		if err := comp.Compile(prog); err != nil {
			t.Fatal(err)
		}
		v := vm.New(comp.Bytecode())
		if err := v.Run(); err != nil || v.Output() != want {
			t.Errorf("%s : VM différente (%v)\n%s", path, err, v.Output())
		}
		if testing.Short() {
			continue
		}
		name := strings.ReplaceAll(strings.TrimSuffix(path, ".zix"), "/", "_")
		goSrc, errs := transpile.Generate(prog)
		if len(errs) > 0 {
			t.Fatal(errs)
		}
		goExe := filepath.Join(dir, name+"_go")
		if err := buildExecutable(goSrc, goExe); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(goExe).Output(); err != nil || string(out) != want {
			t.Errorf("%s : binaire Go différent (%v)\n%s", path, err, out)
		}
		if _, err := exec.LookPath("gcc"); err != nil {
			continue
		}
		cSrc, errs := ctranspile.Generate(prog)
		if len(errs) > 0 {
			t.Fatal(errs)
		}
		cExe := filepath.Join(dir, name+"_c")
		if err := buildCExecutable(cSrc, cExe); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command(cExe).Output(); err != nil || string(out) != want {
			t.Errorf("%s : binaire C différent (%v)\n%s", path, err, out)
		}
	}
}

// TestStrictErrors : les partages sont refusés (rapport de référence .out).
func TestStrictErrors(t *testing.T) {
	files, _ := filepath.Glob("examples/strict_errors/*.zix")
	for _, f := range files {
		_, got := loadStrict(t, f)
		ref := strings.TrimSuffix(f, ".zix") + ".out"
		want, err := os.ReadFile(ref)
		if err != nil {
			t.Fatalf("référence manquante %s (sortie attendue) :\n%s", ref, got)
		}
		if got != string(want) {
			t.Errorf("%s :\n--- attendu ---\n%s\n--- obtenu ---\n%s", f, want, got)
		}
	}
}

// noGCPrograms : programmes compilés sans GC et vérifiés par AddressSanitizer
// (accès invalides, double libération, fuites). Valeur : fuites tolérées (le
// programme rattrape des erreurs : le saut vers catch ne libère pas encore les
// valeurs en cours).
var noGCPrograms = map[string]bool{
	"examples/strict.zix": false, "testdata/ticket7.zix": false, "examples/nogc_stress.zix": false, "examples/features.zix": false,
	"examples/script.zix": false, "examples/structs.zix": false, "examples/showcase.zix": false,
	"examples/borrows.zix": false, "examples/demo.zix": false, "examples/drops.zix": false,
	"examples/loops.zix": false, "examples/mini_lexer.zix": false, "examples/selfhost_calc.zix": false,
	"examples/stdlib3.zix": false, "examples/vm.zix": false, "bench/fib.zix": false,
	"examples/scripting.zix": false, "examples/stdlib2.zix": false, "examples/nogc_erreurs.zix": false,
	"examples/concurrence.zix": false, "examples/parallele.zix": false,
	"examples/methods.zix": false, "examples/interfaces.zix": false, "selfhost/full.zix": false,
	"selfhost/demo.zix": false, "examples/copies.zix": false, "examples/tableaux_types.zix": false, "examples/boucles_natives.zix": false, "examples/emprunts.zix": false, "examples/affectations.zix": false, "examples/chaines.zix": false, "examples/maps_typees.zix": false, "examples/enums.zix": false, "examples/option_result.zix": false, "examples/emprunts_elements.zix": false,
	"examples/cycles.zix": false, "examples/cycles_strict.zix": false,
}

var liveRe = regexp.MustCompile(`zix: (\d+) objet\(s\) vivant\(s\), (\d+) tâche`)

// TestNoGC : sans GC, même sortie que l'interpréteur strict, et ASan propre.
func TestNoGC(t *testing.T) {
	if testing.Short() {
		t.Skip("compilation C : ignoré en mode -short")
	}
	if _, err := exec.LookPath("gcc"); err != nil {
		t.Skip("gcc not found")
	}
	dir := t.TempDir()
	for path, leaksOK := range noGCPrograms {
		path, leaksOK := path, leaksOK
		t.Run(path, func(t *testing.T) {
			prog, diag := loadStrict(t, path)
			if diag != "" {
				t.Fatalf("refusé en mode strict :\n%s", diag)
			}
			m := interp.New()
			m.Run(prog)
			want := m.Output()
			src, errs := ctranspile.GenerateNoGC(prog)
			if len(errs) > 0 {
				t.Fatal(errs)
			}
			name := strings.ReplaceAll(strings.TrimSuffix(path, ".zix"), "/", "_")
			cfile, exe := filepath.Join(dir, name+".c"), filepath.Join(dir, name)
			os.WriteFile(cfile, []byte(src), 0o644)
			cc := exec.Command("gcc", "-std=gnu11", "-O1", "-g", "-w", "-fwrapv", "-fsanitize=address,undefined",
				"-fno-omit-frame-pointer", "-o", exe, cfile, "-lm", "-ldl")
			if out, err := cc.CombinedOutput(); err != nil {
				t.Skipf("gcc -fsanitize indisponible : %v\n%s", err, out)
			}
			run := exec.Command(exe)
			run.Env = append(os.Environ(), "ZIX_LEAKS=1")
			if leaksOK {
				run.Env = append(run.Env, "ASAN_OPTIONS=detect_leaks=0")
			}
			var stderr strings.Builder
			run.Stderr = &stderr
			out, err := run.Output()
			// ASan avertit (sans erreur) pour les coroutines des tâches (swapcontext).
			if err != nil || strings.Contains(stderr.String(), "ERROR") {
				t.Fatalf("erreur mémoire (%v) :\n%s", err, stderr.String())
			}
			if string(out) != want {
				t.Fatalf("sortie différente\n--- strict ---\n%s\n--- sans GC ---\n%s", want, out)
			}
			// Compteur du runtime : ASan ne voit pas un objet encore référencé
			// (cycle, racine oubliée). Seule une tâche interrompue à la sortie
			// peut garder des valeurs sur sa pile.
			m2 := liveRe.FindStringSubmatch(stderr.String())
			if m2 == nil {
				t.Fatalf("compteur d'objets absent :\n%s", stderr.String())
			}
			if m2[1] != "0" && m2[2] == "0" && !leaksOK {
				t.Fatalf("%s objet(s) encore vivant(s) à la sortie", m2[1])
			}
		})
	}
}
