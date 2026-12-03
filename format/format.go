// Package format reformate un source Zix (zix -fmt) en travaillant sur le
// texte : les commentaires, les lignes et les constructions écrites (f"…",
// match, +=…) sont gardés ; seuls l'indentation (4 espaces par niveau) et les
// espaces dans une ligne sont normalisés. Le résultat doit donner exactement
// les mêmes jetons que l'original : sinon le source est rendu tel quel, avec
// une erreur.
package format

import (
	"fmt"
	"strings"
	"unicode"

	"hafizbkrcompiler/lexer"
	"hafizbkrcompiler/token"
)

type kind int

const (
	kNewline kind = iota
	kComment
	kString
	kNumber
	kWord
	kOp
	kOpen
	kClose
	kComma
	kSemi
	kColon
	kDot
)

type tok struct {
	k    kind
	text string
	pre  string // commentaire : espaces qui le précédaient (alignement gardé)
}

// keywords : mots-clés du lexer (true / false / null sont des valeurs).
var keywords = map[string]bool{}

func init() {
	for _, w := range []string{"var", "func", "return", "if", "else", "while", "for", "in", "struct",
		"enum", "import", "break", "continue", "try", "catch", "switch", "case", "default", "ref", "mut"} {
		if token.LookupIdent(w) != token.IDENT {
			keywords[w] = true
		}
	}
}

var twoChar = map[string]bool{"==": true, "!=": true, "<=": true, ">=": true, "&&": true, "||": true,
	"+=": true, "-=": true, "*=": true, "/=": true, "%=": true, "++": true, "--": true, "=>": true}

// scan découpe le source en jetons de mise en forme (retours à la ligne et
// commentaires compris).
func scan(src string) []tok {
	rs := []rune(src)
	var out []tok
	for i := 0; i < len(rs); {
		c := rs[i]
		switch {
		case c == '\n':
			out = append(out, tok{k: kNewline, text: "\n"})
			i++
		case c == ' ' || c == '\t' || c == '\r':
			i++
		case c == '/' && i+1 < len(rs) && rs[i+1] == '*': // /* … */ : gardé tel quel
			j := i + 2
			for j < len(rs) && !(rs[j] == '*' && j+1 < len(rs) && rs[j+1] == '/') {
				j++
			}
			j = min(j+2, len(rs))
			k := i
			for k > 0 && (rs[k-1] == ' ' || rs[k-1] == '\t') {
				k--
			}
			out = append(out, tok{k: kComment, text: string(rs[i:j]), pre: string(rs[k:i])})
			i = j
		case c == '/' && i+1 < len(rs) && rs[i+1] == '/':
			j := i
			for j < len(rs) && rs[j] != '\n' {
				j++
			}
			k := i
			for k > 0 && (rs[k-1] == ' ' || rs[k-1] == '\t') {
				k--
			}
			out = append(out, tok{k: kComment, text: strings.TrimRight(string(rs[i:j]), " \t\r"), pre: string(rs[k:i])})
			i = j
		case c == '"' || (c == 'f' && i+1 < len(rs) && rs[i+1] == '"' && (i == 0 || !isWord(rs[i-1]))):
			j := i
			if c == 'f' {
				j++
			}
			j++ // guillemet ouvrant
			for j < len(rs) && rs[j] != '"' {
				if rs[j] == '\\' && j+1 < len(rs) {
					j++
				}
				j++
			}
			if j < len(rs) {
				j++
			}
			out = append(out, tok{k: kString, text: string(rs[i:j])})
			i = j
		case unicode.IsDigit(c):
			j := i
			for j < len(rs) && (unicode.IsDigit(rs[j]) || (rs[j] == '.' && j+1 < len(rs) && unicode.IsDigit(rs[j+1]))) {
				j++
			}
			if j < len(rs) && (rs[j] == 'e' || rs[j] == 'E') { // exposant (comme le lexer)
				e := j + 1
				if e < len(rs) && (rs[e] == '+' || rs[e] == '-') {
					e++
				}
				if e < len(rs) && unicode.IsDigit(rs[e]) {
					for j = e; j < len(rs) && unicode.IsDigit(rs[j]); j++ {
					}
				}
			}
			out = append(out, tok{k: kNumber, text: string(rs[i:j])})
			i = j
		case isWord(c):
			j := i
			for j < len(rs) && isWord(rs[j]) {
				j++
			}
			out = append(out, tok{k: kWord, text: string(rs[i:j])})
			i = j
		default:
			if i+1 < len(rs) && twoChar[string(rs[i:i+2])] {
				out = append(out, tok{k: kOp, text: string(rs[i : i+2])})
				i += 2
				continue
			}
			k := kOp
			switch c {
			case '(', '[', '{':
				k = kOpen
			case ')', ']', '}':
				k = kClose
			case ',':
				k = kComma
			case ';':
				k = kSemi
			case ':':
				k = kColon
			case '.':
				k = kDot
			}
			out = append(out, tok{k: k, text: string(c)})
			i++
		}
	}
	return out
}

func isWord(c rune) bool { return c == '_' || unicode.IsLetter(c) || unicode.IsDigit(c) }

// Format renvoie le source reformaté.
func Format(src string) (string, error) {
	toks := scan(src)
	// Lignes de jetons.
	var lines [][]tok
	var cur []tok
	for _, t := range toks {
		if t.k == kNewline {
			lines = append(lines, cur)
			cur = nil
			continue
		}
		cur = append(cur, t)
	}
	lines = append(lines, cur)

	var b strings.Builder
	// Parenthèses ouvertes : niveau de la ligne qui les a ouvertes, et si une
	// accolade ouvre un littéral de struct (P{x: 1}). Une ligne est indentée
	// d'un niveau de plus que celle qui a ouvert la parenthèse encore ouverte ;
	// une ligne qui commence par une fermeture revient au niveau de l'ouvrant.
	type open struct {
		level   int
		literal bool
	}
	var opens []open
	var stack []bool
	cont := false // la ligne précédente finit par un opérateur : continuation
	blank := 0
	started := false
	for _, line := range lines {
		if len(line) == 0 {
			blank++
			continue
		}
		if started && blank > 0 {
			b.WriteString("\n")
		}
		blank = 0
		started = true
		ind := 0
		if len(opens) > 0 {
			ind = opens[len(opens)-1].level + 1
			if line[0].k == kClose {
				ind = opens[len(opens)-1].level
			}
		}
		lineLevel := ind // niveau des ouvertures de la ligne
		if cont && line[0].k != kClose {
			ind++ // a +\n    b ; if x &&\n    y { (le bloc reste au niveau de l'instruction)
		}
		b.WriteString(strings.Repeat("    ", ind))
		opened := len(opens)
		for i, t := range line {
			if i > 0 && t.k == kComment && t.pre != "" {
				b.WriteString(strings.ReplaceAll(t.pre, "\t", "    ")) // alignement d'origine
			} else if i > 0 && space(line, i, stack) {
				b.WriteByte(' ')
			}
			b.WriteString(t.text)
			switch t.k {
			case kOpen:
				lit := t.text == "{" && literalBrace(line, i)
				opens = append(opens, open{level: lineLevel, literal: lit})
				stack = append(stack, lit)
			case kClose:
				if len(opens) > 0 {
					if o := opens[len(opens)-1]; o.level < lineLevel {
						lineLevel = o.level // fin d'une continuation : `"mut"] {` reprend son niveau
					}
					opens = opens[:len(opens)-1]
					stack = stack[:len(stack)-1]
				}
			}
		}
		b.WriteString("\n")
		last := line[len(line)-1]
		if last.k == kComment && len(line) > 1 {
			last = line[len(line)-2]
		}
		cont = last.k == kOp && last.text != "++" && last.text != "--" && len(opens) <= opened
	}
	out := b.String()
	if err := sameTokens(src, out); err != nil {
		return src, err
	}
	return out, nil
}

// literalBrace : l'accolade line[i] ouvre un littéral de struct (P{x: 1},
// P{}) plutôt qu'un bloc (if x {, func f() P {).
func literalBrace(line []tok, i int) bool {
	// Struct générique : Pile[int]{ ... } — le nom est avant les crochets.
	at := i // position juste après le nom du type
	if i > 0 && line[i-1].k == kClose && line[i-1].text == "]" {
		depth := 0
		for k := i - 1; k >= 0; k-- {
			if line[k].k == kClose && line[k].text == "]" {
				depth++
			} else if line[k].k == kOpen && line[k].text == "[" {
				depth--
				if depth == 0 {
					at = k
					break
				}
			}
		}
		if at == i {
			return false
		}
	}
	if at == 0 || line[at-1].k != kWord || keywords[line[at-1].text] {
		return false
	}
	name := []rune(line[at-1].text)
	if len(name) == 0 || !unicode.IsUpper(name[0]) {
		return false
	}
	if at >= 2 && line[at-2].k == kWord && (line[at-2].text == "struct" || line[at-2].text == "enum") {
		return false
	}
	if at >= 2 && line[at-2].k == kClose && line[at-2].text == ")" { // func f() P { : type de retour
		return false
	}
	if i+1 < len(line) {
		n := line[i+1]
		if n.k == kClose && n.text == "}" {
			return true
		}
		if n.k == kWord && i+2 < len(line) && line[i+2].k == kColon {
			return true
		}
		return false
	}
	return false
}

// unary : le jeton line[i] (- ou !) est un opérateur unaire.
func unary(line []tok, i int) bool {
	t := line[i]
	if t.k != kOp || (t.text != "-" && t.text != "!") {
		return false
	}
	if i == 0 {
		return true
	}
	p := line[i-1]
	switch p.k {
	case kOp, kOpen, kComma, kColon, kSemi:
		return true
	case kWord:
		return keywords[p.text]
	}
	return false
}

// space : faut-il un espace entre line[i-1] et line[i] ?
func space(line []tok, i int, stack []bool) bool {
	p, t := line[i-1], line[i]
	if t.k == kComment {
		return true
	}
	if unary(line, i-1) { // -x, !ok : rien après l'opérateur unaire
		// sauf - -5 : « --5 » serait le décrément
		return p.text == "-" && t.k == kOp && strings.HasPrefix(t.text, "-")
	}
	switch t.k {
	case kComma, kSemi, kColon, kDot:
		return false
	case kClose:
		if t.text == "}" {
			return !(p.k == kOpen && p.text == "{") && !topLiteral(line, i, stack)
		}
		return false
	}
	if p.k == kDot {
		return false
	}
	if p.k == kOpen {
		if p.text == "{" {
			return !literalBrace(line, i-1) && !(t.k == kClose && t.text == "}")
		}
		return false
	}
	if t.k == kOp && (t.text == "++" || t.text == "--") && (p.k == kWord || p.k == kClose) {
		return false // x++
	}
	if t.k == kOpen {
		switch t.text {
		case "(", "[":
			if p.k == kWord && !keywords[p.text] {
				return false // appel f(…), indexation t[…], types array[int]
			}
			if p.k == kWord && p.text == "func" && !(i == 1) {
				return false // fonction anonyme func(x) …
			}
			if p.k == kClose || p.k == kString {
				return false // f(x)(y), t[i][j], "abc"[1]
			}
			return p.k != kOp || !unary(line, i-1)
		case "{":
			return !literalBrace(line, i)
		}
	}
	return true
}

// topLiteral : la fermeture line[i] ferme un littéral de struct.
func topLiteral(line []tok, i int, stack []bool) bool {
	// Recherche de l'ouvrant correspondant sur la ligne.
	depth := 0
	for k := i - 1; k >= 0; k-- {
		switch line[k].k {
		case kClose:
			depth++
		case kOpen:
			if depth == 0 {
				return line[k].text == "{" && literalBrace(line, k)
			}
			depth--
		}
	}
	return len(stack) > 0 && stack[len(stack)-1]
}

// sameTokens vérifie que le formatage n'a changé que des espaces.
func sameTokens(a, b string) error {
	la, lb := lexer.New(a), lexer.New(b)
	for {
		ta, tb := la.Next(), lb.Next()
		if ta.Type != tb.Type || ta.Literal != tb.Literal {
			return fmt.Errorf("fmt: the formatting would change the program near line %d; file left unchanged", ta.Pos.Line)
		}
		if ta.Type == token.EOF {
			return nil
		}
	}
}
