package lsp

import (
	"bytes"
	"fmt"
	"strings"
	"testing"
)

func TestDiagnosticsClean(t *testing.T) {
	if d := Diagnostics("var x = 1;\nprint(x);\n"); len(d) != 0 {
		t.Fatalf("unexpected: %+v", d)
	}
}

func TestDiagnosticsSyntax(t *testing.T) {
	d := Diagnostics("var a = 1;\nvar b = ;\n")
	if len(d) != 1 {
		t.Fatalf("want 1 diag, got %+v", d)
	}
	if d[0].Range.Start.Line != 1 {
		t.Errorf("line = %d, want 1", d[0].Range.Start.Line)
	}
	if strings.HasPrefix(d[0].Message, "line ") {
		t.Errorf("prefix not stripped: %q", d[0].Message)
	}
}

func TestDiagnosticsOwnership(t *testing.T) {
	d := Diagnostics("var s = \"a\";\nvar t = s;\nprint(s);\n")
	if len(d) == 0 {
		t.Fatal("expected ownership error")
	}
	if d[0].Range.Start.Line != 2 {
		t.Errorf("line = %d, want 2", d[0].Range.Start.Line)
	}
}

func TestDiagnosticsChecker(t *testing.T) {
	d := Diagnostics("var a = 1;\nprint(zzz);\n")
	if len(d) == 0 {
		t.Fatal("expected undefined error")
	}
	if d[0].Range.Start.Line != 1 {
		t.Errorf("checker error should be on line 2 (index 1), got %d", d[0].Range.Start.Line)
	}
	if strings.HasPrefix(d[0].Message, "line ") {
		t.Errorf("line prefix should be stripped: %q", d[0].Message)
	}
	// avec un import, les « undefined » sont ignorés
	if d := Diagnostics("import \"x.zix\";\nprint(zzz);\n"); len(d) != 0 {
		t.Fatalf("undefined should be skipped with import: %+v", d)
	}
}

func TestCompletions(t *testing.T) {
	items := Completions("func foo() {}\nvar bar = 1;\nstruct Pt { x }\nenum E { A }\n")
	got := map[string]bool{}
	for _, it := range items {
		got[it.Label] = true
	}
	for _, w := range []string{"while", "ref", "print", "json_parse", "foo", "bar", "Pt", "E"} {
		if !got[w] {
			t.Errorf("missing %q", w)
		}
	}
}

func frame(s string) string { return fmt.Sprintf("Content-Length: %d\r\n\r\n%s", len(s), s) }

func TestServerLoop(t *testing.T) {
	in := frame(`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{}}`) +
		frame(`{"jsonrpc":"2.0","method":"textDocument/didOpen","params":{"textDocument":{"uri":"file:///a.zix","text":"var = ;"}}}`) +
		frame(`{"jsonrpc":"2.0","id":2,"method":"shutdown"}`) +
		frame(`{"jsonrpc":"2.0","method":"exit"}`)
	var out bytes.Buffer
	if code := NewServer(strings.NewReader(in), &out).Run(); code != 0 {
		t.Fatalf("exit code %d", code)
	}
	o := out.String()
	for _, w := range []string{"textDocumentSync", "publishDiagnostics", `"id":2`} {
		if !strings.Contains(o, w) {
			t.Errorf("output missing %q", w)
		}
	}
}
