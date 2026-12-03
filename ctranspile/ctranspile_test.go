package ctranspile

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"hafizbkrcompiler/lexer"
	"hafizbkrcompiler/parser"
)

func cgen(t *testing.T, src string) (string, []string) {
	t.Helper()
	prog := parser.New(lexer.New(src)).ParseProgram()
	return Generate(prog)
}

func TestGeneratesC(t *testing.T) {
	code, errs := cgen(t, `func fib(n int) int { if n<2 {return n;} return fib(n-1)+fib(n-2); } print(fib(10));`)
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	for _, want := range []string{"#include <stdio.h>", "long fib(int zd, int zl0, long n)", "static long zx_fib(int zd, int zl0, long n)", "printf("} {
		if !strings.Contains(code, want) {
			t.Errorf("generated C missing %q\n%s", want, code)
		}
	}
}

// Un nom réservé en C (double, int, printf...) ne peut pas devenir un nom de
// fonction C : le programme passe en mode dynamique, qui préfixe les noms.
func TestCReservedNamesUseDynamicMode(t *testing.T) {
	code, errs := cgen(t, `func double(n int) int { return n * 2; } print(double(3));`)
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if strings.Contains(code, "long double(") || !strings.Contains(code, "mode dynamique") {
		t.Fatal("expected the dynamic mode for a function named double")
	}
}

// Ce que le mode typé ne couvre pas (ici une struct) passe en mode dynamique,
// qui couvre tout le langage : le programme compile et s'exécute.
func TestStructUsesDynamicMode(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not found")
	}
	code, errs := cgen(t, `struct P { x, y } var p = P{x: 1, y: 2}; p.y = 5; print(p, p.x + p.y);`)
	if len(errs) > 0 {
		t.Fatalf("unexpected errors: %v", errs)
	}
	if !strings.Contains(code, "mode dynamique") {
		t.Fatal("expected the dynamic mode")
	}
	dir := t.TempDir()
	src := filepath.Join(dir, "p.c")
	if err := os.WriteFile(src, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(dir, "p")
	if out, err := exec.Command(gcc, "-std=gnu11", "-O2", "-fwrapv", "-w", "-o", bin, src, "-lm", "-ldl").CombinedOutput(); err != nil {
		t.Fatalf("gcc: %v\n%s", err, out)
	}
	out, err := exec.Command(bin).Output()
	if err != nil {
		t.Fatal(err)
	}
	if got := string(out); got != "P{x: 1, y: 5} 6\n" {
		t.Errorf("got %q", got)
	}
}

// TestEndToEnd transpile, compile avec gcc, exécute et compare la sortie —
// preuve que le C généré est correct et compile en natif.
func TestEndToEnd(t *testing.T) {
	gcc, err := exec.LookPath("gcc")
	if err != nil {
		t.Skip("gcc not found")
	}
	src := `
		func add(a int, b int) int { return a + b; }
		func even(n int) bool { return (n / 2) * 2 == n; }
		var s = 0;
		var i = 0;
		while i < 5 {
			s = s + i;
			i = i + 1;
		}
		print(add(3, 4), s, even(s));
	`
	code, errs := cgen(t, src)
	if len(errs) > 0 {
		t.Fatalf("transpile errors: %v", errs)
	}
	dir := t.TempDir()
	cfile := filepath.Join(dir, "p.c")
	bin := filepath.Join(dir, "p")
	if err := os.WriteFile(cfile, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	if out, err := exec.Command(gcc, "-O2", "-fwrapv", "-o", bin, cfile).CombinedOutput(); err != nil {
		t.Fatalf("gcc failed: %v\n%s\n--- generated ---\n%s", err, out, code)
	}
	out, err := exec.Command(bin).CombinedOutput()
	if err != nil {
		t.Fatalf("run failed: %v\n%s", err, out)
	}
	if got := strings.TrimSpace(string(out)); got != "7 10 true" {
		t.Errorf("expected \"7 10 true\", got %q", got)
	}
}
