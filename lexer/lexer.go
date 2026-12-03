package lexer

import (
	"hafizbkrcompiler/token"
)

// Lexer transforme un source Zix en une suite de tokens.
//
// Le source complet est chargé en mémoire sous forme de runes : cela rend le
// peek trivial et évite les bugs de restauration d'état d'un bufio.Reader.
type Lexer struct {
	input   []rune
	pos     int // position du caractère courant (ch)
	readPos int // position du prochain caractère à lire
	ch      rune
	line    int
	col     int
	queue   []token.Token // jetons déjà produits (chaîne formatée f"…")
	err     string        // première erreur lexicale (chaîne non fermée)
}

// New crée un lexer à partir du texte source.
func New(input string) *Lexer {
	l := &Lexer{input: []rune(input), line: 1, col: 0}
	l.readChar()
	// Ligne shebang (#!/usr/bin/env zix) : ignorée, pour les scripts exécutables.
	if l.ch == '#' && l.peekChar() == '!' {
		for l.ch != '\n' && l.ch != 0 {
			l.readChar()
		}
	}
	return l
}

// readChar avance d'un caractère ; ch vaut 0 à la fin de l'entrée.
func (l *Lexer) readChar() {
	if l.readPos >= len(l.input) {
		l.ch = 0
	} else {
		l.ch = l.input[l.readPos]
	}
	l.pos = l.readPos
	l.readPos++
	if l.ch == '\n' {
		l.line++
		l.col = 0
	} else {
		l.col++
	}
}

// peekChar regarde le prochain caractère sans avancer.
func (l *Lexer) peekChar() rune {
	if l.readPos >= len(l.input) {
		return 0
	}
	return l.input[l.readPos]
}

func (l *Lexer) pos2() token.Position {
	return token.Position{Line: l.line, Column: l.col}
}

// Next renvoie le prochain token du source.
func (l *Lexer) Next() token.Token {
	if len(l.queue) > 0 {
		t := l.queue[0]
		l.queue = l.queue[1:]
		return t
	}
	l.skipWhitespaceAndComments()

	pos := l.pos2()
	tok := func(t token.Type, lit string) token.Token {
		return token.Token{Type: t, Literal: lit, Pos: pos}
	}

	switch l.ch {
	case 0:
		return tok(token.EOF, "")
	case '=':
		if l.peekChar() == '=' {
			l.readChar()
			l.readChar()
			return tok(token.EQ, "==")
		}
		l.readChar()
		return tok(token.ASSIGN, "=")
	case '!':
		if l.peekChar() == '=' {
			l.readChar()
			l.readChar()
			return tok(token.NEQ, "!=")
		}
		l.readChar()
		return tok(token.BANG, "!")
	case '<':
		if l.peekChar() == '=' {
			l.readChar()
			l.readChar()
			return tok(token.LE, "<=")
		}
		l.readChar()
		return tok(token.LT, "<")
	case '>':
		if l.peekChar() == '=' {
			l.readChar()
			l.readChar()
			return tok(token.GE, ">=")
		}
		l.readChar()
		return tok(token.GT, ">")
	case '+', '-', '*', '/', '%':
		c := l.ch
		if l.peekChar() == '=' { // +=, -=, *=, /=, %=
			l.readChar()
			l.readChar()
			return tok(compoundTok[c], string(c)+"=")
		}
		if (c == '+' || c == '-') && l.peekChar() == c { // ++, --
			l.readChar()
			l.readChar()
			if c == '+' {
				return tok(token.INC, "++")
			}
			return tok(token.DEC, "--")
		}
		l.readChar()
		return tok(simpleTok[c], string(c))
	case '(':
		l.readChar()
		return tok(token.LPAREN, "(")
	case ')':
		l.readChar()
		return tok(token.RPAREN, ")")
	case '{':
		l.readChar()
		return tok(token.LBRACE, "{")
	case '}':
		l.readChar()
		return tok(token.RBRACE, "}")
	case '[':
		l.readChar()
		return tok(token.LBRACKET, "[")
	case ']':
		l.readChar()
		return tok(token.RBRACKET, "]")
	case ',':
		l.readChar()
		return tok(token.COMMA, ",")
	case ':':
		l.readChar()
		return tok(token.COLON, ":")
	case '.':
		l.readChar()
		return tok(token.DOT, ".")
	case '&':
		if l.peekChar() == '&' {
			l.readChar()
			l.readChar()
			return tok(token.AND, "&&")
		}
	case '|':
		if l.peekChar() == '|' {
			l.readChar()
			l.readChar()
			return tok(token.OR, "||")
		}
	case ';':
		l.readChar()
		return tok(token.SEMICOLON, ";")
	case '"':
		return token.Token{Type: token.STRING, Literal: l.readString(), Pos: pos}
	}

	if isLetter(l.ch) {
		lit := l.readIdentifier()
		if lit == "f" && l.ch == '"' { // chaîne formatée f"… {expr} …"
			l.queue = l.fstring(pos)
			return l.Next()
		}
		return token.Token{Type: token.LookupIdent(lit), Literal: lit, Pos: pos}
	}
	if isDigit(l.ch) {
		lit, isFloat := l.readNumber()
		if isFloat {
			return token.Token{Type: token.FLOAT, Literal: lit, Pos: pos}
		}
		return token.Token{Type: token.INT, Literal: lit, Pos: pos}
	}

	ch := l.ch
	l.readChar()
	return tok(token.ILLEGAL, string(ch))
}

func (l *Lexer) skipWhitespaceAndComments() {
	for {
		switch {
		case l.ch == ' ' || l.ch == '\t' || l.ch == '\n' || l.ch == '\r':
			l.readChar()
		case l.ch == '/' && l.peekChar() == '/':
			for l.ch != '\n' && l.ch != 0 {
				l.readChar()
			}
		case l.ch == '/' && l.peekChar() == '*': // commentaire /* … */ (non imbriqué)
			line := l.line
			l.readChar()
			l.readChar()
			for l.ch != 0 && !(l.ch == '*' && l.peekChar() == '/') {
				l.readChar()
			}
			if l.ch == 0 {
				if l.err == "" {
					l.err = "line " + itoa(line) + ": unterminated comment"
				}
				return
			}
			l.readChar()
			l.readChar()
		default:
			return
		}
	}
}

func (l *Lexer) readIdentifier() string {
	start := l.pos
	for isLetter(l.ch) || isDigit(l.ch) {
		l.readChar()
	}
	return string(l.input[start:l.pos])
}

// readNumber lit un entier ou un flottant (123, 3.14, 1e20, 2.5e-3) ; renvoie
// le littéral et s'il est flottant (partie décimale ou exposant).
func (l *Lexer) readNumber() (string, bool) {
	start := l.pos
	for isDigit(l.ch) {
		l.readChar()
	}
	isFloat := false
	if l.ch == '.' && isDigit(l.peekChar()) {
		isFloat = true
		l.readChar() // consomme le point
		for isDigit(l.ch) {
			l.readChar()
		}
	}
	if l.ch == 'e' || l.ch == 'E' { // exposant : e, E, suivi de [+-] et de chiffres
		next := l.peekChar()
		if isDigit(next) || ((next == '+' || next == '-') && l.readPos+1 < len(l.input) && isDigit(l.input[l.readPos+1])) {
			isFloat = true
			l.readChar()
			if l.ch == '+' || l.ch == '-' {
				l.readChar()
			}
			for isDigit(l.ch) {
				l.readChar()
			}
		}
	}
	return string(l.input[start:l.pos]), isFloat
}

// Err : première erreur lexicale (« line N: unterminated string », N étant la
// ligne où la chaîne s'ouvre), vide sinon.
func (l *Lexer) Err() string { return l.err }

// unterminated note une chaîne ouverte à la ligne line et jamais fermée.
func (l *Lexer) unterminated(line int) {
	if l.ch == 0 && l.err == "" {
		l.err = "line " + itoa(line) + ": unterminated string"
	}
}

func itoa(n int) string {
	if n < 10 {
		return string(rune('0' + n))
	}
	return itoa(n/10) + string(rune('0'+n%10))
}

// CheckSource lit tout le source et renvoie sa première erreur lexicale ("" si
// aucune). Une chaîne non fermée avale la fin du fichier : le parseur la
// signale avant toute autre erreur (comme zix.zix, qui lit tout le fichier
// d'abord).
func CheckSource(src string) string {
	l := New(src)
	for t := l.Next(); t.Type != token.EOF; t = l.Next() {
	}
	return l.err
}

// readString lit le contenu entre guillemets, en gérant les séquences
// d'échappement (\" \n \t \r \\).
func (l *Lexer) readString() string {
	line := l.line
	l.readChar() // consomme le guillemet ouvrant
	var sb []rune
	for l.ch != '"' && l.ch != 0 {
		if l.ch == '\\' {
			l.readChar()
			switch l.ch {
			case 'n':
				sb = append(sb, '\n')
			case 't':
				sb = append(sb, '\t')
			case 'r':
				sb = append(sb, '\r')
			case '"':
				sb = append(sb, '"')
			case '\\':
				sb = append(sb, '\\')
			default:
				sb = append(sb, l.ch) // échappement inconnu : caractère littéral
			}
			l.readChar()
			continue
		}
		sb = append(sb, l.ch)
		l.readChar()
	}
	l.unterminated(line)
	l.readChar() // consomme le guillemet fermant (ou EOF)
	return string(sb)
}

// Source renvoie le texte analysé (pour un pré-balayage).
func (l *Lexer) Source() string { return string(l.input) }

// Push remet des jetons en tête : ils seront rendus avant la suite du source
// (code généré par le parseur, ex. enums à données).
func (l *Lexer) Push(toks []token.Token) {
	l.queue = append(append([]token.Token{}, toks...), l.queue...)
}

// fstring lit f"…" (l.ch sur le guillemet) et renvoie les jetons de
// ("texte" + str(expr) + "texte" …) : f"Bonjour {nom} !" devient
// ("Bonjour " + str(nom) + " !"). {{ et }} donnent des accolades ; une
// accolade sans fermeture reste du texte. Une expression ne contient pas de
// guillemet (la chaîne s'arrête au premier " non échappé, comme en Python
// avant 3.12). Ses jetons prennent la ligne de la chaîne.
func (l *Lexer) fstring(pos token.Position) []token.Token {
	line := l.line
	l.readChar() // guillemet ouvrant
	var src []rune
	for l.ch != '"' && l.ch != 0 { // contenu brut, jusqu'au guillemet non échappé
		if l.ch == '\\' {
			src = append(src, l.ch)
			l.readChar()
			if l.ch == 0 {
				break
			}
		}
		src = append(src, l.ch)
		l.readChar()
	}
	l.unterminated(line)
	l.readChar() // guillemet fermant
	return FStringTokens(string(src), pos)
}

// FStringTokens découpe le contenu d'une chaîne formatée en jetons.
func FStringTokens(src string, pos token.Position) []token.Token {
	rs := []rune(src)
	mk := func(t token.Type, lit string) token.Token { return token.Token{Type: t, Literal: lit, Pos: pos} }
	toks := []token.Token{mk(token.LPAREN, "(")}
	var lit []rune
	first := true
	flush := func(force bool) {
		if len(lit) == 0 && !force {
			return
		}
		if !first {
			toks = append(toks, mk(token.PLUS, "+"))
		}
		toks = append(toks, mk(token.STRING, unescape(lit)))
		first = false
		lit = lit[:0]
	}
	for i := 0; i < len(rs); i++ {
		c := rs[i]
		if c == '\\' && i+1 < len(rs) {
			lit = append(lit, c, rs[i+1])
			i++
			continue
		}
		if (c == '{' || c == '}') && i+1 < len(rs) && rs[i+1] == c {
			lit = append(lit, c)
			i++
			continue
		}
		if c == '{' {
			j, depth := i, 0
			for ; j < len(rs); j++ {
				if rs[j] == '{' {
					depth++
				} else if rs[j] == '}' {
					depth--
					if depth == 0 {
						break
					}
				}
			}
			expr := ""
			if j < len(rs) {
				expr = string(rs[i+1 : j])
			}
			if j >= len(rs) || isBlank(expr) { // pas d'expression : texte
				lit = append(lit, c)
				continue
			}
			flush(first)
			toks = append(toks, mk(token.PLUS, "+"), mk(token.IDENT, "str"), mk(token.LPAREN, "("))
			sub := New(expr)
			for t := sub.Next(); t.Type != token.EOF; t = sub.Next() {
				t.Pos = token.Position{Line: pos.Line + t.Pos.Line - 1, Column: pos.Column}
				toks = append(toks, t)
			}
			toks = append(toks, mk(token.RPAREN, ")"))
			i = j
			continue
		}
		lit = append(lit, c)
	}
	flush(first)
	return append(toks, mk(token.RPAREN, ")"))
}

func isBlank(s string) bool {
	for _, c := range s {
		if c != ' ' && c != '\t' && c != '\n' && c != '\r' {
			return false
		}
	}
	return true
}

// unescape applique les échappements d'une chaîne (\n \t \r, sinon le caractère).
func unescape(rs []rune) string {
	var out []rune
	for i := 0; i < len(rs); i++ {
		if rs[i] == '\\' && i+1 < len(rs) {
			i++
			switch rs[i] {
			case 'n':
				out = append(out, '\n')
			case 't':
				out = append(out, '\t')
			case 'r':
				out = append(out, '\r')
			default:
				out = append(out, rs[i])
			}
			continue
		}
		out = append(out, rs[i])
	}
	return string(out)
}

func isLetter(ch rune) bool {
	return ch == '_' || (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z')
}

func isDigit(ch rune) bool {
	return ch >= '0' && ch <= '9'
}

var simpleTok = map[rune]token.Type{'+': token.PLUS, '-': token.MINUS, '*': token.STAR, '/': token.SLASH, '%': token.PERCENT}
var compoundTok = map[rune]token.Type{'+': token.PLUS_ASSIGN, '-': token.MINUS_ASSIGN, '*': token.STAR_ASSIGN,
	'/': token.SLASH_ASSIGN, '%': token.PERCENT_ASSIGN}
