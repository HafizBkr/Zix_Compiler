package interp

import (
	"testing"

	"hafizbkrcompiler/lexer"
	"hafizbkrcompiler/parser"
)

// run exécute une source Zix et renvoie la sortie capturée de print.
func run(t *testing.T, src string) string {
	t.Helper()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("erreurs de parsing: %v", errs)
	}
	m := New()
	m.Run(prog)
	return m.Output()
}

func TestArithmeticPrecedence(t *testing.T) {
	got := run(t, `print(3 + 5 * 2 - 8 / 4);`) // 3 + 10 - 2 = 11
	if got != "11\n" {
		t.Errorf("attendu \"11\\n\", obtenu %q", got)
	}
}

func TestVariablesAndFunctions(t *testing.T) {
	src := `
		var a = 12;
		var b = 11;
		func add(x int, y int) int { return x + y; }
		print(add(a, b));
	`
	if got := run(t, src); got != "23\n" {
		t.Errorf("attendu \"23\\n\", obtenu %q", got)
	}
}

func TestRecursion(t *testing.T) {
	src := `
		func fib(n int) int {
			if n < 2 { return n; }
			return fib(n - 1) + fib(n - 2);
		}
		print(fib(10));
	`
	if got := run(t, src); got != "55\n" {
		t.Errorf("attendu \"55\\n\", obtenu %q", got)
	}
}

func TestIfElseAndStrings(t *testing.T) {
	src := `
		var n = 5;
		if n > 3 { print("grand"); } else { print("petit"); }
		print("a" + "b");
	`
	want := "grand\nab\n"
	if got := run(t, src); got != want {
		t.Errorf("attendu %q, obtenu %q", want, got)
	}
}

func TestMutableBorrowMutatesCaller(t *testing.T) {
	src := `
		func incr(n ref mut int) { n = n + 1; }
		var x = 10;
		incr(ref mut x);
		incr(ref mut x);
		print(x);
	`
	if got := run(t, src); got != "12\n" {
		t.Errorf("attendu \"12\\n\", obtenu %q", got)
	}
}

func TestSharedBorrowReads(t *testing.T) {
	src := `
		func montre(s ref string) { print(s); }
		var nom = "Zix";
		montre(ref nom);
		print(nom);
	`
	want := "Zix\nZix\n"
	if got := run(t, src); got != want {
		t.Errorf("attendu %q, obtenu %q", want, got)
	}
}

// runDrops exécute une source avec la trace des drops activée.
func runDrops(t *testing.T, src string) string {
	t.Helper()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("erreurs de parsing: %v", errs)
	}
	m := New()
	m.TraceDrops = true
	m.Run(prog)
	return m.Output()
}

func TestDropOrderIsReverse(t *testing.T) {
	src := `
		var a = "A";
		var b = "B";
	`
	want := "[drop] b = B\n[drop] a = A\n"
	if got := runDrops(t, src); got != want {
		t.Errorf("attendu %q, obtenu %q", want, got)
	}
}

func TestMovedValueIsNotDropped(t *testing.T) {
	src := `
		var x = "data";
		var y = x;   // x déplacé dans y
	`
	// y est libéré, x ne l'est pas (déplacé).
	want := "[drop] y = data\n"
	if got := runDrops(t, src); got != want {
		t.Errorf("attendu %q, obtenu %q", want, got)
	}
}

func TestCopyTypesAreNotDropped(t *testing.T) {
	src := `
		var n = 42;
		var s = "ok";
	`
	// seul s (Move) est libéré ; n (int, Copy) ne l'est pas.
	want := "[drop] s = ok\n"
	if got := runDrops(t, src); got != want {
		t.Errorf("attendu %q, obtenu %q", want, got)
	}
}

func TestFunctionScopeDrops(t *testing.T) {
	src := `
		func f(p string) { var local = "L"; print(p); }
		f("arg");
	`
	// En sortant de f : local puis p (ordre inverse). "arg" est un littéral
	// dont le paramètre p devient propriétaire, donc libéré dans la fonction.
	want := "arg\n[drop] local = L\n[drop] p = arg\n"
	if got := runDrops(t, src); got != want {
		t.Errorf("attendu %q, obtenu %q", want, got)
	}
}

func TestWhileLoopSum(t *testing.T) {
	src := `
		var arr = [10, 20, 30, 40];
		var i = 0;
		var somme = 0;
		while i < len(arr) {
			somme = somme + arr[i];
			i = i + 1;
		}
		print(somme);
	`
	if got := run(t, src); got != "100\n" {
		t.Errorf("attendu \"100\\n\", obtenu %q", got)
	}
}

func TestPushBuildsArray(t *testing.T) {
	src := `
		var a = [];
		var n = 1;
		while n <= 3 {
			a = push(a, n * n);
			n = n + 1;
		}
		print(a);
	`
	if got := run(t, src); got != "[1, 4, 9]\n" {
		t.Errorf("attendu \"[1, 4, 9]\\n\", obtenu %q", got)
	}
}

func TestForOverArray(t *testing.T) {
	src := `
		var total = 0;
		for n in [10, 20, 30, 40] {
			total = total + n;
		}
		print(total);
	`
	if got := run(t, src); got != "100\n" {
		t.Errorf("attendu \"100\\n\", obtenu %q", got)
	}
}

func TestForOverString(t *testing.T) {
	src := `
		for c in "abc" {
			print(c);
		}
	`
	if got := run(t, src); got != "a\nb\nc\n" {
		t.Errorf("attendu \"a\\nb\\nc\\n\", obtenu %q", got)
	}
}

func TestStringIndexAndLen(t *testing.T) {
	src := `
		var mot = "Zix";
		print(len(mot), mot[0], mot[2]);
	`
	if got := run(t, src); got != "3 Z x\n" {
		t.Errorf("attendu \"3 Z x\\n\", obtenu %q", got)
	}
}

func TestIndexOutOfBounds(t *testing.T) {
	p := parser.New(lexer.New(`var a = [1, 2]; print(a[5]);`))
	prog := p.ParseProgram()
	m := New()
	if res := m.Run(prog); res.Type() != "ERROR" {
		t.Errorf("indice hors limites: erreur attendue, obtenu %s", res.Type())
	}
}

func TestStructConstructAccessMutate(t *testing.T) {
	src := `
		struct Token { kind, valeur }
		var t = Token { kind: "INT", valeur: "42" };
		print(t.kind, t.valeur);
		t.kind = "FLOAT";
		print(t.kind);
	`
	want := "INT 42\nFLOAT\n"
	if got := run(t, src); got != want {
		t.Errorf("attendu %q, obtenu %q", want, got)
	}
}

func TestStructInArrayWithFor(t *testing.T) {
	src := `
		struct Pair { a, b }
		var liste = [ Pair { a: 1, b: 2 }, Pair { a: 3, b: 4 } ];
		var somme = 0;
		for p in liste {
			somme = somme + p.a + p.b;
		}
		print(somme);
	`
	if got := run(t, src); got != "10\n" {
		t.Errorf("attendu \"10\\n\", obtenu %q", got)
	}
}

func TestStructWholeInspect(t *testing.T) {
	src := `
		struct Point { x, y }
		print(Point { x: 3, y: 7 });
	`
	if got := run(t, src); got != "Point{x: 3, y: 7}\n" {
		t.Errorf("attendu \"Point{x: 3, y: 7}\\n\", obtenu %q", got)
	}
}

func TestSlice(t *testing.T) {
	src := `
		print(slice("compilateur", 0, 4));
		print(slice([10, 20, 30, 40], 1, 3));
	`
	if got := run(t, src); got != "comp\n[20, 30]\n" {
		t.Errorf("obtenu %q", got)
	}
}

func TestStringComparison(t *testing.T) {
	src := `
		var c = "7";
		print(c >= "0", c <= "9", "a" < "b");
	`
	if got := run(t, src); got != "true true true\n" {
		t.Errorf("obtenu %q", got)
	}
}

func TestMaps(t *testing.T) {
	src := `
		var m = map();
		put(m, "var", "VAR");
		put(m, "func", "FUNC");
		print(get(m, "var"), has(m, "var"), has(m, "x"), len(m));
	`
	if got := run(t, src); got != "VAR true false 2\n" {
		t.Errorf("obtenu %q", got)
	}
}

func TestEnum(t *testing.T) {
	src := `
		enum Kind { INT, PLUS }
		var k = Kind.PLUS;
		print(k, k == Kind.PLUS, k == Kind.INT);
	`
	if got := run(t, src); got != "PLUS true false\n" {
		t.Errorf("obtenu %q", got)
	}
}

func TestLogicalOperators(t *testing.T) {
	src := `
		print(true && true, true && false, false || true, false || false);
		print(1 < 2 && 2 < 3);
	`
	if got := run(t, src); got != "true false true false\ntrue\n" {
		t.Errorf("obtenu %q", got)
	}
}

func TestLogicalShortCircuit(t *testing.T) {
	// La division par zéro à droite ne doit PAS être évaluée (court-circuit).
	src := `
		var x = 0;
		if x != 0 && 10 / x > 1 {
			print("jamais");
		} else {
			print("ok");
		}
	`
	if got := run(t, src); got != "ok\n" {
		t.Errorf("obtenu %q", got)
	}
}

func TestBreakAndContinue(t *testing.T) {
	src := `
		var i = 0;
		while i < 10 {
			i = i + 1;
			if i == 3 { continue; }
			if i == 6 { break; }
			print(i);
		}
	`
	if got := run(t, src); got != "1\n2\n4\n5\n" {
		t.Errorf("obtenu %q", got)
	}
}

func TestBreakInForLoop(t *testing.T) {
	src := `
		var total = 0;
		for n in [1, 2, 3, 4, 5] {
			if n == 4 { break; }
			total = total + n;
		}
		print(total);
	`
	if got := run(t, src); got != "6\n" { // 1+2+3
		t.Errorf("obtenu %q", got)
	}
}

func TestModulo(t *testing.T) {
	if got := run(t, `print(17 % 5, 10 % 2);`); got != "2 0\n" {
		t.Errorf("obtenu %q", got)
	}
}

func TestStdlibBuiltins(t *testing.T) {
	src := `
		print(upper("abc"), lower("XYZ"), trim("  hi  "));
		print(str(42), int("100") + 1);
		print(join(split("a,b,c", ","), "-"));
		print(contains("hello", "ell"), replace("aaa", "a", "b"));
	`
	want := "ABC xyz hi\n42 101\na-b-c\ntrue bbb\n"
	if got := run(t, src); got != want {
		t.Errorf("attendu %q, obtenu %q", want, got)
	}
}

func TestNumberCollectionBuiltins(t *testing.T) {
	src := `
		print(abs(-7), min(3,1,2), max(3,1,2), repeat("x", 3));
		print(range(4), reverse([1,2,3]));
		print(sort([3,1,2]), ord("A"), chr(97));
	`
	want := "7 1 3 xxx\n[0, 1, 2, 3] [3, 2, 1]\n[1, 2, 3] 65 a\n"
	if got := run(t, src); got != want {
		t.Errorf("attendu %q, obtenu %q", want, got)
	}
}

func TestFloats(t *testing.T) {
	src := `
		var pi = 3.14;
		print(pi * 2.0);
		print(7 / 2, 7.0 / 2);
		print(3 + 1.5, int(3.9), float("2.5") + 1);
		print(2.5 > 2, 1.0 == 1);
	`
	want := "6.28\n3 3.5\n4.5 3 3.5\ntrue true\n"
	if got := run(t, src); got != want {
		t.Errorf("attendu %q, obtenu %q", want, got)
	}
}

func TestTryCatch(t *testing.T) {
	src := `
		try {
			var x = int("oops");
			print("unreachable");
		} catch e {
			print("caught:", e);
		}
		print("continued");
	`
	want := "caught: int: cannot convert \"oops\" to an integer\ncontinued\n"
	if got := run(t, src); got != want {
		t.Errorf("attendu %q, obtenu %q", want, got)
	}
}

// Régression : un tableau mixte donne une erreur rattrapable, pas une panique.
func TestSortMixedArrayIsCatchable(t *testing.T) {
	src := `
		try { print(sort([3, "a", 1.5])); } catch e { print("caught:", e); }
		try { print(sort(["b", 2])); } catch e { print("caught:", e); }
		print(sort([3, 1, 2]));
	`
	want := "caught: sort: array of integers or strings expected\n" +
		"caught: sort: array of integers or strings expected\n[1, 2, 3]\n"
	if got := run(t, src); got != want {
		t.Errorf("attendu %q, obtenu %q", want, got)
	}
}

// Régression : récursion trop profonde -> erreur rattrapable (et non le
// débordement fatal de la pile Go), à la même profondeur que la VM.
func TestDeepRecursionIsCatchable(t *testing.T) {
	src := `
		func prof(n int) int { if n == 0 { return 0; } return 1 + prof(n - 1); }
		try { print(prof(100000000)); } catch e { print("caught:", e); }
		print(prof(16382));
		try { print(prof(16383)); } catch e { print("caught:", e); }
	`
	want := "caught: stack overflow (too much recursion)\n16382\n" +
		"caught: stack overflow (too much recursion)\n"
	if got := run(t, src); got != want {
		t.Errorf("attendu %q, obtenu %q", want, got)
	}
}

// Régression (#6) : JSON sans perte sur les grands entiers, int(float) hors
// limites refusé.
func TestBigIntegers(t *testing.T) {
	src := `
		print(json_parse("[9223372036854775807, 12345678901234567890, 9007199254740993, 2.0]"));
		try { print(int(1000000000000000000000.0)); } catch e { print("caught:", e); }
		print(9223372036854775807 + 1);
	`
	want := "[9223372036854775807, 1.2345678901234567e+19, 9007199254740993, 2]\n" +
		"caught: int: 1e+21 is out of range\n-9223372036854775808\n"
	if got := run(t, src); got != want {
		t.Errorf("attendu %q, obtenu %q", want, got)
	}
}

func TestTryNoError(t *testing.T) {
	src := `
		try { print("ok"); } catch e { print("never"); }
	`
	if got := run(t, src); got != "ok\n" {
		t.Errorf("obtenu %q", got)
	}
}

func TestStdlibMathJSONFormat(t *testing.T) {
	src := `
		print(sqrt(9.0), floor(3.7), ceil(3.2), pow(2.0, 10.0));
		print(format("{}-{}-{}", 1, 2, 3));
		var d = json_parse("{\"a\": 1, \"b\": [2, 3]}");
		print(get(d, "a"), get(d, "b"));
		print(json_str([1, 2, 3]));
	`
	want := "3 3 4 1024\n1-2-3\n1 [2, 3]\n[1,2,3]\n"
	if got := run(t, src); got != want {
		t.Errorf("attendu %q, obtenu %q", want, got)
	}
}

func TestSwitch(t *testing.T) {
	src := `
		func name(n int) string {
			switch n {
				case 1, 2 { return "small"; }
				case 3 { return "three"; }
				default { return "big"; }
			}
			return "?";
		}
		print(name(1), name(2), name(3), name(9));
	`
	if got := run(t, src); got != "small small three big\n" {
		t.Errorf("obtenu %q", got)
	}
}

func TestStdlibRegex(t *testing.T) {
	src := `
		print(match("[0-9]+", "abc123"));
		print(find_all("[a-z]+", "a1bb2ccc"));
	`
	if got := run(t, src); got != "true\n[a, bb, ccc]\n" {
		t.Errorf("obtenu %q", got)
	}
}

func TestLambdas(t *testing.T) {
	src := `
		func apply(f, x) { return f(x); }
		var dbl = func(n int) int { return n * 2; };
		print(apply(dbl, 21), apply(func(n int) int { return n + 1; }, 10));
	`
	if got := run(t, src); got != "42 11\n" {
		t.Errorf("obtenu %q", got)
	}
}

func TestStringEscapes(t *testing.T) {
	if got := run(t, `print("a\tb", "quote: \"x\"");`); got != "a\tb quote: \"x\"\n" {
		t.Errorf("obtenu %q", got)
	}
}

func TestRuntimeError(t *testing.T) {
	p := parser.New(lexer.New(`print(1 / 0);`))
	prog := p.ParseProgram()
	m := New()
	res := m.Run(prog)
	if res.Type() != "ERROR" {
		t.Errorf("division par zéro: erreur attendue, obtenu %s", res.Type())
	}
}

// Régression : une closure créée dans un switch (ou un try) ne doit pas
// capturer une portée recyclée par le pool d'environnements.
func TestClosureInSwitchIsNotPooled(t *testing.T) {
	src := `
		func fabrique(k int) {
			switch k {
				case 1 { return func() int { return k * 100; }; }
			}
			try { if k == 2 { return func() int { return k; }; } } catch e { }
			return 0;
		}
		var f = fabrique(1);
		var g = fabrique(2);
		var autre = fabrique(7);
		print(f(), g());
	`
	if got := run(t, src); got != "100 2\n" {
		t.Errorf("obtenu %q", got)
	}
}

// La table de sauts du switch doit garder exactement la sémantique de ==.
func TestSwitchJumpTableSemantics(t *testing.T) {
	src := `
		func f(x) string {
			switch x {
				default { return "def"; }
				case 1, 2 { return "petit"; }
				case "a" { return "lettre"; }
				case 1 { return "jamais"; }
			}
			return "?";
		}
		print(f(1), f(2), f(1.0), f("a"), f("b"), f(9), f(true));
	`
	if got := run(t, src); got != "petit petit petit lettre def def def\n" {
		t.Errorf("obtenu %q", got)
	}
}

// push en O(1) amorti : les anciens tableaux ne doivent jamais être affectés.
func TestPushAliasingSafety(t *testing.T) {
	src := `
		func garde(x) { return x; }
		var a = garde([1, 2]);
		var b = push(a, 3);
		var c = push(a, 4);     // a re-poussé : ne doit pas écraser b
		var d = push(b, 5);
		a[0] = 9;               // écrire dans l'ancien ne touche pas b, c, d
		print(a, b, c, d);
		var big = [];
		var i = 0;
		while i < 100000 { big = push(big, i); i = i + 1; }
		print(len(big), big[99999]);
		// écrire dans le NOUVEAU tableau ne doit pas fuir dans l'ancien
		var p1 = push(push([1, 2], 3), 4);
		var p2 = push(p1, 5);
		var p3 = push(p2, 6);
		p3[0] = 70;             // préfixe partagé : détachement
		p2[4] = 50;             // case propre à p2 : visible de p3 ? non (p3 détaché)
		p3[5] = 60;             // case fraîche de p3 : gratuite
		print(p1, p2, p3);
	`
	want := "[9, 2] [1, 2, 3] [1, 2, 4] [1, 2, 3, 5]\n100000 99999\n" +
		"[1, 2, 3, 4] [1, 2, 3, 4, 50] [70, 2, 3, 4, 5, 60]\n"
	if got := run(t, src); got != want {
		t.Errorf("attendu %q, obtenu %q", want, got)
	}
}

// Cache en ligne des globales : il doit rester exact quand un nom est défini
// plus tard (masquage d'un builtin) et quand une locale masque la globale.
func TestGlobalLookupCache(t *testing.T) {
	src := `
		var x = 1;
		func lire() int { return x; }
		func ombre(x int) int { return x; }
		func f() int { return len("ab"); }
		print(lire(), ombre(5), f());
		x = 7;
		print(lire(), ombre(6));
		func len(s) int { return 99; }
		print(f());
	`
	if got := run(t, src); got != "1 5 2\n7 6\n99\n" {
		t.Errorf("obtenu %q", got)
	}
}

// Négation et abs sur les flottants (refusés jusqu'ici, au checker comme à
// l'exécution).
func TestNegativeFloats(t *testing.T) {
	if got := run(t, `var x = -2.5; print(x, -x * 2, abs(-1.5), abs(-3), -(4));`); got != "-2.5 5 1.5 3 -4\n" {
		t.Errorf("obtenu %q", got)
	}
}
