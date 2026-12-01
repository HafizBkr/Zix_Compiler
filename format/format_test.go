package format

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Chaque exemple du dépôt : formatage accepté (mêmes jetons) et idempotent.
func TestFormatExamples(t *testing.T) {
	files, _ := filepath.Glob("../examples/*.zix")
	more, _ := filepath.Glob("../selfhost/*.zix")
	for _, f := range append(files, more...) {
		src, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		out, err := Format(string(src))
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		again, err := Format(out)
		if err != nil || again != out {
			t.Fatalf("%s: formatage non idempotent", f)
		}
	}
}

func TestFormatKeeps(t *testing.T) {
	src := "// en-tête\nvar   x=1;   // commentaire aligné\nfunc f( a int )int{\n  if a>0&&a<9 { return -a }\n  return a\n}\nprint(f\"x = {x + 1}\", match(\"a\", \"a\"))\nenum E { A(v int), B }\nmatch A(1) {\n A(v) => print(v),\n _ => print(0)\n}\nx += 2\nvar p = P{x: 1, y: 2}\n"
	want := "// en-tête\nvar x = 1;   // commentaire aligné\nfunc f(a int) int {\n    if a > 0 && a < 9 { return -a }\n    return a\n}\nprint(f\"x = {x + 1}\", match(\"a\", \"a\"))\nenum E { A(v int), B }\nmatch A(1) {\n    A(v) => print(v),\n    _ => print(0)\n}\nx += 2\nvar p = P{x: 1, y: 2}\n"
	got, err := Format(src)
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("formatage inattendu :\n%s\n--- attendu ---\n%s", got, strings.TrimSpace(want))
	}
}
