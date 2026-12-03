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
	"json_str": types.String, "json_pretty": types.String, "equal": types.Bool, "date": types.String, "exec": types.String,
	"type_of": types.String, "type_name": types.String, "split": types.Array, "keys": types.Array,
	"range": types.Array, "read_lines": types.Array, "list_dir": types.Array, "cli_args": types.Array,
	"find_all": types.Array, "parallel_map": types.Array, "push": types.Array, "map": "map",
	"channel": "chan", "select": types.Array,
}

// copyType : valeur copiée (jamais déplacée) — scalaires, et canaux (poignées
// partagées par conception entre tâches).
// copyType : types copiés librement en mode strict. Les chaînes en font
// partie : immuables, leur « copie » partage le même texte (compteur).
func copyType(t types.Type) bool {
	return types.IsCopy(t) || t == types.String || strings.HasPrefix(string(t), "chan")
}

// mapValueType : type des valeurs d'une map typée map[K, V].
func mapValueType(t types.Type) (types.Type, bool) {
	s, ok := strings.CutPrefix(string(t), "map[")
	if !ok || !strings.HasSuffix(s, "]") {
		return "", false
	}
	s = strings.TrimSuffix(s, "]")
	depth := 0
	for i, ch := range s {
		switch ch {
		case '[':
			depth++
		case ']':
			depth--
		case ',':
			if depth == 0 {
				return types.Type(strings.TrimSpace(s[i+1:])), true
			}
		}
	}
	return "", false
}

// elemType : type des éléments d'un tableau typé array[T].
func elemType(t types.Type) (types.Type, bool) {
	s, ok := strings.CutPrefix(string(t), "array[")
	if !ok || !strings.HasSuffix(s, "]") {
		return "", false
	}
	return types.Type(strings.TrimSuffix(s, "]")), true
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
		if copyType(b.typ) || c.empty[string(b.typ)] { // struct sans champ (valeur d'enum) : rien à protéger
			return e, b.typ
		}
		if b.typ == types.Unknown && !b.borrowed && !b.ref && !outer && !b.pinned && b.frozenLine == 0 && c.lastUse[n] {
			b.st, b.movedLine = moved, n.Line // dernière utilisation : déplacée, pas copiée
			n.Moved = true
			return e, b.typ
		}
		if b.borrowed || b.ref || outer || b.pinned || b.typ == types.Unknown {
			return cloneOf(e, n.Line), b.typ // copie : on ne sort rien d'un emprunt (ni d'une globale lue ailleurs)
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
		if t := c.typeOf(e); copyType(t) {
			return e, t // élément ou champ copiable (type connu) : pas de copie
		}
		if fa, ok := e.(*ast.FieldAccess); ok && fa.Take {
			return e, types.Unknown // retirée du champ : pas de copie
		}
		if ie, ok := e.(*ast.IndexExpression); ok && ie.Take {
			return e, types.Unknown
		}
		return cloneOf(e, exprLine(e)), types.Unknown
	case *ast.BorrowExpression:
		c.useVar(n.Name, n.Line)
		c.errorf("line %d: a borrow cannot be stored or returned (ref %s)", n.Line, n.Name)
		return e, types.Unknown
	case *ast.CallExpression:
		c.analyzeCall(n)
		t := c.typeOf(n)
		if aliasBuiltins[n.Callee] && c.builtins[n.Callee] && !copyType(t) {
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

// --- dernière utilisation : déplacer au lieu de copier ------------------------
//
// Une variable de type inconnu passée à un nouveau propriétaire est copiée
// (son type pourrait être copiable et la variable réutilisée ensuite). À sa
// DERNIÈRE utilisation, la copie est inutile : elle est déplacée. Une lecture
// est la dernière si le nom n'apparaît plus ensuite dans la fonction (ordre du
// source), sans boucle entre sa déclaration et elle ; ou si elle est dans la
// valeur d'une affectation au même nom (x = f(x) : l'ancienne valeur meurt).
// Une variable utilisée par une closure ou une fonction locale n'en profite pas.

type occ struct {
	id     *ast.Identifier // lecture (nil : affectation qui remplace la valeur)
	loop   int             // profondeur de boucle de l'occurrence
	decl   int             // profondeur de boucle de la déclaration en vigueur
	assign int             // >0 : dans la valeur de l'affectation n° assign au même nom
	kill   int             // affectation n° kill (remplacement de la valeur)
}

// lastUses calcule les lectures « dernière utilisation » d'un corps de fonction.
func lastUses(params []*ast.Param, body []ast.Statement) map[*ast.Identifier]bool {
	occs := map[string][]occ{}
	captured := map[string]bool{}
	declDepth := map[string]int{}
	for _, p := range params {
		declDepth[p.Name] = 0
	}
	loop, nAssign := 0, 0
	inAssign := map[string]int{} // nom -> affectation dont on parcourt la valeur
	var expr func(e ast.Expression)
	var stmts func(list []ast.Statement)
	var capture func(list []ast.Statement)
	read := func(id *ast.Identifier) {
		occs[id.Name] = append(occs[id.Name], occ{id: id, loop: loop, decl: declDepth[id.Name], assign: inAssign[id.Name]})
	}
	use := func(name string) { // occurrence sans nœud (emprunt, cible) : empêche un déplacement avant
		occs[name] = append(occs[name], occ{loop: loop, decl: declDepth[name]})
	}
	// capture : tout nom vu dans une fonction imbriquée est exclu.
	var capE func(e ast.Expression)
	capE = func(e ast.Expression) {
		switch n := e.(type) {
		case *ast.Identifier:
			captured[n.Name] = true
		case *ast.BorrowExpression:
			captured[n.Name] = true
		case *ast.InfixExpression:
			capE(n.Left)
			capE(n.Right)
		case *ast.PrefixExpression:
			capE(n.Right)
		case *ast.IndexExpression:
			capE(n.Left)
			capE(n.Index)
		case *ast.FieldAccess:
			capE(n.Target)
		case *ast.CallExpression:
			for _, a := range n.Arguments {
				capE(a)
			}
		case *ast.ArrayLiteral:
			for _, x := range n.Elements {
				capE(x)
			}
		case *ast.StructLiteral:
			for _, f := range n.Fields {
				capE(f.Value)
			}
		case *ast.FunctionLiteral:
			capture(n.Body.Statements)
		}
	}
	capture = func(list []ast.Statement) {
		for _, s := range list {
			switch n := s.(type) {
			case *ast.VariableDeclaration:
				capE(n.Value)
			case *ast.AssignStatement:
				captured[n.Name] = true
				capE(n.Value)
			case *ast.FieldAssignStatement:
				capE(n.Target)
				capE(n.Value)
			case *ast.IndexAssignStatement:
				capE(n.Target)
				capE(n.Index)
				capE(n.Value)
			case *ast.ExpressionStatement:
				capE(n.Expression)
			case *ast.ReturnStatement:
				if n.Value != nil {
					capE(n.Value)
				}
			case *ast.IfStatement:
				capE(n.Condition)
				capture(n.Consequence.Statements)
				if n.Alternative != nil {
					capture(n.Alternative.Statements)
				}
			case *ast.WhileStatement:
				capE(n.Condition)
				capture(n.Body.Statements)
			case *ast.ForStatement:
				capE(n.Iterable)
				capture(n.Body.Statements)
			case *ast.TryStatement:
				capture(n.Body.Statements)
				capture(n.Handler.Statements)
			case *ast.SwitchStatement:
				capE(n.Subject)
				for _, cs := range n.Cases {
					for _, v := range cs.Values {
						capE(v)
					}
					capture(cs.Body.Statements)
				}
			case *ast.FunctionDeclaration:
				capture(n.Body.Statements)
			}
		}
	}
	expr = func(e ast.Expression) {
		switch n := e.(type) {
		case *ast.Identifier:
			read(n)
		case *ast.BorrowExpression:
			use(n.Name)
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
			capture(n.Body.Statements)
		}
	}
	block := func(list []ast.Statement, inLoop bool) {
		if inLoop {
			loop++
		}
		stmts(list)
		if inLoop {
			loop--
		}
	}
	stmts = func(list []ast.Statement) {
		for _, s := range list {
			switch n := s.(type) {
			case *ast.VariableDeclaration:
				expr(n.Value)
				declDepth[n.Name] = loop
				use(n.Name) // nouvelle valeur : la précédente n'est plus « lue ensuite »
			case *ast.AssignStatement:
				nAssign++
				k := nAssign
				saved := inAssign[n.Name]
				inAssign[n.Name] = k
				expr(n.Value)
				inAssign[n.Name] = saved
				occs[n.Name] = append(occs[n.Name], occ{loop: loop, decl: declDepth[n.Name], kill: k})
			case *ast.FieldAssignStatement:
				expr(n.Target)
				expr(n.Value)
			case *ast.IndexAssignStatement:
				expr(n.Target)
				expr(n.Index)
				expr(n.Value)
			case *ast.ExpressionStatement:
				expr(n.Expression)
			case *ast.ReturnStatement:
				if n.Value != nil {
					expr(n.Value)
				}
			case *ast.IfStatement:
				expr(n.Condition)
				block(n.Consequence.Statements, false)
				if n.Alternative != nil {
					block(n.Alternative.Statements, false)
				}
			case *ast.WhileStatement:
				loop++
				expr(n.Condition) // réévaluée à chaque tour
				loop--
				block(n.Body.Statements, true)
			case *ast.ForStatement:
				expr(n.Iterable)
				loop++
				declDepth[n.Var] = loop
				use(n.Var)
				stmts(n.Body.Statements)
				loop--
			case *ast.TryStatement:
				block(n.Body.Statements, false)
				if n.ErrVar != "" {
					declDepth[n.ErrVar] = loop
					use(n.ErrVar)
				}
				block(n.Handler.Statements, false)
			case *ast.SwitchStatement:
				expr(n.Subject)
				for _, cs := range n.Cases {
					for _, v := range cs.Values {
						expr(v)
					}
					block(cs.Body.Statements, false)
				}
			case *ast.FunctionDeclaration:
				use(n.Name)
				capture(n.Body.Statements)
			}
		}
	}
	stmts(body)
	last := map[*ast.Identifier]bool{}
	for name, list := range occs {
		if captured[name] {
			continue
		}
		for i, o := range list {
			if o.id == nil {
				continue
			}
			if i == len(list)-1 { // plus rien ensuite : sans boucle depuis la déclaration
				last[o.id] = o.loop <= o.decl
				continue
			}
			// x = f(x) : la lecture est suivie directement du remplacement.
			if o.assign > 0 && list[i+1].kill == o.assign {
				last[o.id] = true
			}
		}
	}
	return last
}

// markTake : pour s.f = push(s.f, x) (ou t[i] = push(t[i], x)), push peut
// prendre la valeur du conteneur (elle y est remplacée aussitôt) au lieu
// d'une copie : match marque le premier argument s'il désigne la même place.
func markTake(v ast.Expression, match func(ast.Expression) bool) {
	call, ok := v.(*ast.CallExpression)
	if !ok || call.Callee != "push" || len(call.Arguments) != 2 {
		return
	}
	match(call.Arguments[0])
}

// sameExpr : même place, sans effet de bord (variable, champ, indice simple).
func sameExpr(a, b ast.Expression) bool {
	switch x := a.(type) {
	case *ast.Identifier:
		y, ok := b.(*ast.Identifier)
		return ok && x.Name == y.Name
	case *ast.FieldAccess:
		y, ok := b.(*ast.FieldAccess)
		return ok && x.Field == y.Field && sameExpr(x.Target, y.Target)
	case *ast.IndexExpression:
		y, ok := b.(*ast.IndexExpression)
		return ok && sameExpr(x.Left, y.Left) && sameExpr(x.Index, y.Index)
	case *ast.IntegerLiteral:
		y, ok := b.(*ast.IntegerLiteral)
		return ok && x.Value == y.Value
	case *ast.StringLiteral:
		y, ok := b.(*ast.StringLiteral)
		return ok && x.Value == y.Value
	}
	return false
}

// --- extraction en lecture seule : pas de copie ---------------------------------
//
// var p = t[i] (ou s.f, ou get(m, k)) copie l'élément, pour qu'aucun partage ne
// soit observable. Si, dans la suite de la fonction, p n'est que LU (jamais
// modifié, déplacé, stocké ni capturé) et que le conteneur t n'est plus modifié
// (ni déplacé, ni capturé, ni modifié à travers une variable de boucle), le
// partage est invisible : la copie est omise. Seulement pour un conteneur
// local à la fonction.

type roCandidate struct {
	decl       *ast.VariableDeclaration
	p, r       string
	posP, posR int
	pure       bool // aucun appel opaque tant que p existe
}

// Valeurs de readOnlyDecls : sans copie si le conteneur est local (roLocal),
// ou quel qu'il soit (roAny : globale, code de premier niveau).
const (
	roLocal = 1
	roAny   = 2
)

// scheduling : builtins qui peuvent céder la main à une autre tâche ou
// exécuter du code utilisateur.
var scheduling = map[string]bool{
	"yield": true, "recv": true, "send": true, "select": true, "spawn": true,
	"parallel_map": true, "sleep": true,
}

// opaque : la suite d'instructions peut exécuter du code qui n'y figure pas
// (fonction utilisateur, méthode, closure, autre tâche) et donc modifier une
// globale.
func (c *Checker) opaque(list []ast.Statement) bool {
	found := false
	var e func(ast.Expression)
	var st func([]ast.Statement)
	e = func(x ast.Expression) {
		if found || x == nil {
			return
		}
		switch n := x.(type) {
		case *ast.CallExpression:
			if _, user := c.funcs[n.Callee]; user || !c.builtins[n.Callee] || n.Method || scheduling[n.Callee] {
				found = true
				return
			}
			for _, a := range n.Arguments {
				e(a)
			}
		case *ast.InfixExpression:
			e(n.Left)
			e(n.Right)
		case *ast.PrefixExpression:
			e(n.Right)
		case *ast.IndexExpression:
			e(n.Left)
			e(n.Index)
		case *ast.FieldAccess:
			e(n.Target)
		case *ast.ArrayLiteral:
			for _, y := range n.Elements {
				e(y)
			}
		case *ast.StructLiteral:
			for _, f := range n.Fields {
				e(f.Value)
			}
		}
	}
	st = func(l []ast.Statement) {
		for _, s := range l {
			if found {
				return
			}
			switch n := s.(type) {
			case *ast.VariableDeclaration:
				e(n.Value)
			case *ast.AssignStatement:
				e(n.Value)
			case *ast.FieldAssignStatement:
				e(n.Target)
				e(n.Value)
			case *ast.IndexAssignStatement:
				e(n.Target)
				e(n.Index)
				e(n.Value)
			case *ast.ExpressionStatement:
				e(n.Expression)
			case *ast.ReturnStatement:
				e(n.Value)
			case *ast.IfStatement:
				e(n.Condition)
				st(n.Consequence.Statements)
				if n.Alternative != nil {
					st(n.Alternative.Statements)
				}
			case *ast.WhileStatement:
				e(n.Condition)
				st(n.Body.Statements)
			case *ast.ForStatement:
				e(n.Iterable)
				st(n.Body.Statements)
			case *ast.TryStatement:
				st(n.Body.Statements)
				st(n.Handler.Statements)
			case *ast.SwitchStatement:
				e(n.Subject)
				for _, cs := range n.Cases {
					for _, v := range cs.Values {
						e(v)
					}
					st(cs.Body.Statements)
				}
			}
		}
	}
	st(list)
	return found
}

const (
	accRead = iota
	accConsume
	accMutate
	accDecl
)

func (c *Checker) readOnlyDecls(body []ast.Statement) map[*ast.VariableDeclaration]int {
	occs := map[string][]int{}
	captured := map[string]bool{}
	alias := map[string]string{} // variable de boucle -> conteneur parcouru
	var cands []roCandidate
	add := func(name string, mode int) {
		occs[name] = append(occs[name], mode)
		if r, ok := alias[name]; ok && mode == accMutate {
			occs[r] = append(occs[r], accMutate)
		}
	}
	var capS func([]ast.Statement)
	var capE func(ast.Expression)
	capE = func(e ast.Expression) {
		switch n := e.(type) {
		case *ast.Identifier:
			captured[n.Name] = true
		case *ast.BorrowExpression:
			captured[n.Name] = true
		case *ast.InfixExpression:
			capE(n.Left)
			capE(n.Right)
		case *ast.PrefixExpression:
			capE(n.Right)
		case *ast.IndexExpression:
			capE(n.Left)
			capE(n.Index)
		case *ast.FieldAccess:
			capE(n.Target)
		case *ast.CallExpression:
			for _, a := range n.Arguments {
				capE(a)
			}
		case *ast.ArrayLiteral:
			for _, x := range n.Elements {
				capE(x)
			}
		case *ast.StructLiteral:
			for _, f := range n.Fields {
				capE(f.Value)
			}
		case *ast.FunctionLiteral:
			capS(n.Body.Statements)
		}
	}
	capS = func(list []ast.Statement) {
		for _, s := range list {
			switch n := s.(type) {
			case *ast.VariableDeclaration:
				capE(n.Value)
			case *ast.AssignStatement:
				captured[n.Name] = true
				capE(n.Value)
			case *ast.FieldAssignStatement:
				capE(n.Target)
				capE(n.Value)
			case *ast.IndexAssignStatement:
				capE(n.Target)
				capE(n.Index)
				capE(n.Value)
			case *ast.ExpressionStatement:
				capE(n.Expression)
			case *ast.ReturnStatement:
				if n.Value != nil {
					capE(n.Value)
				}
			case *ast.IfStatement:
				capE(n.Condition)
				capS(n.Consequence.Statements)
				if n.Alternative != nil {
					capS(n.Alternative.Statements)
				}
			case *ast.WhileStatement:
				capE(n.Condition)
				capS(n.Body.Statements)
			case *ast.ForStatement:
				capE(n.Iterable)
				capS(n.Body.Statements)
			case *ast.TryStatement:
				capS(n.Body.Statements)
				capS(n.Handler.Statements)
			case *ast.SwitchStatement:
				capE(n.Subject)
				for _, cs := range n.Cases {
					for _, v := range cs.Values {
						capE(v)
					}
					capS(cs.Body.Statements)
				}
			case *ast.FunctionDeclaration:
				capS(n.Body.Statements)
			}
		}
	}
	var expr func(e ast.Expression, mode int)
	expr = func(e ast.Expression, mode int) {
		switch n := e.(type) {
		case *ast.Identifier:
			add(n.Name, mode)
		case *ast.BorrowExpression:
			if n.Mutable {
				add(n.Name, accMutate)
			} else {
				add(n.Name, accRead)
			}
		case *ast.InfixExpression:
			expr(n.Left, accRead)
			expr(n.Right, accRead)
		case *ast.PrefixExpression:
			expr(n.Right, accRead)
		case *ast.IndexExpression:
			expr(n.Left, accRead)
			expr(n.Index, accRead)
		case *ast.FieldAccess:
			expr(n.Target, accRead)
		case *ast.CallExpression:
			builtin := c.builtins[n.Callee] || n.Callee == "implements"
			for k, a := range n.Arguments {
				switch {
				case builtin && ownedArg(n.Callee, k):
					expr(a, accConsume)
				case builtin && n.Callee == "put" && k == 0:
					if r := rootVar(a); r != nil {
						add(r.Name, accMutate)
					}
					expr(a, accRead)
				case builtin:
					expr(a, accRead)
				case n.Method && k == 0:
					if ref, mut := c.receiverMode(n.Callee); ref && mut {
						expr(a, accMutate)
					} else if ref {
						expr(a, accRead)
					} else {
						expr(a, accConsume)
					}
				default:
					expr(a, accConsume)
				}
			}
		case *ast.ArrayLiteral:
			for _, x := range n.Elements {
				expr(x, accConsume)
			}
		case *ast.StructLiteral:
			for _, f := range n.Fields {
				expr(f.Value, accConsume)
			}
		case *ast.FunctionLiteral:
			capS(n.Body.Statements)
		}
	}
	var stmts func(list []ast.Statement)
	stmts = func(list []ast.Statement) {
		for i, s := range list {
			switch n := s.(type) {
			case *ast.VariableDeclaration:
				expr(n.Value, accConsume)
				var root *ast.Identifier
				switch v := n.Value.(type) {
				case *ast.IndexExpression, *ast.FieldAccess:
					root = rootVar(v)
				case *ast.CallExpression:
					if v.Callee == "get" && c.builtins["get"] && len(v.Arguments) == 2 {
						root = rootVar(v.Arguments[0])
					}
				}
				add(n.Name, accDecl)
				if root != nil && root.Name != n.Name {
					cands = append(cands, roCandidate{n, n.Name, root.Name, len(occs[n.Name]), len(occs[root.Name]),
						!c.opaque(list[i+1:])})
				}
			case *ast.AssignStatement:
				expr(n.Value, accConsume)
				add(n.Name, accMutate)
			case *ast.FieldAssignStatement:
				expr(n.Target, accRead)
				expr(n.Value, accConsume)
				if r := rootVar(n.Target); r != nil {
					add(r.Name, accMutate)
				}
			case *ast.IndexAssignStatement:
				expr(n.Target, accRead)
				expr(n.Index, accRead)
				expr(n.Value, accConsume)
				if r := rootVar(n.Target); r != nil {
					add(r.Name, accMutate)
				}
			case *ast.ExpressionStatement:
				expr(n.Expression, accConsume)
			case *ast.ReturnStatement:
				if n.Value != nil {
					expr(n.Value, accConsume)
				}
			case *ast.IfStatement:
				expr(n.Condition, accRead)
				stmts(n.Consequence.Statements)
				if n.Alternative != nil {
					stmts(n.Alternative.Statements)
				}
			case *ast.WhileStatement:
				expr(n.Condition, accRead)
				stmts(n.Body.Statements)
			case *ast.ForStatement:
				expr(n.Iterable, accRead)
				if r := rootVar(n.Iterable); r != nil {
					alias[n.Var] = r.Name
				}
				add(n.Var, accDecl)
				stmts(n.Body.Statements)
				delete(alias, n.Var)
			case *ast.TryStatement:
				stmts(n.Body.Statements)
				stmts(n.Handler.Statements)
			case *ast.SwitchStatement:
				expr(n.Subject, accRead)
				for _, cs := range n.Cases {
					for _, v := range cs.Values {
						expr(v, accRead)
					}
					stmts(cs.Body.Statements)
				}
			case *ast.FunctionDeclaration:
				add(n.Name, accDecl)
				capS(n.Body.Statements)
			}
		}
	}
	stmts(body)
	ok := map[*ast.VariableDeclaration]int{}
	for _, cd := range cands {
		if captured[cd.p] || captured[cd.r] {
			continue
		}
		good := true
		for _, m := range occs[cd.p][cd.posP:] {
			if m == accConsume || m == accMutate {
				good = false
			}
		}
		for _, m := range occs[cd.r][cd.posR:] {
			if m == accConsume || m == accMutate {
				good = false
			}
		}
		if good {
			ok[cd.decl] = roLocal
			if cd.pure {
				ok[cd.decl] = roAny
			}
		}
	}
	return ok
}

// localRoot : le conteneur d'une extraction est une variable de la fonction
// en cours (pas une globale ni une capture).
func (c *Checker) localRoot(e ast.Expression) bool {
	var root *ast.Identifier
	switch v := e.(type) {
	case *ast.IndexExpression, *ast.FieldAccess:
		root = rootVar(v)
	case *ast.CallExpression:
		if len(v.Arguments) > 0 {
			root = rootVar(v.Arguments[0])
		}
	}
	if root == nil || c.funcScope == nil {
		return false
	}
	b, outer := c.resolveOuter(root.Name)
	return b != nil && !outer
}
