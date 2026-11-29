package lexer

import (
	"testing"

	"hafizbkrcompiler/token"
)

func TestNextToken(t *testing.T) {
	input := `var x = 5 + 10;
// commentaire
func add(a, b) { return a <= b; }
print("hi");`

	want := []struct {
		typ token.Type
		lit string
	}{
		{token.VAR, "var"},
		{token.IDENT, "x"},
		{token.ASSIGN, "="},
		{token.INT, "5"},
		{token.PLUS, "+"},
		{token.INT, "10"},
		{token.SEMICOLON, ";"},
		{token.FUNC, "func"},
		{token.IDENT, "add"},
		{token.LPAREN, "("},
		{token.IDENT, "a"},
		{token.COMMA, ","},
		{token.IDENT, "b"},
		{token.RPAREN, ")"},
		{token.LBRACE, "{"},
		{token.RETURN, "return"},
		{token.IDENT, "a"},
		{token.LE, "<="},
		{token.IDENT, "b"},
		{token.SEMICOLON, ";"},
		{token.RBRACE, "}"},
		{token.IDENT, "print"},
		{token.LPAREN, "("},
		{token.STRING, "hi"},
		{token.RPAREN, ")"},
		{token.SEMICOLON, ";"},
		{token.EOF, ""},
	}

	l := New(input)
	for i, w := range want {
		tok := l.Next()
		if tok.Type != w.typ || tok.Literal != w.lit {
			t.Fatalf("token[%d] attendu {%s %q}, obtenu {%s %q}", i, w.typ, w.lit, tok.Type, tok.Literal)
		}
	}
}
