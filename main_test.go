package main

import (
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"hafizbkrcompiler/ast"
	"hafizbkrcompiler/checker"
	"hafizbkrcompiler/compiler"
	"hafizbkrcompiler/ctranspile"
	"hafizbkrcompiler/interp"
	"hafizbkrcompiler/object"
	"hafizbkrcompiler/ownership"
	"hafizbkrcompiler/transpile"
	"hafizbkrcompiler/vm"
)

// exitSignal interrompt un programme qui appelle exit() pendant un test.
type exitSignal struct{ code int }

// loadRaw charge un fichier (imports résolus), sans analyse ni réécriture.
func loadRaw(t *testing.T, path string) *ast.Program {
	t.Helper()
	names := map[string]bool{}
	collectStructNames(path, map[string]bool{}, names)
	stmts, errs := loadFile(path, map[string]bool{}, names)
	if len(errs) > 0 {
		t.Fatalf("%s: erreurs de syntaxe : %v", path, errs)
	}
	return &ast.Program{Statements: stmts}
}

// load charge un fichier (imports résolus) avec la pipeline native.
func load(t *testing.T, path string) *ast.Program {
	t.Helper()
	names := map[string]bool{}
	collectStructNames(path, map[string]bool{}, names)
	stmts, errs := loadFile(path, map[string]bool{}, names)
	if len(errs) > 0 {
		t.Fatalf("%s: erreurs de syntaxe : %v", path, errs)
	}
	prog := &ast.Program{Statements: stmts}
	nativeDiagnosticsMode(prog, SharedPragma(path)) // réécriture du mode strict
	return prog
}

// nativeReport renvoie le rapport d'erreurs complet du Zix natif pour un
// fichier (syntaxe, puis types, puis ownership), ou "" s'il est valide.
func nativeReport(path string) string {
	names := map[string]bool{}
	collectStructNames(path, map[string]bool{}, names)
	stmts, errs := loadFile(path, map[string]bool{}, names)
	if len(errs) > 0 {
		return "Syntax errors:\n  - " + strings.Join(errs, "\n  - ") + "\n"
	}
	return nativeDiagnosticsMode(&ast.Program{Statements: stmts}, SharedPragma(path))
}

// nativeDiagnostics renvoie le rapport d'erreurs du Zix natif (même texte que
// celui de la commande zix), ou "" si le programme est valide. Comme zix, le
// mode strict (par défaut) réécrit le programme (déplacements, copies).
func nativeDiagnostics(prog *ast.Program) string { return nativeDiagnosticsMode(prog, false) }

func nativeDiagnosticsMode(prog *ast.Program, shared bool) string {
	report := func(title string, errs []string) string {
		var b strings.Builder
		b.WriteString(title + ":\n")
		for _, e := range errs {
			b.WriteString("  - " + e + "\n")
		}
		return b.String()
	}
	if c := checker.New(); !c.Check(prog) {
		return report("Semantic errors", c.Errors())
	}
	o := ownership.NewStrict()
	if shared {
		o = ownership.New()
	}
	if !o.Check(prog) {
		return report("Ownership errors", o.Errors())
	}
	return ""
}

// run exécute un programme valide et renvoie sa sortie (et le code d'exit()).
func run(t *testing.T, path string, args ...string) (out string, code int) {
	t.Helper()
	if d := nativeReport(path); d != "" {
		t.Fatalf("%s: programme invalide :\n%s", path, d)
	}
	prog := load(t, path)
	m := interp.New()
	m.Args = args
	m.ExitFunc = func(c int) { panic(exitSignal{c}) }
	defer func() {
		if r := recover(); r != nil {
			sig, ok := r.(exitSignal)
			if !ok {
				panic(r)
			}
			out, code = m.Output(), sig.code
		}
	}()
	if e, ok := m.Run(prog).(*object.Error); ok {
		t.Fatalf("%s: erreur d'exécution : %s", path, e.Message)
	}
	return m.Output(), 0
}

// runVM exécute un programme valide avec le backend bytecode (-vm).
func runVM(t *testing.T, path string, args ...string) (out string, code int) {
	t.Helper()
	if d := nativeReport(path); d != "" {
		t.Fatalf("%s: programme invalide :\n%s", path, d)
	}
	prog := load(t, path)
	comp := compiler.New()
	if err := comp.Compile(prog); err != nil {
		t.Fatalf("%s: compilation : %v", path, err)
	}
	m := vm.New(comp.Bytecode())
	m.Args = args
	m.ExitFunc = func(c int) { panic(exitSignal{c}) }
	defer func() {
		if r := recover(); r != nil {
			sig, ok := r.(exitSignal)
			if !ok {
				panic(r)
			}
			out, code = m.Output(), sig.code
		}
	}()
	if err := m.Run(); err != nil {
		t.Fatalf("%s: erreur VM : %v", path, err)
	}
	return m.Output(), 0
}

// programs : les programmes valides du dépôt (sorties comparées entre moteurs).
var programs = []string{
	"selfhost/demo.zix", "selfhost/full.zix",
	"examples/borrows.zix", "examples/demo.zix", "examples/drops.zix",
	"examples/features.zix", "examples/loops.zix", // mathlib.zix : module (importé par scripting.zix)
	"examples/mini_lexer.zix", "examples/scripting.zix", "examples/script.zix",
	"examples/selfhost_calc.zix", "examples/showcase.zix",
	"examples/stdlib2.zix", "examples/structs.zix", "examples/vm.zix", "examples/methods.zix", "examples/interfaces.zix", "examples/concurrence.zix", "examples/parallele.zix", "examples/stdlib3.zix", "examples/copies.zix", "examples/tableaux_types.zix", "examples/boucles_natives.zix", "examples/emprunts.zix", "examples/affectations.zix", "examples/chaines.zix", "examples/maps_typees.zix", "examples/enums.zix", "examples/option_result.zix", "examples/emprunts_elements.zix", "examples/generiques.zix",
	"testdata/sort_mixte.zix", "testdata/ticket7.zix", "testdata/recursion_profonde.zix", "testdata/retours_complets.zix",
	"testdata/entiers_limites.zix",
}

// TestVMParity : la VM produit exactement la sortie de l'interpréteur.
func TestVMParity(t *testing.T) {
	for _, prog := range programs {
		t.Run(prog, func(t *testing.T) {
			want, _ := run(t, prog)
			got, code := runVM(t, prog)
			if got != want || code != 0 {
				t.Fatalf("sorties différentes (code %d)\n--- interpréteur ---\n%s\n--- VM ---\n%s", code, want, got)
			}
		})
	}
}

// TestVMSelfHosting : zix.zix tourne aussi sur la VM — programmes, diagnostics
// et auto-vérification identiques.
func TestVMSelfHosting(t *testing.T) {
	for _, prog := range []string{"selfhost/demo.zix", "selfhost/full.zix", "examples/showcase.zix"} {
		want, _ := run(t, prog)
		if got, code := runVM(t, "selfhost/zix.zix", prog); got != want || code != 0 {
			t.Fatalf("%s : zix.zix sur VM diffère (code %d)\n%s", prog, code, got)
		}
	}
	files, _ := filepath.Glob("selfhost/errors/*.zix")
	for _, f := range files {
		want := nativeReport(f)
		if got, code := runVM(t, "selfhost/zix.zix", "-check", f); got != want || code != 1 {
			t.Fatalf("%s : diagnostics sur VM différents\n--- natif ---\n%s--- VM ---\n%s", f, want, got)
		}
	}
	if out, code := runVM(t, "selfhost/zix.zix", "-check", "selfhost/zix.zix"); out != "OK: program is valid.\n" || code != 0 {
		t.Fatalf("auto-vérification sur VM : code %d, %q", code, out)
	}
}

// TestSelfHosting : l'interpréteur Zix écrit en Zix (selfhost/zix.zix) doit
// produire EXACTEMENT la même sortie que l'interpréteur natif, sur chaque
// exemple du dépôt et sur le banc d'essai selfhost/full.zix.
func TestSelfHosting(t *testing.T) {
	for _, prog := range programs {
		t.Run(prog, func(t *testing.T) {
			native, _ := run(t, prog)
			hosted, code := run(t, "selfhost/zix.zix", prog)
			if native != hosted || code != 0 {
				t.Fatalf("sorties différentes (code %d)\n--- natif ---\n%s\n--- zix.zix ---\n%s", code, native, hosted)
			}
			if native == "" {
				t.Fatal("sortie vide")
			}
		})
	}
}

// TestSelfHostedDiagnostics : les analyses statiques écrites en Zix
// (selfhost/check.zix) doivent rejeter chaque programme invalide du corpus
// avec EXACTEMENT les mêmes erreurs que le Zix natif.
func TestSelfHostedDiagnostics(t *testing.T) {
	files, _ := filepath.Glob("selfhost/errors/*.zix")
	if len(files) == 0 {
		t.Fatal("corpus d'erreurs introuvable")
	}
	for _, f := range files {
		t.Run(f, func(t *testing.T) {
			want := nativeReport(f)
			if want == "" {
				t.Fatalf("%s devrait être invalide pour le Zix natif", f)
			}
			got, code := run(t, "selfhost/zix.zix", "-check", f)
			if got != want || code != 1 {
				t.Fatalf("diagnostics différents (code %d)\n--- natif ---\n%s--- zix.zix ---\n%s", code, want, got)
			}
		})
	}
}

// TestBootstrap : zix.zix vérifie son propre code source, puis s'exécute
// lui-même (natif -> zix.zix -> zix.zix -> programme).
func TestBootstrap(t *testing.T) {
	out, code := run(t, "selfhost/zix.zix", "-check", "selfhost/zix.zix")
	if out != "OK: program is valid.\n" || code != 0 {
		t.Fatalf("auto-vérification : code %d, sortie %q", code, out)
	}
	native, _ := run(t, "selfhost/demo.zix")
	twice, code := run(t, "selfhost/zix.zix", "selfhost/zix.zix", "selfhost/demo.zix")
	if twice != native || code != 0 {
		t.Fatalf("zix.zix exécuté par zix.zix : code %d\n%s", code, twice)
	}
}

// TestGoBackendParity : chaque programme, compilé en exécutable natif par le
// backend Go (zix -build, runtime embarqué), produit exactement la sortie de
// l'interpréteur — y compris zix.zix lui-même, compilé.
func TestGoBackendParity(t *testing.T) {
	if testing.Short() {
		t.Skip("compilation Go : ignoré en mode -short")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not found")
	}
	dir := t.TempDir()
	build := func(t *testing.T, path, out string) string {
		code, errs := transpile.Generate(load(t, path))
		if len(errs) > 0 {
			t.Fatalf("%s: %v", path, errs)
		}
		exe := filepath.Join(dir, out)
		if err := buildExecutable(code, exe); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return exe
	}
	runExe := func(t *testing.T, exe string, args ...string) string {
		out, err := exec.Command(exe, args...).Output()
		if err != nil {
			t.Fatalf("%s: %v", exe, err)
		}
		return string(out)
	}
	// Sorties de référence calculées en séquence : l'interpréteur garde sa
	// ligne courante dans une variable globale (pas d'exécutions parallèles
	// dans un même processus). Seules les compilations Go tournent en parallèle.
	wants := map[string]string{}
	for _, prog := range append(programs, "selfhost/full.zix") {
		wants[prog], _ = run(t, prog)
	}
	for _, prog := range programs {
		prog, name := prog, strings.ReplaceAll(strings.TrimSuffix(prog, ".zix"), "/", "_")
		want := wants[prog]
		t.Run(prog, func(t *testing.T) {
			t.Parallel()
			if got := runExe(t, build(t, prog, name)); got != want {
				t.Fatalf("sorties différentes\n--- interpréteur ---\n%s\n--- Go ---\n%s", want, got)
			}
		})
	}
	t.Run("zix.zix compilé", func(t *testing.T) {
		t.Parallel()
		zixc := build(t, "selfhost/zix.zix", "zixc")
		want := wants["selfhost/full.zix"]
		if got := runExe(t, zixc, "selfhost/full.zix"); got != want {
			t.Fatalf("zix.zix compilé diffère\n%s", got)
		}
		if got := runExe(t, zixc, "-check", "selfhost/zix.zix"); got != "OK: program is valid.\n" {
			t.Fatalf("auto-vérification : %q", got)
		}
	})
}

// TestSelfHostedGoCodegen : le compilateur Zix -> Go écrit en Zix
// (selfhost/gogen.zix) produit, pour chaque programme, EXACTEMENT le code Go
// du compilateur natif (mode dynamique) — zix.zix compris.
func TestSelfHostedGoCodegen(t *testing.T) {
	for _, prog := range append(programs, "selfhost/zix.zix") {
		t.Run(prog, func(t *testing.T) {
			want, errs := transpile.GenerateDynamic(load(t, prog))
			if len(errs) > 0 {
				t.Fatalf("%v", errs)
			}
			got, code := runVM(t, "selfhost/zix.zix", "-go", prog)
			if got != want || code != 0 {
				t.Fatalf("code Go différent (code %d) : %d octets attendus, %d obtenus", code, len(want), len(got))
			}
		})
	}
}

// TestCompilerFixpoint : Zix se compile lui-même. Le compilateur écrit en Zix,
// compilé par le Zix natif, recompile son propre source ; le résultat, compilé
// à son tour, reproduit exactement le même code (point fixe du bootstrap).
func TestCompilerFixpoint(t *testing.T) {
	if testing.Short() {
		t.Skip("compilation Go : ignoré en mode -short")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not found")
	}
	dir := t.TempDir()
	native, errs := transpile.GenerateDynamic(load(t, "selfhost/zix.zix"))
	if len(errs) > 0 {
		t.Fatalf("%v", errs)
	}
	stage := func(goSrc, name string) string { // compile, puis se compile lui-même
		exe := filepath.Join(dir, name)
		if err := buildExecutable(goSrc, exe); err != nil {
			t.Fatal(err)
		}
		out, err := exec.Command(exe, "-go", "selfhost/zix.zix").Output()
		if err != nil {
			t.Fatalf("%s -go : %v", name, err)
		}
		return string(out)
	}
	gen1 := stage(native, "zixc1")
	if gen1 != native {
		t.Fatal("zixc1 (compilé par le natif) ne reproduit pas le code du compilateur natif")
	}
	if gen2 := stage(gen1, "zixc2"); gen2 != gen1 {
		t.Fatal("pas de point fixe : zixc2 produit un code différent de zixc1")
	}
}

// TestCBackendParity : chaque programme, compilé en C (zix -build -c) puis par
// gcc, produit exactement la sortie de l'interpréteur ; zix.zix compilé en C
// exécute, vérifie et compile d'autres programmes à l'identique.
func TestCBackendParity(t *testing.T) {
	if testing.Short() {
		t.Skip("compilation C : ignoré en mode -short")
	}
	if _, err := exec.LookPath("gcc"); err != nil {
		t.Skip("gcc not found")
	}
	dir := t.TempDir()
	build := func(t *testing.T, path, name string) string {
		code, errs := ctranspile.Generate(load(t, path))
		if len(errs) > 0 {
			t.Fatalf("%s: %v", path, errs)
		}
		exe := filepath.Join(dir, name)
		if err := buildCExecutable(code, exe); err != nil {
			t.Fatalf("%s: %v", path, err)
		}
		return exe
	}
	runExe := func(t *testing.T, exe string, args ...string) string {
		out, err := exec.Command(exe, args...).Output()
		if err != nil {
			t.Fatalf("%s %v: %v", exe, args, err)
		}
		return string(out)
	}
	wants := map[string]string{}
	for _, prog := range programs {
		wants[prog], _ = run(t, prog)
	}
	for _, prog := range programs {
		prog, name := prog, strings.ReplaceAll(strings.TrimSuffix(prog, ".zix"), "/", "_")
		want := wants[prog]
		t.Run(prog, func(t *testing.T) {
			t.Parallel()
			if got := runExe(t, build(t, prog, name)); got != want {
				t.Fatalf("sorties différentes\n--- interpréteur ---\n%s\n--- C ---\n%s", want, got)
			}
		})
	}
	t.Run("zix.zix compilé en C", func(t *testing.T) {
		t.Parallel()
		zixc := build(t, "selfhost/zix.zix", "zixc")
		if got := runExe(t, zixc, "selfhost/full.zix"); got != wants["selfhost/full.zix"] {
			t.Fatalf("exécution différente\n%s", got)
		}
		if got := runExe(t, zixc, "-check", "selfhost/zix.zix"); got != "OK: program is valid.\n" {
			t.Fatalf("auto-vérification : %q", got)
		}
	})
}

// TestGoTypedParity : programmes traduits par le mode typé du backend Go
// (divisions, range, récursion trop profonde) et erreurs non rattrapées en mode
// dynamique (testdata/traces) : même sortie, même message d'erreur (ligne et
// pile) et même code de sortie que l'interpréteur ; de même pour le binaire C.
func TestGoTypedParity(t *testing.T) {
	if testing.Short() {
		t.Skip("compilation Go : ignoré en mode -short")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not found")
	}
	dir := t.TempDir()
	zix := filepath.Join(dir, "zix")
	if out, err := exec.Command("go", "build", "-o", zix, ".").CombinedOutput(); err != nil {
		t.Fatalf("go build: %v\n%s", err, out)
	}
	exec3 := func(name string, args ...string) (string, string, int) {
		var o, e strings.Builder
		cmd := exec.Command(name, args...)
		cmd.Stdout, cmd.Stderr = &o, &e
		code := 0
		if err := cmd.Run(); err != nil {
			ee, ok := err.(*exec.ExitError)
			if !ok {
				t.Fatalf("%s: %v", name, err)
			}
			code = ee.ExitCode()
		}
		return o.String(), e.String(), code
	}
	files, _ := filepath.Glob("testdata/go_typed/*.zix")
	if len(files) == 0 {
		t.Fatal("aucun programme dans testdata/go_typed")
	}
	traces, _ := filepath.Glob("testdata/traces/*.zix")
	for _, f := range append(files, traces...) {
		if code, _ := transpile.Generate(load(t, f)); strings.HasPrefix(f, "testdata/go_typed/") && !strings.Contains(code, "func zdiv") && !strings.Contains(code, "zra1") && !strings.Contains(code, "func zoverflow") {
			t.Fatalf("%s : le mode typé n'est pas utilisé", f)
		}
		o1, e1, c1 := exec3(zix, f)
		exe := filepath.Join(dir, filepath.Base(f)+".bin")
		if _, e, c := exec3(zix, "-build", f, "-o", exe); c != 0 {
			t.Fatalf("%s : -build : %s", f, e)
		}
		o2, e2, c2 := exec3(exe)
		if o1 != o2 || e1 != e2 || c1 != c2 {
			t.Fatalf("%s diffère\n--- interpréteur (%d) ---\n%s%s\n--- Go (%d) ---\n%s%s", f, c1, o1, e1, c2, o2, e2)
		}
		// Binaire C (typé ou dynamique) : même sortie, même erreur, même pile.
		if _, err := exec.LookPath("gcc"); err == nil {
			cexe := exe + ".c.bin"
			if _, e, c := exec3(zix, "-build", "-c", f, "-o", cexe); c != 0 {
				t.Fatalf("%s : -build -c : %s", f, e)
			}
			if o3, e3, c3 := exec3(cexe); o1 != o3 || e1 != e3 || c1 != c3 {
				t.Fatalf("%s diffère\n--- interpréteur (%d) ---\n%s%s\n--- C (%d) ---\n%s%s", f, c1, o1, e1, c3, o3, e3)
			}
		}
	}
}
