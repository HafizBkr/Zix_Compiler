package token

// Type identifie la catégorie d'un token.
type Type string

// Position localise un token dans le source (1-indexé).
type Position struct {
	Line   int
	Column int
}

// Token est l'unité lexicale produite par le lexer.
type Token struct {
	Type    Type
	Literal string
	Pos     Position
}

const (
	ILLEGAL = "ILLEGAL" // caractère inconnu
	EOF     = "EOF"     // fin de fichier

	// Littéraux et identifiants
	IDENT  = "IDENT"  // foo, add, x
	INT    = "INT"    // 123
	FLOAT  = "FLOAT"  // 3.14
	STRING = "STRING" // "hello"

	// Opérateurs
	ASSIGN  = "="
	PLUS    = "+"
	MINUS   = "-"
	STAR    = "*"
	SLASH   = "/"
	PERCENT = "%"
	BANG    = "!"

	// Affectations composées (réécrites en x = x op v par le parseur)
	PLUS_ASSIGN    = "+="
	MINUS_ASSIGN   = "-="
	STAR_ASSIGN    = "*="
	SLASH_ASSIGN   = "/="
	PERCENT_ASSIGN = "%="
	INC            = "++"
	DEC            = "--"

	EQ  = "=="
	NEQ = "!="
	LT  = "<"
	GT  = ">"
	LE  = "<="
	GE  = ">="
	AND = "&&"
	OR  = "||"

	// Délimiteurs
	COMMA     = ","
	SEMICOLON = ";"
	COLON     = ":"
	DOT       = "."
	LPAREN    = "("
	RPAREN    = ")"
	LBRACE    = "{"
	RBRACE    = "}"
	LBRACKET  = "["
	RBRACKET  = "]"

	// Mots-clés
	FUNC     = "FUNC"
	VAR      = "VAR"
	RETURN   = "RETURN"
	IF       = "IF"
	ELSE     = "ELSE"
	WHILE    = "WHILE"
	FOR      = "FOR"
	IN       = "IN"
	STRUCT   = "STRUCT"
	ENUM     = "ENUM"
	IMPORT   = "IMPORT"
	BREAK    = "BREAK"
	CONTINUE = "CONTINUE"
	TRY      = "TRY"
	CATCH    = "CATCH"
	SWITCH   = "SWITCH"
	CASE     = "CASE"
	DEFAULT  = "DEFAULT"
	TRUE     = "TRUE"
	FALSE    = "FALSE"
	REF      = "REF" // emprunt : ref x (partagé), ref mut x (mutable)
	MUT      = "MUT" // modificateur d'emprunt mutable : ref mut
)

var keywords = map[string]Type{
	"func":     FUNC,
	"var":      VAR,
	"return":   RETURN,
	"if":       IF,
	"else":     ELSE,
	"while":    WHILE,
	"for":      FOR,
	"in":       IN,
	"struct":   STRUCT,
	"enum":     ENUM,
	"import":   IMPORT,
	"break":    BREAK,
	"continue": CONTINUE,
	"try":      TRY,
	"catch":    CATCH,
	"switch":   SWITCH,
	"case":     CASE,
	"default":  DEFAULT,
	"true":     TRUE,
	"false":    FALSE,
	"ref":      REF,
	"mut":      MUT,
}

// LookupIdent renvoie le type mot-clé d'un identifiant, ou IDENT par défaut.
func LookupIdent(ident string) Type {
	if t, ok := keywords[ident]; ok {
		return t
	}
	return IDENT
}
