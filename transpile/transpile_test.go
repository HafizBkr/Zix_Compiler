package transpile

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"hafizbkrcompiler/lexer"
	"hafizbkrcompiler/parser"
)

func gen(t *testing.T, src string) (string, []string) {
	t.Helper()
	prog := parser.New(lexer.New(src)).ParseProgram()
	return Generate(prog)
}

func TestGeneratesValidStructure(t *testing.T) {
	code, errs := gen(t, `func fib(n int) int { if n<2 {return n;} return fib(n-1)+fib(n-2); } print(fib(30));`)
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	for _, want := range []string{"package main", "func fib(zd int, n int) int", "fmt.Println(/*line zix:1:1*/fib(zd + 1, 30))", "if zd > zmaxd {"} {
		if !strings.Contains(code, want) {
			t.Errorf("generated Go missing %q\n%s", want, code)
		}
	}
}

// Ce que le mode typé ne sait pas traduire passe en mode dynamique : un
// tableau vide jamais rempli (type d'élément inconnu) est désormais accepté.
func TestUntypableProgramUsesDynamicMode(t *testing.T) {
	code, errs := gen(t, `var x = []; print(len(x), x);`)
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if !strings.Contains(code, "mode dynamique") {
		t.Errorf("expected the dynamic mode\n%s", code)
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not found")
	}
	if got := runGo(t, `var x = []; print(len(x), x);`); got != "0 []" {
		t.Errorf("expected \"0 []\", got %q", got)
	}
}

func TestBorrowsEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not found")
	}
	src := `
		func incr(n ref mut int) { n = n + 1; }
		var c = 10;
		incr(ref mut c);
		incr(ref mut c);
		print(c);
	`
	if got := runGo(t, src); got != "12" {
		t.Errorf("expected \"12\", got %q", got)
	}
}

func TestArraysEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not found")
	}
	src := `
		var nombres = [10, 20, 30, 40];
		var i = 0;
		var somme = 0;
		while i < len(nombres) {
			somme = somme + nombres[i];
			i = i + 1;
		}
		var carres = [];
		var n = 1;
		while n <= 4 {
			carres = push(carres, n * n);
			n = n + 1;
		}
		print(somme, len(carres), carres[2]);
	`
	out := runGo(t, src)
	if out != "100 4 9" { // somme=100, len=4, carres[2]=9
		t.Errorf("expected \"100 4 9\", got %q", out)
	}
}

func TestStructsEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not found")
	}
	src := `
		struct Token { kind, valeur }
		var toks = [ Token { kind: "A", valeur: "x" }, Token { kind: "B", valeur: "y" } ];
		var out = "";
		for tk in toks {
			out = out + tk.kind + tk.valeur;
		}
		var p = Token { kind: "A", valeur: "z" };
		p.valeur = "w";
		print(out, p.valeur);
	`
	if out := runGo(t, src); out != "AxBy w" {
		t.Errorf("expected \"AxBy w\", got %q", out)
	}
}

func TestMapsAndEnumsEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not found")
	}
	src := `
		enum Kind { INT, PLUS }
		var k = Kind.PLUS;
		var m = map();
		put(m, "a", "1");
		put(m, "b", "2");
		var out = "";
		for key in keys(m) {
			out = out + key + "=" + get(m, key) + ";";
		}
		print(k, has(m, "a"), has(m, "z"), len(m), out);
	`
	if got := runGo(t, src); got != "PLUS true false 2 a=1;b=2;" {
		t.Errorf("got %q", got)
	}
}

// runGo transpile, compile avec go et renvoie la sortie (sans espaces en bordure).
func runGo(t *testing.T, src string) string {
	t.Helper()
	prog := parser.New(lexer.New(src)).ParseProgram()
	code, errs := Generate(prog)
	if len(errs) > 0 {
		t.Fatalf("transpile errors: %v", errs)
	}
	// Dans le module : le mode dynamique importe le runtime (zrt, object).
	if err := os.MkdirAll("../bench/_build", 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("../bench/_build", "gotest")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	f := filepath.Join(dir, "main.go")
	if err := os.WriteFile(f, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("go", "run", f).CombinedOutput()
	if err != nil {
		t.Fatalf("go run failed: %v\n%s\n--- generated ---\n%s", err, out, code)
	}
	return strings.TrimSpace(string(out))
}

// TestEndToEnd transpile un programme, le compile avec go, l'exécute et compare
// la sortie — preuve que le code généré est correct et natif.
func TestEndToEnd(t *testing.T) {
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go toolchain not found")
	}
	src := `
		func add(a int, b int) int { return a + b; }
		var x = 3;
		var s = 0;
		var i = 0;
		while i < 5 {
			s = s + i;
			i = i + 1;
		}
		print(add(x, 4), s);
	`
	code, errs := gen(t, src)
	if len(errs) > 0 {
		t.Fatalf("transpile errors: %v", errs)
	}
	// Dans le module : le mode dynamique importe le runtime (zrt, object).
	if err := os.MkdirAll("../bench/_build", 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := os.MkdirTemp("../bench/_build", "gotest")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	f := filepath.Join(dir, "main.go")
	if err := os.WriteFile(f, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := exec.Command("go", "run", f).CombinedOutput()
	if err != nil {
		t.Fatalf("go run failed: %v\n%s\n--- generated ---\n%s", err, out, code)
	}
	if got := strings.TrimSpace(string(out)); got != "7 10" {
		t.Errorf("expected \"7 10\", got %q", got)
	}
}
