// Package ast définit l'arbre de syntaxe abstraite (AST) du langage Zix.
//
// Toute production du parser est un Node. Un Node est soit une Statement
// (instruction, ne produit pas de valeur), soit une Expression (produit une
// valeur). Les deux interfaces sont distinguées par des marqueurs pour éviter
// qu'une expression soit utilisée là où une instruction est attendue.
package ast

import (
	"fmt"
	"strings"
)

// Node est le contrat commun à tous les nœuds : une représentation textuelle
// réversible (utile pour le debug via le flag -ast).
type Node interface {
	String() string
}

// Statement est une instruction.
type Statement interface {
	Node
	statementNode()
}

// Expression produit une valeur.
type Expression interface {
	Node
	expressionNode()
}

// Program est la racine de l'AST.
type Program struct {
	Statements []Statement
}

func (p *Program) String() string {
	var b strings.Builder
	for _, s := range p.Statements {
		b.WriteString(s.String())
		b.WriteString("\n")
	}
	return b.String()
}

// ---------------------------------------------------------------------------
// Instructions
// ---------------------------------------------------------------------------

// VariableDeclaration : `var x = <expr>;`
type VariableDeclaration struct {
	Name  string
	Type  string // type annoté ("" si absent), ex. "array[int]"
	Value Expression
	Line  int
}

func (*VariableDeclaration) statementNode() {}
func (v *VariableDeclaration) String() string {
	return fmt.Sprintf("var %s = %s;", v.Name, v.Value.String())
}

// AssignStatement : `x = <expr>;` (la variable doit déjà exister)
type AssignStatement struct {
	Name  string
	Value Expression
	Line  int
	Cache LookupCache
}

func (*AssignStatement) statementNode() {}
func (a *AssignStatement) String() string {
	return fmt.Sprintf("%s = %s;", a.Name, a.Value.String())
}

// ReturnStatement : `return <expr>;`
type ReturnStatement struct {
	Value Expression
	Line  int
}

func (*ReturnStatement) statementNode() {}
func (r *ReturnStatement) String() string {
	if r.Value == nil {
		return "return;"
	}
	return fmt.Sprintf("return %s;", r.Value.String())
}

// ExpressionStatement enveloppe une expression utilisée comme instruction
// (ex. un appel `print("hi");`).
type ExpressionStatement struct {
	Expression Expression
}

func (*ExpressionStatement) statementNode() {}
func (e *ExpressionStatement) String() string {
	if e.Expression == nil {
		return ""
	}
	return e.Expression.String() + ";"
}

// BlockStatement : `{ ... }`
type BlockStatement struct {
	Statements []Statement
	// Decl : mémoïsation de « le bloc déclare-t-il des noms ? » (0 inconnu,
	// 1 oui, 2 non), calculée une seule fois par l'interpréteur.
	Decl int8
}

func (*BlockStatement) statementNode() {}
func (b *BlockStatement) String() string {
	var sb strings.Builder
	sb.WriteString("{\n")
	for _, s := range b.Statements {
		sb.WriteString("  " + s.String() + "\n")
	}
	sb.WriteString("}")
	return sb.String()
}

// Param est un paramètre typé de fonction : `nom Type` (style Go).
// Type est le type de base (ex. "int"). Ref/Mut décrivent un paramètre
// référence : `ref Type` (Ref) ou `ref mut Type` (Ref + Mut).
type Param struct {
	Name string
	Type string
	Ref  bool
	Mut  bool
}

// TypeString rend le type complet du paramètre, préfixes d'emprunt compris.
func (p *Param) TypeString() string {
	switch {
	case p.Ref && p.Mut:
		return "ref mut " + p.Type
	case p.Ref:
		return "ref " + p.Type
	default:
		return p.Type
	}
}

// FunctionDeclaration : `func nom(a int, b int) int { ... }`
// ReturnType est "" si la fonction ne renvoie rien.
// NullLiteral : la valeur null.
type NullLiteral struct{}

func (*NullLiteral) expressionNode() {}
func (*NullLiteral) String() string  { return "null" }

type FunctionDeclaration struct {
	Line        int // ligne du mot-clé func
	Name        string
	TypeParams  []string          // paramètres de type [T, U] (effacés à l'exécution)
	Constraints map[string]string // paramètre de type -> interface ([T Forme])
	Parameters  []*Param
	ReturnType  string
	Body        *BlockStatement
}

func (*FunctionDeclaration) statementNode() {}
func (f *FunctionDeclaration) String() string {
	parts := make([]string, len(f.Parameters))
	for i, p := range f.Parameters {
		parts[i] = p.Name + " " + p.TypeString()
	}
	ret := ""
	if f.ReturnType != "" {
		ret = f.ReturnType + " "
	}
	return fmt.Sprintf("func %s(%s) %s%s", f.Name, strings.Join(parts, ", "), ret, f.Body.String())
}

// ImportStatement : `import "fichier.zix";` — inséré au chargement.
type ImportStatement struct {
	Path  string
	Alias string // `import "x.zix" as m;` : noms du module accessibles par m.nom
	Line  int
}

func (*ImportStatement) statementNode() {}
func (i *ImportStatement) String() string {
	if i.Alias != "" {
		return fmt.Sprintf("import %q as %s;", i.Path, i.Alias)
	}
	return fmt.Sprintf("import %q;", i.Path)
}

// StructDeclaration : `struct Nom { champ1, champ2 }`, ou générique :
// `struct Pile[T] { items array[T] }`.
type StructDeclaration struct {
	Name       string
	TypeParams []string // paramètres de type [T, U] (effacés à l'exécution)
	Fields     []string
	FieldTypes []string // type annoté de chaque champ ("" si absent)
	Line       int      // ligne du mot-clé struct
}

func (*StructDeclaration) statementNode() {}
func (s *StructDeclaration) String() string {
	return fmt.Sprintf("struct %s { %s }", s.Name, strings.Join(s.Fields, ", "))
}

// EnumDeclaration : `enum Nom { MEMBRE1, MEMBRE2 }`.
// Chaque membre est une constante : `Nom.MEMBRE` vaut la chaîne "MEMBRE".
type EnumDeclaration struct {
	Name    string
	Members []string
	Data    bool // au moins une variante porte des données (structs générées)
}

func (*EnumDeclaration) statementNode() {}
func (e *EnumDeclaration) String() string {
	return fmt.Sprintf("enum %s { %s }", e.Name, strings.Join(e.Members, ", "))
}

// FieldAssignStatement : `cible.champ = <expr>;`
type FieldAssignStatement struct {
	Target Expression
	Field  string
	Value  Expression
	Line   int
}

func (*FieldAssignStatement) statementNode() {}
func (f *FieldAssignStatement) String() string {
	return fmt.Sprintf("%s.%s = %s;", f.Target.String(), f.Field, f.Value.String())
}

// IndexAssignStatement : `a[i] = v;` (mutation d'un élément de tableau ou
// d'une entrée de map).
type IndexAssignStatement struct {
	Target Expression
	Index  Expression
	Value  Expression
	Line   int
}

func (*IndexAssignStatement) statementNode() {}
func (s *IndexAssignStatement) String() string {
	return fmt.Sprintf("%s[%s] = %s;", s.Target.String(), s.Index.String(), s.Value.String())
}

// BreakStatement : `break;` (sort de la boucle englobante).
type BreakStatement struct{ Line int }

func (*BreakStatement) statementNode() {}
func (*BreakStatement) String() string { return "break;" }

// ContinueStatement : `continue;` (passe à l'itération suivante).
type ContinueStatement struct{ Line int }

func (*ContinueStatement) statementNode() {}
func (*ContinueStatement) String() string { return "continue;" }

// TryStatement : `try { ... } catch e { ... }` (gestion d'erreurs).
// ErrVar est "" si aucune variable n'est liée au message d'erreur.
type TryStatement struct {
	Body    *BlockStatement
	ErrVar  string
	Handler *BlockStatement
}

func (*TryStatement) statementNode() {}
func (t *TryStatement) String() string {
	v := ""
	if t.ErrVar != "" {
		v = " " + t.ErrVar
	}
	return fmt.Sprintf("try %s catch%s %s", t.Body.String(), v, t.Handler.String())
}

// SwitchCase : une branche `case <valeurs> { ... }` d'un switch.
// Values contient une ou plusieurs valeurs (ex. `case 1, 2 { ... }`).
type SwitchCase struct {
	Values []Expression // vide => branche `default`
	Body   *BlockStatement
}

// SwitchStatement : `switch <sujet> { case v { } default { } }`
type SwitchStatement struct {
	Subject Expression
	Cases   []*SwitchCase
	Line    int

	// Table de sauts (remplie par l'interpréteur au premier passage) quand
	// toutes les valeurs de case sont des littéraux entiers ou chaînes.
	JumpState int8 // 0 inconnu, 1 table disponible, 2 non applicable
	JumpInt   map[int64]int
	JumpDense []int // si les clés entières sont petites (0..1023) : accès direct
	JumpStr   map[string]int
	Default   int // indice du case default, -1 sinon
}

func (*SwitchStatement) statementNode() {}
func (s *SwitchStatement) String() string {
	var sb strings.Builder
	fmt.Fprintf(&sb, "switch %s {\n", s.Subject.String())
	for _, c := range s.Cases {
		if len(c.Values) == 0 {
			sb.WriteString("default ")
		} else {
			parts := make([]string, len(c.Values))
			for i, v := range c.Values {
				parts[i] = v.String()
			}
			fmt.Fprintf(&sb, "case %s ", strings.Join(parts, ", "))
		}
		sb.WriteString(c.Body.String())
		sb.WriteString("\n")
	}
	sb.WriteString("}")
	return sb.String()
}

// WhileStatement : `while <cond> { ... }`
type WhileStatement struct {
	Condition Expression
	Body      *BlockStatement
	Line      int
}

func (*WhileStatement) statementNode() {}
func (w *WhileStatement) String() string {
	return fmt.Sprintf("while %s %s", w.Condition.String(), w.Body.String())
}

// ForStatement : `for <var> in <iterable> { ... }`
// Parcourt les éléments d'un tableau ou les caractères d'une chaîne.
type ForStatement struct {
	Var      string
	Iterable Expression
	Body     *BlockStatement
	Line     int
}

func (*ForStatement) statementNode() {}
func (f *ForStatement) String() string {
	return fmt.Sprintf("for %s in %s %s", f.Var, f.Iterable.String(), f.Body.String())
}

// IfStatement : `if <cond> { ... } else { ... }` (Else optionnel)
type IfStatement struct {
	Condition   Expression
	Consequence *BlockStatement
	Alternative *BlockStatement
	// Exhaustive : tête de la chaîne de if d'un match exhaustif sur un enum
	// sans cas _ (une variante est toujours prise : sans else final, la
	// chaîne couvre tous les cas ; utile à l'analyse « missing return »).
	Exhaustive bool
}

func (*IfStatement) statementNode() {}
func (i *IfStatement) String() string {
	s := fmt.Sprintf("if %s %s", i.Condition.String(), i.Consequence.String())
	if i.Alternative != nil {
		s += " else " + i.Alternative.String()
	}
	return s
}

// ---------------------------------------------------------------------------
// Expressions
// ---------------------------------------------------------------------------

// Identifier : référence à une variable ou fonction.
type Identifier struct {
	Name  string
	Line  int
	Cache LookupCache
	Moved bool // mode strict : cette lecture déplace la variable (le backend sans GC la vide)
}

func (*Identifier) expressionNode()  {}
func (i *Identifier) String() string { return i.Name }

// IntegerLiteral : `42`
type IntegerLiteral struct {
	Value int64
	// Cached : valeur boxée mémoïsée par un backend (interpréteur) — un littéral
	// est constant, donc une seule allocation au lieu d'une par évaluation.
	Cached any
}

func (*IntegerLiteral) expressionNode()  {}
func (n *IntegerLiteral) String() string { return fmt.Sprintf("%d", n.Value) }

// FloatLiteral : `3.14`
type FloatLiteral struct {
	Value  float64
	Cached any // valeur boxée mémoïsée (voir IntegerLiteral.Cached)
}

func (*FloatLiteral) expressionNode()  {}
func (n *FloatLiteral) String() string { return fmt.Sprintf("%g", n.Value) }

// StringLiteral : `"texte"`
type StringLiteral struct {
	Value  string
	Cached any // valeur boxée mémoïsée (voir IntegerLiteral.Cached)
}

func (*StringLiteral) expressionNode()  {}
func (s *StringLiteral) String() string { return fmt.Sprintf("%q", s.Value) }

// BooleanLiteral : `true` / `false`
type BooleanLiteral struct {
	Value bool
}

func (*BooleanLiteral) expressionNode() {}
func (b *BooleanLiteral) String() string {
	if b.Value {
		return "true"
	}
	return "false"
}

// ArrayLiteral : `[1, 2, 3]`
type ArrayLiteral struct {
	Elements []Expression
}

func (*ArrayLiteral) expressionNode() {}
func (a *ArrayLiteral) String() string {
	parts := make([]string, len(a.Elements))
	for i, e := range a.Elements {
		parts[i] = e.String()
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

// FunctionLiteral : une fonction anonyme utilisée comme valeur :
// `func(x int) int { return x * 2; }`
type FunctionLiteral struct {
	Line       int
	Parameters []*Param
	ReturnType string
	Body       *BlockStatement
}

func (*FunctionLiteral) expressionNode() {}
func (f *FunctionLiteral) String() string {
	parts := make([]string, len(f.Parameters))
	for i, p := range f.Parameters {
		parts[i] = p.Name + " " + p.TypeString()
	}
	ret := ""
	if f.ReturnType != "" {
		ret = " " + f.ReturnType
	}
	return fmt.Sprintf("func(%s)%s %s", strings.Join(parts, ", "), ret, f.Body.String())
}

// BorrowExpression : `ref x` (emprunt partagé) ou `ref mut x` (emprunt mutable).
// On n'emprunte qu'une variable nommée.
type BorrowExpression struct {
	Mutable bool
	Name    string
	Line    int
}

func (*BorrowExpression) expressionNode() {}
func (b *BorrowExpression) String() string {
	if b.Mutable {
		return "ref mut " + b.Name
	}
	return "ref " + b.Name
}

// StructField : une paire `champ: valeur` dans un littéral de structure.
type StructField struct {
	Name  string
	Value Expression
}

// StructLiteral : `Nom { champ: valeur, ... }`, ou `Pile[int]{ ... }`.
type StructLiteral struct {
	Name     string
	TypeArgs []string // arguments de type explicites (vérifiés, effacés à l'exécution)
	Fields   []*StructField
	Line     int
}

func (*StructLiteral) expressionNode() {}
func (s *StructLiteral) String() string {
	parts := make([]string, len(s.Fields))
	for i, f := range s.Fields {
		parts[i] = f.Name + ": " + f.Value.String()
	}
	return fmt.Sprintf("%s{%s}", s.Name, strings.Join(parts, ", "))
}

// FieldAccess : `cible.champ`
type FieldAccess struct {
	Target Expression
	Field  string
	Line   int
	Take   bool // mode strict : s.f = push(s.f, x) — la valeur est retirée du champ
}

func (*FieldAccess) expressionNode()  {}
func (f *FieldAccess) String() string { return f.Target.String() + "." + f.Field }

// IndexExpression : `x[i]` — accès à un élément de tableau ou caractère d'une
// chaîne.
type IndexExpression struct {
	Left  Expression
	Index Expression
	Line  int
	Take  bool // mode strict : t[i] = push(t[i], x) — la valeur est retirée
}

func (*IndexExpression) expressionNode() {}
func (ix *IndexExpression) String() string {
	return fmt.Sprintf("%s[%s]", ix.Left.String(), ix.Index.String())
}

// PrefixExpression : `-x`, `!cond`
type PrefixExpression struct {
	Operator string
	Right    Expression
}

func (*PrefixExpression) expressionNode() {}
func (p *PrefixExpression) String() string {
	return fmt.Sprintf("(%s%s)", p.Operator, p.Right.String())
}

// InfixExpression : `a + b`, `x < y`
type InfixExpression struct {
	Left     Expression
	Operator string
	Right    Expression
}

func (*InfixExpression) expressionNode() {}
func (b *InfixExpression) String() string {
	return fmt.Sprintf("(%s %s %s)", b.Left.String(), b.Operator, b.Right.String())
}

// CallExpression : `nom(arg1, arg2)` — y compris le builtin `print`.
type CallExpression struct {
	Callee    string // nom de la fonction appelée
	Arguments []Expression
	Line      int
	Method    bool // écrit x.f(...) (appel de méthode : récepteur en 1er argument)
	Cache     LookupCache
}

// LookupCache : cache en ligne (rempli par l'interpréteur) de la position d'un
// nom dans la portée globale. Contenu opaque pour l'AST.
type LookupCache struct {
	Env any // portée globale à laquelle le cache se rapporte
	Idx int // position du nom, ou -1 s'il en est absent
	Ver int // version de la portée lors d'un échec (invalidé par un ajout)
}

func (*CallExpression) expressionNode() {}
func (c *CallExpression) String() string {
	parts := make([]string, len(c.Arguments))
	for i, a := range c.Arguments {
		parts[i] = a.String()
	}
	return fmt.Sprintf("%s(%s)", c.Callee, strings.Join(parts, ", "))
}
