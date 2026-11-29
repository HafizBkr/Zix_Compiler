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
