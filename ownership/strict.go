package ownership

// Mode strict (option -strict) : la propriété est UNIQUE pour toute valeur
// non copiable — chaîne, tableau, map, struct, closure. Plus aucun partage
// n'est observable entre deux variables, ce qui permet de libérer la mémoire
// à la compilation (sans GC).
//
// Règles (en plus du mode normal) :
//   - affecter, passer par valeur, renvoyer, stocker une variable dont le type
//     est connu et non copiable la DÉPLACE ;
//   - quand le type n'est pas connu à la compilation (élément de tableau, champ,
//     paramètre non typé...), la valeur est COPIÉE (clone implicite inséré
//     dans l'arbre) : la source reste valable, sans partage ;
//   - extraire d'un conteneur (t[i], s.champ, get, reverse, slice, sort), lire
//     une variable de boucle, un paramètre ref, ou une globale depuis une
//     fonction donne une copie (ce sont des emprunts : on n'en sort rien) ;
//   - un emprunt (ref x) ne peut être ni stocké ni renvoyé ;
//   - closure : une variable qu'elle modifie lui est transférée (inutilisable
//     ensuite à l'extérieur) ; une variable qu'elle lit ne peut plus être
//     modifiée à l'extérieur ;
//   - x.m(...) emprunte x quand la méthode a un récepteur ref / ref mut.

import (
	"sort"
	"strings"

	"hafizbkrcompiler/ast"
	"hafizbkrcompiler/types"
)

// NewStrict crée un vérificateur en mode strict. Il RÉÉCRIT le programme
// (copies implicites, emprunts des récepteurs) : à appeler avant l'exécution.
func NewStrict() *Checker {
	c := New()
	c.Strict = true
	return c
}

// aliasBuiltins : builtins dont le résultat partage des valeurs avec leurs
// arguments (éléments) : copié quand il change de propriétaire.
var aliasBuiltins = map[string]bool{"get": true, "reverse": true, "slice": true, "sort": true}

// ownedArgs : arguments que certains builtins prennent (déplacés).
func ownedArg(callee string, k int) bool {
	switch callee {
	case "send":
		return k == 1
	case "spawn":
		return k >= 1
	case "push":
		return k <= 1
	case "put": // put(m, k, v) modifie m en place : v y est déplacée
		return k == 2
	}
	return false
}

// builtinType : type du résultat des builtins (juste assez pour Copy / Move).
var builtinType = map[string]types.Type{
	"len": types.Int, "int": types.Int, "ord": types.Int, "now": types.Int, "random_int": types.Int,
	"floor": types.Int, "ceil": types.Int, "round": types.Int, "float": types.Float, "sqrt": types.Float,
	"pow": types.Float, "random": types.Float, "contains": types.Bool, "has": types.Bool,
	"exists": types.Bool, "match": types.Bool, "matches": types.Bool, "starts_with": types.Bool,
	"ends_with": types.Bool, "is_dir": types.Bool, "str": types.String, "upper": types.String,
	"lower": types.String, "trim": types.String, "join": types.String, "replace": types.String,
	"repeat": types.String, "chr": types.String, "format": types.String, "read_file": types.String,
	"json_str": types.String, "json_pretty": types.String, "date": types.String, "exec": types.String,
	"type_of": types.String, "type_name": types.String, "split": types.Array, "keys": types.Array,
	"range": types.Array, "read_lines": types.Array, "list_dir": types.Array, "cli_args": types.Array,
	"find_all": types.Array, "parallel_map": types.Array, "push": types.Array, "map": "map",
	"channel": "chan", "select": types.Array,
}

// copyType : valeur copiée (jamais déplacée) — scalaires, et canaux (poignées
// partagées par conception entre tâches).
func copyType(t types.Type) bool {
	return types.IsCopy(t) || strings.HasPrefix(string(t), "chan")
}

func cloneOf(e ast.Expression, line int) ast.Expression {
	return &ast.CallExpression{Callee: "clone", Arguments: []ast.Expression{e}, Line: line}
}

func exprLine(e ast.Expression) int {
	switch n := e.(type) {
	case *ast.Identifier:
		return n.Line
	case *ast.IndexExpression:
		return n.Line
	case *ast.FieldAccess:
		return n.Line
	case *ast.CallExpression:
		return n.Line
	}
	return 0
}

// resolveOuter trouve une variable et indique si elle est extérieure à la
// fonction en cours (globale vue d'une fonction, ou capturée par une closure).
func (c *Checker) resolveOuter(name string) (*binding, bool) {
	inside := c.funcScope != nil
	for s := c.cur; s != nil; s = s.outer {
		if b, ok := s.vars[name]; ok {
			return b, c.funcScope != nil && !inside
		}
		if s == c.funcScope {
			inside = false
		}
	}
	return nil, false
}

// own : e change de propriétaire (déclaration, affectation, retour, argument
// par valeur, élément stocké). Renvoie l'expression, éventuellement entourée
// d'un clone, et son type.
func (c *Checker) own(e ast.Expression) (ast.Expression, types.Type) {
	if !c.Strict {
		return e, c.consume(e)
	}
	switch n := e.(type) {
	case *ast.Identifier:
		b, outer := c.resolveOuter(n.Name)
		if b == nil {
			return e, types.Unknown // fonction de premier niveau, ou inconnu
		}
		c.useVar(n.Name, n.Line)
		if copyType(b.typ) {
			return e, b.typ
		}
		if b.borrowed || b.ref || outer || b.typ == types.Unknown {
			return cloneOf(e, n.Line), b.typ // copie : on ne sort rien d'un emprunt
		}
		if b.frozenLine > 0 {
			c.errorf("line %d: cannot move '%s': it is captured by a closure (line %d)", n.Line, n.Name, b.frozenLine)
			return e, b.typ
		}
		b.st, b.movedLine = moved, n.Line
		n.Moved = true
		return e, b.typ
	case *ast.IndexExpression, *ast.FieldAccess:
		c.read(e)
		return cloneOf(e, exprLine(e)), types.Unknown
	case *ast.BorrowExpression:
		c.useVar(n.Name, n.Line)
		c.errorf("line %d: a borrow cannot be stored or returned (ref %s)", n.Line, n.Name)
		return e, types.Unknown
	case *ast.CallExpression:
		c.analyzeCall(n)
		t := c.typeOf(n)
		if aliasBuiltins[n.Callee] && c.builtins[n.Callee] {
			return cloneOf(e, n.Line), t
		}
		return e, t
	case *ast.ArrayLiteral:
		for k, el := range n.Elements {
			n.Elements[k], _ = c.own(el)
		}
		return e, types.Array
	case *ast.StructLiteral:
		for _, f := range n.Fields {
			f.Value, _ = c.own(f.Value)
		}
		return e, types.Type(n.Name)
	case *ast.FunctionLiteral:
		c.checkLambda(n)
		return e, types.Func
	}
	c.read(e)
	return e, c.typeOf(e)
}

// rootVar : variable modifiée par une affectation à t[i] / s.f (ou nil).
func rootVar(e ast.Expression) *ast.Identifier {
	for {
		switch n := e.(type) {
		case *ast.Identifier:
			return n
		case *ast.IndexExpression:
			e = n.Left
		case *ast.FieldAccess:
			e = n.Target
		default:
			return nil
		}
	}
}

// checkModify : une variable lue par une closure ne peut plus être modifiée.
func (c *Checker) checkModify(name string, line int) {
	if !c.Strict {
		return
	}
	if b := c.resolve(name); b != nil && b.frozenLine > 0 {
		c.errorf("line %d: cannot modify '%s': it is captured by a closure (line %d)", line, name, b.frozenLine)
	}
}

// receiverMode : mode du récepteur des méthodes `name` ("" : par valeur).
func (c *Checker) receiverMode(name string) (ref, mut bool) {
	if s, ok := c.funcs[name]; ok && len(s.params) > 0 && s.params[0].ref {
		return true, s.params[0].mut // fonction ordinaire appelée en x.f(...)
	}
	for fname, s := range c.funcs {
		if strings.HasSuffix(fname, "__"+name) && len(s.params) > 0 && s.params[0].ref {
			return true, s.params[0].mut
		}
	}
	return false, false
}

// freeVars : variables extérieures utilisées par une closure, et celles
// qu'elle modifie (affectation directe ou d'un élément / champ).
func (c *Checker) freeVars(fn *ast.FunctionLiteral) (used, assigned map[string]int) {
	used, assigned = map[string]int{}, map[string]int{}
	local := map[string]bool{}
	for _, p := range fn.Parameters {
		local[p.Name] = true
	}
	var expr func(e ast.Expression)
	var stmts func(list []ast.Statement)
	note := func(name string, line int, m map[string]int) {
		if !local[name] && c.resolve(name) != nil {
			if _, ok := m[name]; !ok {
				m[name] = line
			}
		}
	}
	expr = func(e ast.Expression) {
		switch n := e.(type) {
		case *ast.Identifier:
			note(n.Name, n.Line, used)
		case *ast.BorrowExpression:
			note(n.Name, n.Line, used)
			if n.Mutable {
				note(n.Name, n.Line, assigned)
			}
		case *ast.InfixExpression:
			expr(n.Left)
			expr(n.Right)
		case *ast.PrefixExpression:
			expr(n.Right)
		case *ast.IndexExpression:
			expr(n.Left)
			expr(n.Index)
		case *ast.FieldAccess:
			expr(n.Target)
		case *ast.CallExpression:
			for _, a := range n.Arguments {
				expr(a)
			}
		case *ast.ArrayLiteral:
			for _, x := range n.Elements {
				expr(x)
			}
		case *ast.StructLiteral:
			for _, f := range n.Fields {
				expr(f.Value)
			}
		case *ast.FunctionLiteral:
			stmts(n.Body.Statements)
		}
	}
	stmts = func(list []ast.Statement) {
		for _, s := range list {
			switch n := s.(type) {
			case *ast.VariableDeclaration:
				expr(n.Value)
				local[n.Name] = true
			case *ast.AssignStatement:
				expr(n.Value)
				note(n.Name, n.Line, used)
				note(n.Name, n.Line, assigned)
			case *ast.FieldAssignStatement:
				expr(n.Target)
				expr(n.Value)
				if r := rootVar(n.Target); r != nil {
					note(r.Name, n.Line, assigned)
				}
			case *ast.IndexAssignStatement:
				expr(n.Target)
				expr(n.Index)
				expr(n.Value)
				if r := rootVar(n.Target); r != nil {
					note(r.Name, n.Line, assigned)
				}
			case *ast.ExpressionStatement:
				expr(n.Expression)
			case *ast.ReturnStatement:
				if n.Value != nil {
					expr(n.Value)
				}
			case *ast.IfStatement:
				expr(n.Condition)
				stmts(n.Consequence.Statements)
				if n.Alternative != nil {
					stmts(n.Alternative.Statements)
				}
			case *ast.WhileStatement:
				expr(n.Condition)
				stmts(n.Body.Statements)
			case *ast.ForStatement:
				expr(n.Iterable)
				local[n.Var] = true
				stmts(n.Body.Statements)
			case *ast.TryStatement:
				stmts(n.Body.Statements)
				stmts(n.Handler.Statements)
			case *ast.SwitchStatement:
				expr(n.Subject)
				for _, cs := range n.Cases {
					stmts(cs.Body.Statements)
				}
			case *ast.FunctionDeclaration:
				local[n.Name] = true
				stmts(n.Body.Statements)
			}
		}
	}
	stmts(fn.Body.Statements)
	return used, assigned
}

func sortedKeys(m map[string]int) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
