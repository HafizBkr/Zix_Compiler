// Package types fournit le système de types statiques de Zix et une table de
// symboles à portées imbriquées, utilisés par le checker.
package types

// Type représente un type statique.
type Type string

const (
	Int     Type = "int"
	Float   Type = "float"
	String  Type = "string"
	Bool    Type = "bool"
	Array   Type = "array"
	Func    Type = "func"
	Unknown Type = "unknown" // type non encore déterminé (analyse permissive)
)

// ParamType convertit le type déclaré d'un paramètre ; un type vide (paramètre
// non annoté, ex. une lambda) devient Unknown (analyse permissive).
func ParamType(zix string) Type {
	if zix == "" {
		return Unknown
	}
	return Type(zix)
}

// IsCopy indique si un type est copié (sémantique de valeur, réutilisable).
// Les types Copy n'entraînent jamais de déplacement (move).
func IsCopy(t Type) bool {
	return t == Int || t == Float || t == Bool
}

// IsMove indique si un type a une sémantique de propriété (move) : une valeur
// d'un tel type a un unique propriétaire et est invalidée quand on la déplace.
func IsMove(t Type) bool {
	return t == String || t == Array
}

// Symbol décrit une entrée de la table des symboles.
type Symbol struct {
	Name   string
	Type   Type
	Arity  int               // nombre de paramètres si Type == Func
	Ret    Type              // type de retour déclaré (Unknown sinon)
	Params []Type            // types déclarés des paramètres (Unknown si non annotés)
	Cons   map[string]string // paramètre de type -> interface qui le contraint
}

// Scope est une portée lexicale chaînée à sa portée parente.
type Scope struct {
	symbols map[string]Symbol
	decls   map[string]bool // noms déclarés ici par var ou func (pas les paramètres)
	outer   *Scope
}

// NewScope crée une portée racine.
func NewScope() *Scope {
	return &Scope{symbols: make(map[string]Symbol)}
}

// NewEnclosedScope crée une portée fille.
func NewEnclosedScope(outer *Scope) *Scope {
	s := NewScope()
	s.outer = outer
	return s
}

// Define enregistre un symbole dans la portée courante.
func (s *Scope) Define(sym Symbol) {
	s.symbols[sym.Name] = sym
}

// Declare note une déclaration (var, func) dans cette portée ; false si le nom
// y est déjà déclaré.
func (s *Scope) Declare(name string) bool {
	if s.decls == nil {
		s.decls = map[string]bool{}
	}
	if s.decls[name] {
		return false
	}
	s.decls[name] = true
	return true
}

// Resolve recherche un symbole en remontant la chaîne des portées.
func (s *Scope) Resolve(name string) (Symbol, bool) {
	if sym, ok := s.symbols[name]; ok {
		return sym, true
	}
	if s.outer != nil {
		return s.outer.Resolve(name)
	}
	return Symbol{}, false
}
