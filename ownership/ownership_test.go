package ownership

import (
	"strings"
	"testing"

	"hafizbkrcompiler/lexer"
	"hafizbkrcompiler/parser"
)

// check analyse une source et renvoie les erreurs d'ownership.
func check(t *testing.T, src string) []string {
	t.Helper()
	p := parser.New(lexer.New(src))
	prog := p.ParseProgram()
	if errs := p.Errors(); len(errs) > 0 {
		t.Fatalf("erreurs de parsing inattendues: %v", errs)
	}
	c := New()
	c.Check(prog)
	return c.Errors()
}

func wantOK(t *testing.T, src string) {
	t.Helper()
	if errs := check(t, src); len(errs) > 0 {
		t.Errorf("programme attendu valide, erreurs: %v\nsource:\n%s", errs, src)
	}
}

func wantError(t *testing.T, src, substr string) {
	t.Helper()
	errs := check(t, src)
	if len(errs) == 0 {
		t.Errorf("erreur attendue (%q) mais aucune\nsource:\n%s", substr, src)
		return
	}
	for _, e := range errs {
		if strings.Contains(e, substr) {
			return
		}
	}
	t.Errorf("erreur contenant %q attendue, obtenu: %v", substr, errs)
}

func TestCopyTypesNeverMove(t *testing.T) {
	wantOK(t, `
		var a = 5;
		var b = a;   // int = Copy, pas de déplacement
		print(a);
		print(b);
	`)
}

func TestMoveInvalidatesSource(t *testing.T) {
	wantError(t, `
		var s = "buf";
		var t = s;   // déplacement
		print(s);    // usage après déplacement
	`, "after it was moved")
}

func TestMoveTargetIsUsable(t *testing.T) {
	wantOK(t, `
		var s = "buf";
		var t = s;
		print(t);   // t est le nouveau propriétaire : OK
	`)
}

func TestReassignRevives(t *testing.T) {
	wantOK(t, `
		var s = "buf";
		var t = s;   // s déplacé
		s = "neuf";  // s réactivé
		print(s);    // OK
	`)
}

func TestMoveIntoUserFunction(t *testing.T) {
	wantError(t, `
		func consume(x string) { print(x); }
		var s = "buf";
		consume(s);   // s déplacé dans la fonction
		print(s);     // erreur
	`, "after it was moved")
}

func TestPrintDoesNotMove(t *testing.T) {
	// print inspecte sans prendre la propriété : réutilisation permise.
	wantOK(t, `
		var s = "buf";
		print(s);
		print(s);
	`)
}

func TestMovedInOneBranchIsMovedAfter(t *testing.T) {
	wantError(t, `
		var s = "buf";
		var flag = 1;
		if flag > 0 {
			var t = s;   // déplacé seulement dans cette branche
		}
		print(s);        // conservateur : considéré déplacé
	`, "after it was moved")
}

func TestArrayElementsAreMoved(t *testing.T) {
	wantError(t, `
		var s = "buf";
		var arr = [s];   // s déplacé dans le tableau
		print(s);
	`, "after it was moved")
}

func TestBorrowDoesNotMove(t *testing.T) {
	wantOK(t, `
		func lire(s ref string) { print(s); }
		var s = "buf";
		lire(ref s);
		print(s);   // s nous appartient toujours
	`)
}

func TestWriteThroughSharedRefRejected(t *testing.T) {
	wantError(t, `
		func casser(s ref string) { s = "autre"; }
	`, "non-mutable reference")
}

func TestMutRefWritable(t *testing.T) {
	wantOK(t, `
		func incr(n ref mut int) { n = n + 1; }
		var x = 0;
		incr(ref mut x);
	`)
}

func TestMutableBorrowRequiresMut(t *testing.T) {
	wantError(t, `
		func incr(n ref mut int) { n = n + 1; }
		var x = 0;
		incr(ref x);   // devrait être 'ref mut x'
	`, "mutable reference")
}

func TestExclusiveMutableBorrow(t *testing.T) {
	wantError(t, `
		func deux(a ref mut int, b ref mut int) { a = 1; }
		var x = 0;
		deux(ref mut x, ref mut x);   // deux emprunts mutables simultanés
	`, "conflicts")
}

func TestMoveInLoopIsRejected(t *testing.T) {
	wantError(t, `
		var s = "x";
		var i = 0;
		while i < 3 {
			var t = s;   // déplace une variable extérieure dans la boucle
			i = i + 1;
		}
	`, "moved inside a loop")
}

func TestLocalMoveInLoopIsOK(t *testing.T) {
	// Déplacer une variable déclarée DANS la boucle est permis (fraîche à chaque tour).
	wantOK(t, `
		var i = 0;
		while i < 3 {
			var a = "x";
			var b = a;    // a et b sont locaux à l'itération
			i = i + 1;
		}
	`)
}

func TestBorrowOfMovedIsRejected(t *testing.T) {
	wantError(t, `
		func lire(s ref string) { print(s); }
		var s = "buf";
		var t = s;        // s déplacé
		lire(ref s);      // emprunt d'une variable déplacée
	`, "after it was moved")
}

// Les branches d'un switch sont exclusives : un move dans un case n'invalide
// pas la variable dans un autre case ; mais après le switch elle est déplacée.
func TestSwitchBranchesAreExclusive(t *testing.T) {
	ok := `
		func use(a) { return 0; }
		var av = [1, 2];
		var k = 1;
		switch k {
			case 1 { use(av); }
			case 2 { use(av); }
		}
	`
	if errs := check(t, ok); len(errs) != 0 {
		t.Fatalf("faux positif : %v", errs)
	}
	bad := ok + "\nprint(av);"
	if errs := check(t, bad); len(errs) == 0 {
		t.Fatal("usage après move dans une branche non détecté")
	}
}

// Retour anticipé : les moves d'une branche qui se termine par `return` ne
// sont pas visibles après le if / switch (la fonction est déjà sortie).
func TestEarlyReturnBranchDoesNotLeakMoves(t *testing.T) {
	wantOK(t, `
		func choisir(s string, c bool) string {
			if c { return s; }
			return s;
		}
		func trier(s string, k int) string {
			switch k {
				case 1 { return s; }
				default { print("autre"); }
			}
			return s;
		}
	`)
	// Sans return, le move se voit toujours après le if.
	wantError(t, `
		func prend(v string) { print(v); }
		var s = "x";
		var c = true;
		if c { prend(s); }
		print(s);
	`, "use of 's' after it was moved")
	// break n'est PAS un retour : on sort de la boucle avec s déplacée.
	wantError(t, `
		func prend(v string) { print(v); }
		var s = "x";
		while true {
			if true { prend(s); break; }
		}
		print(s);
	`, "moved inside a loop")
}
