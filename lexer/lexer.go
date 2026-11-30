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

// readNumber lit un entier ou un flottant (123 ou 3.14) ; renvoie le littéral et
// s'il comporte une partie décimale.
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
	return string(l.input[start:l.pos]), isFloat
}

// readString lit le contenu entre guillemets, en gérant les séquences
// d'échappement (\" \n \t \r \\).
func (l *Lexer) readString() string {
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
	l.readChar() // consomme le guillemet fermant (ou EOF)
	return string(sb)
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
