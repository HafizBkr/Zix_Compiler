// Package object définit les valeurs manipulées à l'exécution par
// l'interpréteur, ainsi que l'environnement (portées imbriquées).
package object

import (
	"fmt"
	"strconv"
	"strings"
	"sync/atomic"

	"hafizbkrcompiler/ast"
)

// Type catégorise une valeur d'exécution. Les noms visibles (messages
// d'erreur) sont ceux du langage et du vérificateur : int, array, func…
type Type string

const (
	IntegerType   Type = "int"
	FloatType     Type = "float"
	StringType    Type = "string"
	BooleanType   Type = "bool"
	ArrayType     Type = "array"
	NullType      Type = "null"
	ReturnType    Type = "RETURN_VALUE"
	FunctionType  Type = "func"
	BuiltinType   Type = "func"
	ReferenceType Type = "ref"
	StructType    Type = "struct"
	MapType       Type = "map"
	ErrorType     Type = "ERROR"
)

// Object est le contrat commun à toutes les valeurs.
type Object interface {
	Type() Type
	Inspect() string
}

type Integer struct{ Value int64 }

func (*Integer) Type() Type        { return IntegerType }
func (i *Integer) Inspect() string { return fmt.Sprintf("%d", i.Value) }

type Float struct{ Value float64 }

func (*Float) Type() Type        { return FloatType }
func (f *Float) Inspect() string { return strconv.FormatFloat(f.Value, 'g', -1, 64) }

type String struct {
	Value string
	ascii int8   // cache : 0 inconnu, 1 ASCII pur, 2 non-ASCII (la chaîne est immuable)
	runes []rune // cache : la chaîne en runes, calculé à la 1re indexation (non-ASCII)
}

// Runes renvoie la chaîne découpée en runes, mémorisée (la chaîne est immuable) :
// indexer ou mesurer une chaîne non-ASCII ne la reconvertit plus à chaque fois.
func (s *String) Runes() []rune {
	if s.runes == nil {
		s.runes = []rune(s.Value)
	}
	return s.runes
}

// CharAt renvoie le caractère d'indice i (0 <= i < longueur) sans allocation
// pour les caractères ASCII.
func (s *String) CharAt(i int) *String {
	if s.IsASCII() {
		return asciiChars[s.Value[i]]
	}
	r := s.Runes()[i]
	if r < 128 {
		return asciiChars[r]
	}
	return &String{Value: string(r)}
}

// Len renvoie la longueur en caractères (O(1) une fois la chaîne analysée).
func (s *String) Len() int {
	if s.IsASCII() {
		return len(s.Value)
	}
	return len(s.Runes())
}

// IsASCII indique (en mémorisant le résultat) si la chaîne n'a que des octets
// ASCII : indexation et longueur se font alors en O(1), sans conversion en runes.
func (s *String) IsASCII() bool {
	if s.ascii == 0 {
		s.ascii = 1
		for i := 0; i < len(s.Value); i++ {
			if s.Value[i] >= 0x80 {
				s.ascii = 2
				break
			}
		}
	}
	return s.ascii == 1
}

// asciiChars : chaînes d'un caractère ASCII pré-allouées (s[i] sans allocation).
var asciiChars = func() [128]*String {
	var t [128]*String
	for c := 0; c < 128; c++ {
		t[c] = &String{Value: string(rune(c)), ascii: 1}
	}
	return t
}()

// ASCIIChar renvoie la chaîne partagée du caractère ASCII c.
func ASCIIChar(c byte) *String { return asciiChars[c] }

func (*String) Type() Type        { return StringType }
func (s *String) Inspect() string { return s.Value }

type Boolean struct{ Value bool }

func (*Boolean) Type() Type        { return BooleanType }
func (b *Boolean) Inspect() string { return fmt.Sprintf("%t", b.Value) }

type Array struct {
	Elements []Object
	// Partage mémoire créé par Append (push en O(1) amorti) :
	//  - extended : un tableau plus récent partage la mémoire de celui-ci
	//    au-delà de sa longueur (un nouveau push doit donc copier) ;
	//  - shared : les `shared` premiers éléments sont partagés avec un tableau
	//    plus ancien (qui reste lisible : les builtins ne déplacent pas).
	// Toute écriture qui serait visible de l'autre tableau détache d'abord
	// celui-ci (copie à l'écriture) : chaque tableau garde une sémantique de valeur.
	extended bool
	shared   int
}

// Append renvoie un tableau = a + [v] en O(1) amorti : il réutilise la capacité
// libre de a quand c'est sûr (a n'a encore jamais été étendu), sinon il copie en
// doublant la capacité. a lui-même n'est jamais modifié.
func (a *Array) Append(v Object) *Array {
	n := len(a.Elements)
	if !a.extended && n < cap(a.Elements) {
		a.extended = true
		return &Array{Elements: append(a.Elements, v), shared: n}
	}
	c := 2 * n
	if c < 4 {
		c = 4
	}
	elems := make([]Object, n+1, c)
	copy(elems, a.Elements)
	elems[n] = v
	return &Array{Elements: elems}
}

// DetachFor garantit qu'écrire à l'indice i n'affectera aucun autre tableau.
// Écrire au-delà du préfixe partagé (ex. dans la case qu'on vient d'ajouter)
// reste gratuit.
func (a *Array) DetachFor(i int) {
	if a.extended || i < a.shared {
		a.Elements = append([]Object(nil), a.Elements...)
		a.extended = false
		a.shared = 0
	}
}

func (*Array) Type() Type { return ArrayType }
func (a *Array) Inspect() string {
	parts := make([]string, len(a.Elements))
	for i, e := range a.Elements {
		parts[i] = e.Inspect()
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

type Null struct{}

func (*Null) Type() Type      { return NullType }
func (*Null) Inspect() string { return "null" }

// ReturnValue enveloppe une valeur renvoyée par `return` afin de remonter la
// pile d'évaluation d'un bloc.
type ReturnValue struct{ Value Object }

func (*ReturnValue) Type() Type        { return ReturnType }
func (r *ReturnValue) Inspect() string { return r.Value.Inspect() }

// Function est une fonction définie par l'utilisateur (avec capture de portée).
type Function struct {
	Parameters []string
	Body       *ast.BlockStatement
	Env        *Environment
	// Poolable : la portée d'appel ne peut pas s'échapper (ni closure ni
	// emprunt), donc on peut recycler son Environment.
	Poolable bool
}

func (*Function) Type() Type { return FunctionType }
func (f *Function) Inspect() string {
	return fmt.Sprintf("func(%s) { ... }", strings.Join(f.Parameters, ", "))
}

// Builtin est une fonction native (ex. print).
type Builtin struct {
	Name string
	Fn   func(args ...Object) Object
}

func (*Builtin) Type() Type        { return BuiltinType }
func (b *Builtin) Inspect() string { return "builtin " + b.Name }

// Struct est une instance de structure : un type nommé avec des champs. C'est
// une valeur référence (pointeur) : la modifier via un champ est visible partout.
type Struct struct {
	TypeName   string
	FieldNames []string // ordre de déclaration (pour un affichage stable)
	Fields     map[string]Object
}

func (*Struct) Type() Type { return StructType }
func (s *Struct) Inspect() string {
	parts := make([]string, len(s.FieldNames))
	for i, n := range s.FieldNames {
		parts[i] = n + ": " + s.Fields[n].Inspect()
	}
	return s.TypeName + "{" + strings.Join(parts, ", ") + "}"
}

// Map est un dictionnaire à clés chaînes, préservant l'ordre d'insertion.
// C'est une valeur référence (pointeur) : la modifier est visible partout.
type Map struct {
	KeyOrder []string
	Pairs    map[string]Object
}

func NewMap() *Map { return &Map{Pairs: map[string]Object{}} }

func (*Map) Type() Type { return MapType }
func (m *Map) Inspect() string {
	parts := make([]string, len(m.KeyOrder))
	for i, k := range m.KeyOrder {
		parts[i] = k + ": " + m.Pairs[k].Inspect()
	}
	return "{" + strings.Join(parts, ", ") + "}"
}

// Put insère ou met à jour une paire (en conservant l'ordre).
func (m *Map) Put(key string, val Object) {
	if _, ok := m.Pairs[key]; !ok {
		m.KeyOrder = append(m.KeyOrder, key)
	}
	m.Pairs[key] = val
}

// Reference est un emprunt vers une variable : elle alias la case mémoire de
// Name dans Env. Lire la déréférence ; écrire (si Mutable) modifie la variable
// d'origine — c'est ce qui donne tout son sens à `ref mut`.
type Reference struct {
	Env     *Environment
	Name    string
	Mutable bool
}

func (*Reference) Type() Type { return ReferenceType }
func (r *Reference) Inspect() string {
	if v, ok := r.Env.Get(r.Name); ok {
		return v.Inspect()
	}
	return "&" + r.Name
}

// Deref renvoie la valeur pointée.
func (r *Reference) Deref() Object {
	if v, ok := r.Env.Get(r.Name); ok {
		return v
	}
	return &Null{}
}

// Store écrit val dans la variable pointée.
func (r *Reference) Store(val Object) { r.Env.Assign(r.Name, val) }

// CompiledFunction : une fonction compilée en bytecode (pour la VM).
type CompiledFunction struct {
	Instructions []byte // code.Instructions, évité pour ne pas importer code
	NumLocals    int
	NumParams    int
	Name         string     // pour les messages d'erreur
	Params       []string   // pour l'affichage (identique à l'interpréteur)
	Lines        []LineInfo // position d'instruction -> ligne source (erreurs)
}

// LineInfo : à partir de l'instruction Pos, le code provient de la ligne Line.
type LineInfo struct{ Pos, Line int }

// LineAt renvoie la ligne source de l'instruction à la position ip (0 si inconnue).
func (f *CompiledFunction) LineAt(ip int) int {
	line := 0
	for _, li := range f.Lines {
		if li.Pos > ip {
			break
		}
		line = li.Line
	}
	return line
}

func (*CompiledFunction) Type() Type { return FunctionType }
func (f *CompiledFunction) Inspect() string {
	return fmt.Sprintf("func(%s) { ... }", strings.Join(f.Params, ", "))
}

// NativeFunction : une fonction Zix compilée en Go (backend -go). Elle reçoit
// ses arguments et renvoie une valeur ; son affichage est celui de l'interpréteur.
type NativeFunction struct {
	Name   string
	Params []string
	Fn     func(args []Object) Object
}

func (*NativeFunction) Type() Type { return FunctionType }
func (f *NativeFunction) Inspect() string {
	return fmt.Sprintf("func(%s) { ... }", strings.Join(f.Params, ", "))
}

// Cell : une case partagée. Une variable capturée par une closure y est
// stockée, si bien que la closure et la fonction qui l'a créée voient (et
// modifient) la même variable, comme dans l'interpréteur.
type Cell struct{ Value Object }

func (*Cell) Type() Type        { return "cell" }
func (c *Cell) Inspect() string { return c.Value.Inspect() }

// Closure : une fonction compilée + les cellules des variables qu'elle capture.
type Closure struct {
	Fn   *CompiledFunction
	Free []*Cell
}

func (*Closure) Type() Type        { return FunctionType }
func (c *Closure) Inspect() string { return c.Fn.Inspect() }

// Pointer : un emprunt dans la VM — pointe directement vers une case (globale ou
// locale sur la pile). Lire déréférence, écrire modifie la variable d'origine.
type Pointer struct {
	Elem    *Object
	Mutable bool // emprunt `ref mut` (écriture permise)
}

func (*Pointer) Type() Type { return "pointer" }
func (p *Pointer) Inspect() string {
	if p.Elem != nil {
		return (*p.Elem).Inspect()
	}
	return "pointer"
}

// Break et Continue sont des signaux de contrôle de boucle, propagés comme des
// valeurs jusqu'à la boucle englobante (comme ReturnValue pour les fonctions).
type Break struct{}

func (*Break) Type() Type      { return "BREAK" }
func (*Break) Inspect() string { return "break" }

type Continue struct{}

func (*Continue) Type() Type      { return "CONTINUE" }
func (*Continue) Inspect() string { return "continue" }

// Error représente une erreur d'exécution propagée comme une valeur.
type Error struct {
	Message string
	Trace   string // pile d'appels au moment de l'erreur (affichée si non rattrapée)
}

func (*Error) Type() Type        { return ErrorType }
func (e *Error) Inspect() string { return "ERROR: " + e.Message }

// ---------------------------------------------------------------------------
// Environnement : chaîne de portées (scope lexical).
// ---------------------------------------------------------------------------

// TrackDrops : laissé pour compatibilité (réglé par l'interpréteur sous -drops).
var TrackDrops bool

// inlineCap : nombre de variables stockées DANS la struct Environment, sans
// allouer de slice. Couvre la grande majorité des portées (peu de variables).
// Mesuré en A/B : 2 est le meilleur compromis (fonctions à 2 paramètres sans
// débordement ; 4 coûte plus cher en allocation/réinitialisation).
const inlineCap = 2

// Environment : portée lexicale. Les premières variables sont stockées en ligne
// (tableaux fixes), les suivantes débordent sur des slices. Une recherche
// linéaire bat une map pour de petites portées (pas de hachage, pas
// d'allocation de map/slice par appel de fonction). L'ordre des noms sert aussi
// aux drops.
type Environment struct {
	inNames [inlineCap]string
	inVals  [inlineCap]Object
	inLen   int
	xNames  []string // débordement au-delà de inlineCap
	xVals   []Object
	// xIndex : index haché de xNames, construit quand la portée devient grande
	// (portée globale d'un gros programme) — recherche O(1) au lieu de O(n).
	xIndex map[string]int
	// version : incrémentée à chaque NOUVEAU nom (invalide les échecs en cache).
	version int
	moved   map[string]bool // alloué paresseusement, seulement sous -drops
	outer   *Environment
}

func NewEnvironment() *Environment { return &Environment{} }

// NewEnclosed crée une portée fille (appel de fonction ou bloc).
func NewEnclosed(outer *Environment) *Environment { return &Environment{outer: outer} }

// Reset réinitialise la portée pour la réutiliser (pool), en conservant les
// tableaux sous-jacents. On libère les références pour ne pas gêner le GC.
func (e *Environment) Reset(outer *Environment) {
	for i := 0; i < e.inLen; i++ {
		e.inVals[i] = nil
	}
	e.inLen = 0
	for i := range e.xVals {
		e.xVals[i] = nil
	}
	e.xNames = e.xNames[:0]
	e.xVals = e.xVals[:0]
	e.xIndex = nil
	e.moved = nil
	e.outer = outer
}

// find localise name dans CETTE portée : renvoie un pointeur vers sa case, ou nil.
func (e *Environment) find(name string) *Object {
	for i := 0; i < e.inLen; i++ {
		if e.inNames[i] == name {
			return &e.inVals[i]
		}
	}
	if e.xIndex != nil {
		if i, ok := e.xIndex[name]; ok {
			return &e.xVals[i]
		}
		return nil
	}
	for i, n := range e.xNames {
		if n == name {
			return &e.xVals[i]
		}
	}
	return nil
}

// indexOf renvoie la position unifiée de name dans CETTE portée (-1 si absent).
func (e *Environment) indexOf(name string) int {
	for i := 0; i < e.inLen; i++ {
		if e.inNames[i] == name {
			return i
		}
	}
	if e.xIndex != nil {
		if i, ok := e.xIndex[name]; ok {
			return inlineCap + i
		}
		return -1
	}
	for i, n := range e.xNames {
		if n == name {
			return inlineCap + i
		}
	}
	return -1
}

// slotAt renvoie la case de la position unifiée i (pointeur à usage immédiat).
func (e *Environment) slotAt(i int) *Object {
	if i < inlineCap {
		return &e.inVals[i]
	}
	return &e.xVals[i-inlineCap]
}

// SlotCached localise la case de name : les portées locales sont parcourues
// normalement, la portée globale (outer == nil) passe par le cache en ligne c.
// Les positions globales sont stables (aucun nom n'est jamais retiré ni
// déplacé), donc un succès en cache reste valide ; un échec n'est valide que
// tant qu'aucun nouveau nom n'a été ajouté (version).
// Parallel > 0 : du code s'exécute sur plusieurs fils (parallel_map) ; les
// caches partagés (dans l'arbre syntaxique) ne sont alors plus écrits.
var Parallel atomic.Int32

func (e *Environment) SlotCached(name string, c *ast.LookupCache) *Object {
	env := e
	for env.outer != nil {
		if p := env.find(name); p != nil {
			return p
		}
		env = env.outer
	}
	if Parallel.Load() > 0 { // plusieurs fils : le cache (partagé) n'est pas écrit
		if c.Env == any(env) && (c.Idx >= 0 || c.Ver == env.version) {
			if c.Idx < 0 {
				return nil
			}
			return env.slotAt(c.Idx)
		}
		if idx := env.indexOf(name); idx >= 0 {
			return env.slotAt(idx)
		}
		return nil
	}
	if c.Env != any(env) || (c.Idx < 0 && c.Ver != env.version) {
		c.Env, c.Idx, c.Ver = env, env.indexOf(name), env.version
	}
	if c.Idx < 0 {
		return nil
	}
	return env.slotAt(c.Idx)
}

// indexThreshold : au-delà, une portée indexe ses noms par table de hachage.
const indexThreshold = 8

// DeclOrder renvoie les noms déclarés dans cette portée, dans l'ordre.
func (e *Environment) DeclOrder() []string {
	out := make([]string, 0, e.inLen+len(e.xNames))
	out = append(out, e.inNames[:e.inLen]...)
	out = append(out, e.xNames...)
	return out
}

// IsMoved indique si la valeur de name a été déplacée hors de cette portée.
func (e *Environment) IsMoved(name string) bool { return e.moved != nil && e.moved[name] }

// LocalGet lit une variable de CETTE portée uniquement (sans remonter).
func (e *Environment) LocalGet(name string) (Object, bool) {
	if p := e.find(name); p != nil {
		return *p, true
	}
	return nil, false
}

// MarkMoved marque name comme déplacé dans la portée qui le possède.
func (e *Environment) MarkMoved(name string) {
	for env := e; env != nil; env = env.outer {
		if env.find(name) != nil {
			if env.moved == nil {
				env.moved = make(map[string]bool)
			}
			env.moved[name] = true
			return
		}
	}
}

// Get remonte la chaîne des portées jusqu'à trouver le nom.
func (e *Environment) Get(name string) (Object, bool) {
	for env := e; env != nil; env = env.outer {
		if p := env.find(name); p != nil {
			return *p, true
		}
	}
	return nil, false
}

// Set définit (ou redéfinit) une variable dans la portée courante.
func (e *Environment) Set(name string, val Object) Object {
	if p := e.find(name); p != nil {
		*p = val
		if e.moved != nil {
			delete(e.moved, name)
		}
		return val
	}
	e.version++
	if e.inLen < inlineCap {
		e.inNames[e.inLen] = name
		e.inVals[e.inLen] = val
		e.inLen++
	} else {
		e.xNames = append(e.xNames, name)
		e.xVals = append(e.xVals, val)
		if e.xIndex != nil {
			e.xIndex[name] = len(e.xNames) - 1
		} else if len(e.xNames) > indexThreshold {
			e.xIndex = make(map[string]int, 2*len(e.xNames))
			for i, n := range e.xNames {
				e.xIndex[n] = i
			}
		}
	}
	return val
}

// Assign met à jour une variable existante dans la portée où elle est définie.
// Renvoie false si elle n'existe nulle part dans la chaîne.
func (e *Environment) Assign(name string, val Object) bool {
	for env := e; env != nil; env = env.outer {
		if p := env.find(name); p != nil {
			*p = val
			if env.moved != nil {
				delete(env.moved, name)
			}
			return true
		}
	}
	return false
}
