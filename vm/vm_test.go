package vm

import (
	"testing"

	"hafizbkrcompiler/compiler"
	"hafizbkrcompiler/lexer"
	"hafizbkrcompiler/parser"
)

// run compile puis exécute une source via la VM et renvoie la sortie de print.
func run(t *testing.T, src string) string {
	t.Helper()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("erreurs de parsing: %v", errs)
	}
	comp := compiler.New()
	if err := comp.Compile(prog); err != nil {
		t.Fatalf("erreur de compilation: %v", err)
	}
	machine := New(comp.Bytecode())
	if err := machine.Run(); err != nil {
		t.Fatalf("erreur VM: %v", err)
	}
	return machine.Output()
}

func TestVMArithmeticPrecedence(t *testing.T) {
	if got := run(t, `print(3 + 5 * 2 - 8 / 4);`); got != "11\n" {
		t.Errorf("attendu \"11\\n\", obtenu %q", got)
	}
}

func TestVMGlobals(t *testing.T) {
	src := `
		var a = 12;
		var b = 11;
		var c = a + b * 2;
		print(c);
	`
	if got := run(t, src); got != "34\n" {
		t.Errorf("attendu \"34\\n\", obtenu %q", got)
	}
}

func TestVMAssignment(t *testing.T) {
	src := `
		var x = 100;
		x = x - 1;
		print(x);
	`
	if got := run(t, src); got != "99\n" {
		t.Errorf("attendu \"99\\n\", obtenu %q", got)
	}
}

func TestVMIfElse(t *testing.T) {
	cases := []struct {
		src  string
		want string
	}{
		{`if 5 > 3 { print("oui"); } else { print("non"); }`, "oui\n"},
		{`if 1 > 3 { print("oui"); } else { print("non"); }`, "non\n"},
		{`if 2 < 9 { print("petit"); }`, "petit\n"},
	}
	for _, c := range cases {
		if got := run(t, c.src); got != c.want {
			t.Errorf("src %q: attendu %q, obtenu %q", c.src, c.want, got)
		}
	}
}

func TestVMStringsAndArrays(t *testing.T) {
	if got := run(t, `print("foo" + "bar");`); got != "foobar\n" {
		t.Errorf("concat: obtenu %q", got)
	}
	if got := run(t, `print([1, 2, 3]);`); got != "[1, 2, 3]\n" {
		t.Errorf("array: obtenu %q", got)
	}
}

func TestVMBooleansAndPrefix(t *testing.T) {
	if got := run(t, `print(!(1 > 2));`); got != "true\n" {
		t.Errorf("bang: obtenu %q", got)
	}
	if got := run(t, `print(-5 + 8);`); got != "3\n" {
		t.Errorf("minus: obtenu %q", got)
	}
}

func TestVMDivisionByZero(t *testing.T) {
	p := parser.New(lexer.New(`print(1 / 0);`))
	prog := p.ParseProgram()
	comp := compiler.New()
	if err := comp.Compile(prog); err != nil {
		t.Fatalf("compilation: %v", err)
	}
	machine := New(comp.Bytecode())
	if err := machine.Run(); err == nil {
		t.Errorf("division par zéro: erreur attendue")
	}
}

func TestVMWhileAndBreakContinue(t *testing.T) {
	cases := []struct{ src, want string }{
		{`var i=0; var s=0; while i<5 { s=s+i; i=i+1; } print(s);`, "10\n"},
		{`var i=0; while i<10 { i=i+1; if i==3 {continue;} if i==6 {break;} print(i); }`, "1\n2\n4\n5\n"},
	}
	for _, c := range cases {
		if got := run(t, c.src); got != c.want {
			t.Errorf("src %q: attendu %q, obtenu %q", c.src, c.want, got)
		}
	}
}

func TestVMForIndexLen(t *testing.T) {
	cases := []struct{ src, want string }{
		{`var a=[10,20,30]; var s=0; for v in a { s=s+v; } print(s);`, "60\n"},
		{`print([5,6,7][1], len([5,6,7]));`, "6 3\n"},
		{`for c in "ab" { print(c); }`, "a\nb\n"},
		{`var s=0; for n in [1,2,3,4] { if n==2 {continue;} if n==4 {break;} s=s+n; } print(s);`, "4\n"},
	}
	for _, c := range cases {
		if got := run(t, c.src); got != c.want {
			t.Errorf("src %q: attendu %q, obtenu %q", c.src, c.want, got)
		}
	}
}

func TestVMPushAndSlice(t *testing.T) {
	cases := []struct{ src, want string }{
		{`var a=[]; var n=1; while n<=3 { a=push(a,n*n); n=n+1; } print(a);`, "[1, 4, 9]\n"},
		{`print(slice("compilateur",0,4));`, "comp\n"},
		{`print(slice([1,2,3,4,5],1,3));`, "[2, 3]\n"},
	}
	for _, c := range cases {
		if got := run(t, c.src); got != c.want {
			t.Errorf("src %q: attendu %q, obtenu %q", c.src, c.want, got)
		}
	}
}

func TestVMStructsEnumsLogic(t *testing.T) {
	cases := []struct{ src, want string }{
		{`struct T { k, v } var t = T{k:"A", v:"x"}; print(t.k, t.v); t.k="B"; print(t.k);`, "A x\nB\n"},
		{`enum K { INT, PLUS } var k = K.PLUS; print(k, k==K.PLUS, k==K.INT);`, "PLUS true false\n"},
		{`print(true && true, true && false, false || true, 1<2 && 2<3);`, "true false true true\n"},
		{`print("7" >= "0" && "7" <= "9");`, "true\n"},
	}
	for _, c := range cases {
		if got := run(t, c.src); got != c.want {
			t.Errorf("src %q: attendu %q, obtenu %q", c.src, c.want, got)
		}
	}
}

func TestVMMaps(t *testing.T) {
	src := `
		var m = map();
		put(m, "a", "1");
		put(m, "b", "2");
		var out = "";
		for k in keys(m) { out = out + k + "=" + get(m, k) + ";"; }
		print(get(m, "a"), has(m, "a"), has(m, "z"), len(m), out);
	`
	if got := run(t, src); got != "1 true false 2 a=1;b=2;\n" {
		t.Errorf("obtenu %q", got)
	}
}

func TestVMBorrows(t *testing.T) {
	cases := []struct{ src, want string }{
		{`func incr(n ref mut int) { n = n + 1; } var c = 10; incr(ref mut c); incr(ref mut c); print(c);`, "12\n"},
		{`func show(s ref string) { print(s); } var nom = "Zix"; show(ref nom); print(nom);`, "Zix\nZix\n"},
	}
	for _, c := range cases {
		if got := run(t, c.src); got != c.want {
			t.Errorf("src %q: attendu %q, obtenu %q", c.src, c.want, got)
		}
	}
}

func TestVMFunctions(t *testing.T) {
	cases := []struct{ src, want string }{
		{`func add(a int, b int) int { return a + b; } print(add(3, 4));`, "7\n"},
		{`func fib(n int) int { if n < 2 { return n; } return fib(n-1)+fib(n-2); } print(fib(15));`, "610\n"},
		{`func sq(x int) int { var r = x * x; return r; } print(sq(9));`, "81\n"},
	}
	for _, c := range cases {
		if got := run(t, c.src); got != c.want {
			t.Errorf("src %q: attendu %q, obtenu %q", c.src, c.want, got)
		}
	}
}

// Une fonction dont le dernier return est dans une branche non prise doit
// rendre la main à l'appelant (et non sortir du bytecode, ce qui arrêtait
// tout le programme en silence).
func TestVMReturnInUntakenBranch(t *testing.T) {
	cases := []struct{ src, want string }{
		{`func f() { if false { return; } } f(); print("après");`, "après\n"},
		{`func f(n int) int { if n > 0 { return n; } } print(f(-1)); print("après");`, "null\naprès\n"},
		{`func f(n int) int { if n > 0 { return n; } } print(f(3));`, "3\n"},
		{`var g = func() { if false { return; } }; g(); print("après");`, "après\n"},
		{`func f() { while true { if true { return; } } } f(); print("après");`, "après\n"},
	}
	for _, c := range cases {
		if got := run(t, c.src); got != c.want {
			t.Errorf("src %q: attendu %q, obtenu %q", c.src, c.want, got)
		}
	}
}

// --- Parité avec l'interpréteur (VM « mise à niveau ») -------------------

func expect(t *testing.T, src, want string) {
	t.Helper()
	if got := run(t, src); got != want {
		t.Errorf("attendu %q, obtenu %q", want, got)
	}
}

// Une closure capture la variable elle-même (par référence) : son état
// survit entre les appels et la fonction englobante voit les modifications.
func TestVMClosuresCaptureByReference(t *testing.T) {
	expect(t, `
		func compteur() {
			var n = 0;
			var inc = func() int { n = n + 1; return n; };
			inc();
			inc();
			print("interne", n);
			return inc;
		}
		var c1 = compteur();
		var c2 = compteur();
		print(c1(), c1(), c2());
	`, "interne 2\ninterne 2\n3 4 3\n")
}

// Chaque tour de boucle a sa propre variable (comme l'interpréteur).
func TestVMLoopVariableIsFreshPerIteration(t *testing.T) {
	expect(t, `
		var fs = [];
		for x in [1, 2, 3] { fs = push(fs, func() int { return x * 10; }); }
		var out = [];
		for f in fs { out = push(out, f()); }
		print(out);
	`, "[10, 20, 30]\n")
}

// Récursion d'une fonction locale, closures imbriquées sur trois niveaux.
func TestVMNestedClosuresAndLocalRecursion(t *testing.T) {
	expect(t, `
		func dehors(base int) {
			func fact(n int) int { if n < 2 { return 1; } return n * fact(n - 1); }
			return func(k int) { return func() int { return base + fact(k); }; };
		}
		var g = dehors(100);
		var h = g(5);
		print(h());
	`, "220\n")
}

// Une variable déclarée dans un bloc ne déborde pas sur la portée extérieure.
func TestVMBlockScoping(t *testing.T) {
	expect(t, `
		var x = 1;
		if true { var x = 2; print(x); }
		print(x);
		func f() int { var y = 5; while y > 4 { var y = 0; y = y + 1; break; } return y; }
		print(f());
	`, "2\n1\n5\n")
}

// Opérandes évaluées de gauche à droite (y compris pour < et <=), champs de
// struct évalués dans l'ordre du littéral.
func TestVMEvaluationOrder(t *testing.T) {
	expect(t, `
		var log = [];
		func t(v int) int { log = push(log, v); return v; }
		print(t(1) < t(2), t(3) <= t(4));
		struct P { a int, b int }
		var p = P{b: t(5), a: t(6)};
		print(log, p);
	`, "true true\n[1, 2, 3, 4, 5, 6] P{a: 6, b: 5}\n")
}

// try / catch : erreurs de l'interpréteur et de la VM, avec la ligne, depuis
// une fonction appelée ; return et break à travers un try.
func TestVMTryCatch(t *testing.T) {
	expect(t, `
		func risque(k int) int {
			var t = [1, 2];
			if k == 0 { raise("zéro"); }
			return t[k];
		}
		for k in [1, 0, 7] {
			try { print(risque(k)); } catch e { print("pris:", e); }
		}
		func sortie() int { try { return 42; } catch e { return 0; } }
		while true { try { break; } catch e { } }
		try { var z = 1 / 0; } catch e { print(e); }
		print(sortie(), "fin");
	`, "2\npris: zéro\npris: index out of bounds: 7 (size 2)\ndivision by zero\n42 fin\n")
}

// Flottants, chaînes accentuées, maps, switch, bibliothèque standard, et les
// booléens des builtins identiques à ceux de la VM.
func TestVMLanguageAndStdlib(t *testing.T) {
	expect(t, `
		print(7 / 2, 7.0 / 2, -2.5 * 2, sqrt(16.0), round(2.6));
		var s = "héllo";
		print(len(s), s[1], upper(s), contains(s, "ll") == true);
		var m = map();
		m["a"] = 1;
		m["a"] = m["a"] + 1;
		print(m, has(m, "b"), keys(m), type_of(m), type_of(print));
		func nom(n int) string {
			switch n { case 1, 2 { return "petit"; } default { return "grand"; } }
			return "?";
		}
		print(nom(2), nom(9), format("{}-{}", 1, "x"), json_str([1, "a"]));
		var a = [1, 2];
		a[1] = 20;
		print(a, find_all("[0-9]+", "a1b22"));
	`, "3 3.5 -5 4 3\n5 é HÉLLO true\n{a: 2} false [a] map func\npetit grand 1-x [1,\"a\"]\n[1, 20] [1, 22]\n")
}

// Emprunts : ref mut, paramètre non typé qui reçoit un emprunt.
func TestVMBorrowsThroughUntypedParams(t *testing.T) {
	expect(t, `
		func incr(n ref mut int) { n = n + 1; }
		func double(x) { x = x * 2; }
		func taille(a) int { return len(a); }
		var v = 5;
		incr(ref mut v);
		double(ref mut v);
		var arr = [1, 2, 3];
		print(v, taille(ref arr), taille(arr));
	`, "12 3 3\n")
}
