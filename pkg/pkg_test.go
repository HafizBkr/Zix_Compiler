package pkg

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseMod(t *testing.T) {
	src := "# deps\nmathx https://github.com/u/mathx.git\n\n// c\nstr git@host:u/str\n"
	deps, err := ParseMod(strings.NewReader(src))
	if err != nil {
		t.Fatal(err)
	}
	if len(deps) != 2 || deps[0] != (Dep{"mathx", "https://github.com/u/mathx.git"}) || deps[1].Name != "str" {
		t.Fatalf("got %v", deps)
	}
	if got := FormatMod(deps); !strings.HasPrefix(got, "mathx https://") {
		t.Fatalf("format: %q", got)
	}
	if _, err := ParseMod(strings.NewReader("bad\n")); err == nil {
		t.Fatal("expected error")
	}
	deps = AddDep(deps, Dep{"mathx", "u2"})
	if len(deps) != 2 || deps[0].URL != "u2" {
		t.Fatalf("AddDep: %v", deps)
	}
}

func TestNameFromURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://github.com/u/mathx.git": "mathx",
		"https://github.com/u/mathx/":    "mathx",
		"git@github.com:u/strx.git":      "strx",
		"strx":                           "strx",
	} {
		if got := NameFromURL(in); got != want {
			t.Errorf("%s: got %q want %q", in, got, want)
		}
	}
}

func TestResolve(t *testing.T) {
	root := t.TempDir()
	t.Setenv("ZIX_PATH", root)
	dir := filepath.Join(root, "pkg", "mathx")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.zix"), []byte("func sq(x int) int { return x * x; }\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := Resolve("mathx")
	if err != nil || p != filepath.Join(dir, "main.zix") {
		t.Fatalf("got %q, %v", p, err)
	}
	if _, err := Resolve("nope"); err == nil || !strings.Contains(err.Error(), "package nope not installed") {
		t.Fatalf("got %v", err)
	}
	if !IsPackageImport("mathx") || IsPackageImport("a/b.zix") {
		t.Fatal("IsPackageImport")
	}
}
