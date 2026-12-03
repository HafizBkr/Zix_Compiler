// Package ownership implémente l'analyse de propriété (ownership) de Zix :
// le cœur « façon Rust », sans lifetimes.
//
// Modèle :
//   - Chaque valeur d'un type Move (string, array) a UN unique propriétaire.
//   - Lier une telle valeur à une autre variable, ou la passer à une fonction
//     utilisateur, TRANSFÈRE la propriété (« move ») : la source devient invalide.
//   - Lire une variable déplacée est une erreur de compilation.
//   - Réaffecter une variable déplacée la réactive (nouveau propriétaire).
//   - Les types Copy (int, bool) ne sont jamais déplacés.
//
// Emprunts : `ref x` (partagé) et `ref mut x` (mutable, exclusif) permettent
// d'utiliser une valeur sans en transférer la propriété. Ils sont vérifiés à
// l'échelle de l'appel (pas de lifetimes).
//
// Simplification assumée vs Rust : le builtin `print` INSPECTE ses arguments
// sans en prendre la propriété (emprunt implicite). Les fonctions utilisateur,
// elles, prennent la propriété de leurs arguments de type Move (sauf paramètres
// `ref`/`ref mut`).
//
// Cette passe est volontairement séparée du type-checker, exactement comme Rust
// sépare le type checking du borrow checking.
package ownership

import (
	"fmt"

	"hafizbkrcompiler/ast"
	"hafizbkrcompiler/types"
)

// state est l'état de propriété d'une variable à un point du programme.
type state int

const (
	live  state = iota // la variable possède une valeur valide
	moved              // la valeur a été déplacée ailleurs : lecture interdite
)

// binding décrit une variable vivante dans une portée.
type binding struct {
	typ        types.Type
	st         state
	movedLine  int  // ligne du déplacement (pour le message d'erreur)
	ref        bool // le binding est un paramètre référence (ref T ou ref mut T)
	refMut     bool // ... et il est mutable (ref mut T)
	borrowed   bool // strict : variable de boucle (emprunte un élément)
	frozenLine int  // strict : lue par une closure (ligne) : plus modifiable
	reported   int  // déplacement (ligne) déjà signalé : une seule erreur par déplacement
	pinned     bool // strict : globale lue par une fonction, jamais déplacée (copiée)
}

// scope est une portée lexicale chaînée (pas de shadowing dans cette version).
type scope struct {
	vars  map[string]*binding
	outer *scope
}

// paramInfo décrit un paramètre pour les contrôles d'emprunt.
type paramInfo struct {
	typ    types.Type
	ref    bool
	mut    bool
	borrow bool // strict : seulement lu, emprunté à l'appel (voir borrow.go)
}

// sig est la signature d'une fonction : paramètres et type de retour.
type sig struct {
	params []paramInfo
	ret    types.Type
}

// Checker exécute l'analyse d'ownership sur un programme.
type Checker struct {
	Strict    bool                             // mode strict (voir strict.go)
	lastUse   map[*ast.Identifier]bool         // strict : lectures « dernière utilisation »
	roDecl    map[*ast.VariableDeclaration]int // strict : extractions en lecture seule
	funcScope *scope                           // portée des paramètres de la fonction en cours (nil : programme)
	cur       *scope
	funcs     map[string]sig
	fieldTyps map[string]map[string]types.Type // structure -> champ -> type annoté
	typeParms map[string][]string              // struct générique -> paramètres de type
	fnReads   map[string]bool                  // strict : noms utilisés dans les fonctions
	empty     map[string]bool                  // structs sans champ (valeurs d'enum) : copiables
	builtins  map[string]bool
	errors    []string
}

// New crée un vérificateur d'ownership.
func New() *Checker {
	return &Checker{
		funcs:     map[string]sig{},
		fieldTyps: map[string]map[string]types.Type{},
		builtins: map[string]bool{
			"print": true, "len": true, "push": true, "slice": true,
			"map": true, "put": true, "get": true, "has": true, "keys": true, "read_file": true,
			"str": true, "int": true, "float": true, "upper": true, "lower": true, "trim": true,
			"split": true, "join": true, "contains": true, "replace": true,
			"write_file": true, "read_lines": true, "input": true,
			"cli_args": true, "abs": true, "min": true, "max": true, "range": true,
			"reverse": true, "sort": true, "repeat": true, "ord": true, "chr": true,
			"sqrt": true, "floor": true, "ceil": true, "round": true, "pow": true,
			"random": true, "random_int": true, "now": true, "getenv": true, "exit": true,
			"format": true, "json_parse": true, "json_str": true,
			"exists": true, "list_dir": true, "match": true, "find_all": true, "http_get": true,
			"type_of": true, "type_name": true, "select": true, "parallel_map": true, "clone": true, "try_int": true, "try_float": true, "spawn": true, "channel": true, "send": true, "recv": true, "close": true, "yield": true, "starts_with": true, "ends_with": true, "is_dir": true, "matches": true, "json_pretty": true, "equal": true, "raise": true, "exec": true, "date": true, "sleep": true,
			"path_join": true, "path_base": true, "path_dir": true, "path_ext": true,
			"mkdir": true, "remove": true, "date_format": true, "parse_flags": true,
		},
	}
}

// Errors renvoie les violations détectées.
func (c *Checker) Errors() []string { return c.errors }

// Check analyse le programme ; renvoie true s'il respecte les règles d'ownership.
func (c *Checker) Check(prog *ast.Program) bool {
	// Pré-passe : enregistrer les signatures des fonctions top-level
	// (permet d'appeler une fonction définie plus bas).
	var fns []*ast.FunctionDeclaration
	for _, stmt := range prog.Statements {
		switch s := stmt.(type) {
		case *ast.FunctionDeclaration:
			c.registerFunc(s)
			fns = append(fns, s)
		case *ast.StructDeclaration:
			ft := map[string]types.Type{}
			for k, f := range s.Fields {
				if k < len(s.FieldTypes) && s.FieldTypes[k] != "" {
					ft[f] = types.Type(s.FieldTypes[k])
				}
			}
			c.fieldTyps[s.Name] = ft
			if len(s.TypeParams) > 0 {
				if c.typeParms == nil {
					c.typeParms = map[string][]string{}
				}
				c.typeParms[s.Name] = s.TypeParams
			}
			if len(s.Fields) == 0 {
				if c.empty == nil {
					c.empty = map[string]bool{}
				}
				c.empty[s.Name] = true
			}
		}
	}
	if c.Strict {
		c.inferBorrows(fns)
		c.fnReads = map[string]bool{}
		for _, fn := range fns {
			// Un paramètre masque la globale de même nom : func f(p P)
			// ne lit pas la globale p.
			names := map[string]bool{}
			capturedNames(fn.Body.Statements, names)
			for _, p := range fn.Parameters {
				delete(names, p.Name)
			}
			for n := range names {
				c.fnReads[n] = true
			}
		}
	}
	c.push()
	if c.Strict {
		var top []ast.Statement
		for _, s := range prog.Statements {
			if _, ok := s.(*ast.FunctionDeclaration); !ok {
				top = append(top, s)
			}
		}
		c.lastUse = lastUses(nil, top)
		c.roDecl = c.readOnlyDecls(top)
	}
	for _, stmt := range prog.Statements {
		c.stmt(stmt)
	}
	c.pop()
	return len(c.errors) == 0
}

func (c *Checker) registerFunc(fn *ast.FunctionDeclaration) {
	s := sig{ret: types.Type(fn.ReturnType)}
	if fn.ReturnType == "" {
		s.ret = types.Unknown
	}
	for _, p := range fn.Parameters {
		s.params = append(s.params, paramInfo{typ: types.ParamType(p.Type), ref: p.Ref, mut: p.Mut})
	}
	c.funcs[fn.Name] = s
}

// ---------------------------------------------------------------------------
// Gestion des portées
// ---------------------------------------------------------------------------

func (c *Checker) push() { c.cur = &scope{vars: map[string]*binding{}, outer: c.cur} }
func (c *Checker) pop()  { c.cur = c.cur.outer }

func (c *Checker) define(name string, t types.Type) {
	b := &binding{typ: t, st: live}
	if c.Strict && c.funcScope == nil && c.cur.outer == nil && c.fnReads[name] {
		b.pinned = true // une fonction la lit : la déplacer la viderait pour elle
	}
	c.cur.vars[name] = b
}

func (c *Checker) resolve(name string) *binding {
	for s := c.cur; s != nil; s = s.outer {
		if b, ok := s.vars[name]; ok {
			return b
		}
	}
	return nil
}

func (c *Checker) errorf(format string, args ...any) {
	c.errors = append(c.errors, fmt.Sprintf(format, args...))
}

// ---------------------------------------------------------------------------
// Analyse des instructions
// ---------------------------------------------------------------------------

func (c *Checker) stmt(s ast.Statement) {
	switch n := s.(type) {
	case *ast.VariableDeclaration:
		if c.Strict && (c.roDecl[n] == roAny || c.roDecl[n] == roLocal && c.localRoot(n.Value)) {
			c.read(n.Value) // lue seulement, conteneur inchangé : partage invisible
			c.define(n.Name, types.Unknown)
			c.cur.vars[n.Name].borrowed = true
			break
		}
		var t types.Type
		n.Value, t = c.own(n.Value)
		if n.Type != "" {
			t = types.Type(n.Type) // type annoté
		}
		c.define(n.Name, t)
	case *ast.AssignStatement:
		c.checkModify(n.Name, n.Line)
		n.Value, _ = c.own(n.Value)
		if b := c.resolve(n.Name); b != nil {
			if b.ref && !b.refMut {
				c.errorf("line %d: cannot modify '%s' through a non-mutable reference (use 'ref mut')", n.Line, n.Name)
			}
			b.st = live // la réaffectation réactive la variable
		}
	case *ast.ReturnStatement:
		if n.Value != nil {
			n.Value, _ = c.own(n.Value) // la valeur de retour quitte la fonction (move)
		}
	case *ast.ExpressionStatement:
		c.own(n.Expression)
	case *ast.FunctionDeclaration:
		c.checkFunctionBody(n)
	case *ast.IfStatement:
		c.read(n.Condition)
		c.checkIf(n)
	case *ast.WhileStatement:
		c.checkWhile(n)
	case *ast.ForStatement:
		c.checkFor(n)
	case *ast.TryStatement:
		c.block(n.Body)
		c.push()
		if n.ErrVar != "" {
			c.define(n.ErrVar, types.String)
		}
		for _, s := range n.Handler.Statements {
			c.stmt(s)
		}
		c.pop()
	case *ast.SwitchStatement:
		c.read(n.Subject)
		c.checkSwitch(n)
	case *ast.FieldAssignStatement:
		if r := rootVar(n.Target); r != nil {
			c.checkModify(r.Name, n.Line)
		}
		c.read(n.Target)
		if c.Strict {
			markTake(n.Value, func(e ast.Expression) bool {
				fa, ok := e.(*ast.FieldAccess)
				if ok && fa.Field == n.Field && sameExpr(fa.Target, n.Target) {
					fa.Take = true
				}
				return ok && fa.Take
			})
			n.Value, _ = c.own(n.Value) // stockée dans le struct : déplacée
		} else {
			c.read(n.Value)
		}
	case *ast.IndexAssignStatement:
		if r := rootVar(n.Target); r != nil {
			c.checkModify(r.Name, n.Line)
		}
		c.read(n.Target)
		c.read(n.Index)
		if c.Strict {
			markTake(n.Value, func(e ast.Expression) bool {
				ie, ok := e.(*ast.IndexExpression)
				if ok && sameExpr(ie.Left, n.Target) && sameExpr(ie.Index, n.Index) {
					ie.Take = true
				}
				return ok && ie.Take
			})
		}
		n.Value, _ = c.own(n.Value) // la valeur stockée est déplacée dans le conteneur
	case *ast.StructDeclaration, *ast.EnumDeclaration, *ast.ImportStatement:
		// Déclarations de type / import : rien à vérifier côté ownership.
	}
}

// checkFor applique la même règle anti-déplacement que les boucles while : on ne
// peut pas déplacer une variable extérieure dans le corps. La variable de boucle
// est une liaison fraîche à chaque tour.
func (c *Checker) checkFor(n *ast.ForStatement) {
	c.read(n.Iterable)
	snap := c.snapshot()
	c.push()
	vt := types.Unknown
	if el, ok := elemType(c.typeOf(n.Iterable)); ok && c.Strict {
		vt = el // tableau typé : type des éléments
	}
	c.define(n.Var, vt)
	c.cur.vars[n.Var].borrowed = c.Strict // emprunte l'élément courant
	for _, s := range n.Body.Statements {
		c.stmt(s)
	}
	c.pop()
	for b, info := range snap {
		if info.st == live && b.st == moved {
			c.errorf("line %d: an owned value is moved inside a loop (it would be reused on the next iteration)", n.Line)
		}
	}
	c.restore(snap)
}

// checkWhile interdit de déplacer une variable extérieure dans le corps d'une
// boucle : comme le corps peut se répéter, une seconde itération lirait une
// valeur déjà déplacée (use-after-move). Les variables déclarées DANS la boucle
// sont fraîches à chaque tour, donc permises.
func (c *Checker) checkWhile(n *ast.WhileStatement) {
	c.read(n.Condition)
	snap := c.snapshot()
	c.block(n.Body)
	for b, info := range snap {
		if info.st == live && b.st == moved {
			c.errorf("line %d: an owned value is moved inside a loop (it would be reused on the next iteration)", n.Line)
		}
	}
	c.restore(snap) // l'état après la boucle reste celui d'avant
}

func (c *Checker) checkFunctionBody(fn *ast.FunctionDeclaration) {
	if _, ok := c.funcs[fn.Name]; !ok {
		c.registerFunc(fn)
		if c.Strict {
			c.inferBorrows([]*ast.FunctionDeclaration{fn})
		}
	}
	savedFn, savedLast, savedRO := c.funcScope, c.lastUse, c.roDecl
	defer func() { c.funcScope, c.lastUse, c.roDecl = savedFn, savedLast, savedRO }()
	if c.Strict {
		c.lastUse = lastUses(fn.Parameters, fn.Body.Statements)
		c.roDecl = c.readOnlyDecls(fn.Body.Statements)
	}
	c.push()
	c.funcScope = c.cur
	for k, p := range fn.Parameters {
		if p.Ref {
			// Une référence est Copy (jamais déplacée) ; on note sa mutabilité.
			b := &binding{typ: types.Unknown, st: live, ref: true, refMut: p.Mut}
			c.cur.vars[p.Name] = b
		} else {
			c.define(p.Name, types.ParamType(p.Type)) // paramètre possédé
			if s := c.funcs[fn.Name]; c.Strict && k < len(s.params) && s.params[k].borrow {
				c.cur.vars[p.Name].borrowed = true // seulement lu : emprunté à l'appelant
			}
		}
	}
	for _, s := range fn.Body.Statements {
		c.stmt(s)
	}
	c.pop()
}

// returns indique si un bloc se termine par `return` : la branche quitte alors
// la fonction, et ses déplacements ne peuvent pas être observés après le
// if / switch (retour anticipé). Ce n'est PAS le cas de break / continue, qui
// continuent l'exécution après la boucle avec la variable déplacée.
func returns(b *ast.BlockStatement) bool {
	if b == nil || len(b.Statements) == 0 {
		return false
	}
	_, ok := b.Statements[len(b.Statements)-1].(*ast.ReturnStatement)
	return ok
}

// branchState : état de chaque variable à la sortie d'une branche.
type branchState map[*binding]snapInfo

func (c *Checker) capture(snap map[*binding]*snapInfo) branchState {
	res := branchState{}
	for b := range snap {
		res[b] = snapInfo{st: b.st, movedLine: b.movedLine}
	}
	return res
}

// merge fusionne les branches qui continuent après l'instruction : une variable
// est déplacée si elle l'est dans au moins l'une d'elles (conservateur, comme
// Rust). La ligne retenue est celle de la première branche qui la déplace.
func (c *Checker) merge(snap map[*binding]*snapInfo, branches []branchState) {
	c.restore(snap)
	for b := range snap {
		for _, br := range branches {
			if br[b].st == moved {
				b.st = moved
				b.movedLine = br[b].movedLine
				break
			}
		}
	}
}

// checkIf analyse les deux branches puis fusionne celles qui continuent.
func (c *Checker) checkIf(n *ast.IfStatement) {
	snap := c.snapshot()
	var live []branchState

	c.block(n.Consequence)
	if !returns(n.Consequence) {
		live = append(live, c.capture(snap))
	}
	c.restore(snap)
	if n.Alternative != nil {
		c.block(n.Alternative)
		if !returns(n.Alternative) {
			live = append(live, c.capture(snap))
		}
	} else {
		live = append(live, c.capture(snap)) // pas de else : on continue tel quel
	}
	c.merge(snap, live)
}

// checkSwitch : les branches d'un switch sont exclusives. Chacune est analysée
// à partir du même état, puis on fusionne celles qui continuent (sans default,
// le cas « aucune branche » continue aussi, avec l'état d'avant).
func (c *Checker) checkSwitch(n *ast.SwitchStatement) {
	snap := c.snapshot()
	var live []branchState
	hasDefault := false
	for _, cs := range n.Cases {
		c.restore(snap)
		if len(cs.Values) == 0 {
			hasDefault = true
		}
		for _, v := range cs.Values {
			c.read(v)
		}
		c.block(cs.Body)
		if !returns(cs.Body) {
			live = append(live, c.capture(snap))
		}
	}
	if !hasDefault {
		c.restore(snap)
		live = append(live, c.capture(snap))
	}
	c.merge(snap, live)
}

// checkLambda analyse le corps d'une fonction anonyme (comme une fonction).
func (c *Checker) checkLambda(n *ast.FunctionLiteral) {
	var used, assigned map[string]int
	if c.Strict {
		used, assigned = c.freeVars(n)
	}
	savedFn, savedLast, savedRO := c.funcScope, c.lastUse, c.roDecl
	if c.Strict {
		c.lastUse = lastUses(n.Parameters, n.Body.Statements)
		c.roDecl = c.readOnlyDecls(n.Body.Statements)
	}
	c.push()
	c.funcScope = c.cur
	for _, p := range n.Parameters {
		if p.Ref {
			c.cur.vars[p.Name] = &binding{typ: types.Unknown, st: live, ref: true, refMut: p.Mut}
		} else {
			c.define(p.Name, types.ParamType(p.Type))
		}
	}
	for _, s := range n.Body.Statements {
		c.stmt(s)
	}
	c.pop()
	c.funcScope, c.lastUse, c.roDecl = savedFn, savedLast, savedRO
	// Captures (strict) : ce que la closure modifie lui est transféré ; ce
	// qu'elle lit ne peut plus être modifié à l'extérieur.
	for _, name := range sortedKeys(assigned) { // ordre fixe (messages identiques à check.zix)
		if b := c.resolve(name); b != nil && !b.ref {
			if b.frozenLine > 0 {
				c.errorf("line %d: cannot modify '%s': it is captured by a closure (line %d)", n.Line, name, b.frozenLine)
			}
			b.st, b.movedLine = moved, n.Line
		}
	}
	for _, name := range sortedKeys(used) {
		if _, ok := assigned[name]; ok {
			continue
		}
		if b := c.resolve(name); b != nil && b.frozenLine == 0 {
			b.frozenLine = n.Line
		}
	}
}

func (c *Checker) block(b *ast.BlockStatement) {
	c.push()
	for _, s := range b.Statements {
		c.stmt(s)
	}
	c.pop()
}

// ---------------------------------------------------------------------------
// Snapshot / restore pour la fusion de branches
// ---------------------------------------------------------------------------

type snapInfo struct {
	st        state
	movedLine int
}

// snapshot mémorise l'état de toutes les variables visibles (chaîne de portées).
func (c *Checker) snapshot() map[*binding]*snapInfo {
	snap := map[*binding]*snapInfo{}
	for s := c.cur; s != nil; s = s.outer {
		for _, b := range s.vars {
			snap[b] = &snapInfo{st: b.st, movedLine: b.movedLine}
		}
	}
	return snap
}

func (c *Checker) restore(snap map[*binding]*snapInfo) {
	for b, info := range snap {
		b.st = info.st
		b.movedLine = info.movedLine
	}
}

// ---------------------------------------------------------------------------
// Analyse des expressions : read (non consommant) vs consume (transfert)
// ---------------------------------------------------------------------------

// read vérifie que toute variable lue dans e est encore valide, sans rien
// déplacer. Utilisé pour les opérandes arithmétiques, les conditions, et les
// arguments d'un builtin (print inspecte sans prendre la propriété).
func (c *Checker) read(e ast.Expression) {
	switch n := e.(type) {
	case *ast.Identifier:
		c.useVar(n.Name, n.Line)
	case *ast.BorrowExpression:
		c.useVar(n.Name, n.Line) // emprunter lit mais ne déplace pas
	case *ast.InfixExpression:
		c.read(n.Left)
		c.read(n.Right)
	case *ast.PrefixExpression:
		c.read(n.Right)
	case *ast.IndexExpression:
		c.read(n.Left)
		c.read(n.Index)
	case *ast.FieldAccess:
		c.read(n.Target)
	case *ast.FunctionLiteral:
		c.checkLambda(n)
	case *ast.StructLiteral:
		for _, f := range n.Fields {
			c.read(f.Value)
		}
	case *ast.ArrayLiteral:
		for _, el := range n.Elements {
			c.read(el)
		}
	case *ast.CallExpression:
		c.analyzeCall(n) // un appel imbriqué consomme quand même ses propres args
	}
}

// consume analyse une expression dont la valeur est transférée à un nouveau
// propriétaire (déclaration, affectation, retour, élément de tableau, argument
// d'une fonction utilisateur) et renvoie son type statique.
func (c *Checker) consume(e ast.Expression) types.Type {
	switch n := e.(type) {
	case *ast.Identifier:
		c.moveVar(n.Name, n.Line)
		return c.typeOf(n)
	case *ast.BorrowExpression:
		c.useVar(n.Name, n.Line) // un emprunt ne transfère pas la propriété
		return types.Unknown
	case *ast.CallExpression:
		c.analyzeCall(n)
		return c.typeOf(n)
	case *ast.ArrayLiteral:
		for _, el := range n.Elements {
			c.consume(el) // chaque élément est déplacé dans le tableau
		}
		return types.Array
	case *ast.InfixExpression:
		// Le résultat est une nouvelle valeur : les opérandes sont seulement lus.
		c.read(n)
		return c.typeOf(n)
	case *ast.PrefixExpression:
		c.read(n)
		return c.typeOf(n)
	case *ast.IndexExpression:
		c.read(n)
		return types.Unknown
	case *ast.FieldAccess, *ast.StructLiteral, *ast.FunctionLiteral:
		c.read(n)
		return types.Unknown
	default:
		return c.typeOf(e)
	}
}

func (c *Checker) analyzeCall(call *ast.CallExpression) {
	c.checkBorrowAliasing(call)

	// implements (généré pour les interfaces) n'inspecte que le type.
	if c.builtins[call.Callee] && c.Strict || c.Strict && call.Callee == "implements" {
		for k, a := range call.Arguments {
			if ownedArg(call.Callee, k) {
				call.Arguments[k], _ = c.own(a)
			} else if call.Callee == "put" && k == 0 {
				if r := rootVar(a); r != nil {
					c.checkModify(r.Name, call.Line) // modifiée en place
				}
				c.read(a)
			} else {
				c.read(a)
			}
		}
		return
	}
	if c.builtins[call.Callee] {
		for k, a := range call.Arguments {
			// Ce qui part vers une autre tâche (valeur envoyée, arguments de
			// spawn) est déplacé ; le reste est un emprunt implicite.
			if (call.Callee == "send" && k == 1) || (call.Callee == "spawn" && k >= 1) {
				c.consume(a)
			} else {
				c.read(a)
			}
		}
		return
	}

	s, hasSig := c.funcs[call.Callee]
	for idx, a := range call.Arguments {
		if call.Callee == "__call" && idx == 0 { // adder(5)(10) : la valeur appelée est lue
			c.read(a)
			continue
		}
		if c.Strict && call.Method && idx == 0 {
			// x.m(...) : le récepteur est emprunté si la méthode le prend par ref.
			if ref, mut := c.receiverMode(call.Callee); ref {
				id, ok := a.(*ast.Identifier)
				if !ok { // récepteur temporaire : passé par valeur, emprunté par l'appelé
					call.Arguments[0], _ = c.own(a)
					continue
				}
				call.Arguments[0] = &ast.BorrowExpression{Mutable: mut, Name: id.Name, Line: id.Line}
				c.useVar(id.Name, id.Line)
				if mut {
					c.checkModify(id.Name, id.Line)
				}
				continue
			}
		}
		if b, ok := a.(*ast.BorrowExpression); ok {
			if b.Mutable {
				c.checkModify(b.Name, b.Line)
			}
			c.useVar(b.Name, b.Line) // emprunt : pas de déplacement
			// Correspondance de mutabilité avec le paramètre attendu.
			if hasSig && idx < len(s.params) {
				pp := s.params[idx]
				if pp.ref && pp.mut && !b.Mutable {
					c.errorf("line %d: '%s' expects a mutable reference (ref mut %s)", b.Line, call.Callee, b.Name)
				}
				if pp.ref && !pp.mut && b.Mutable {
					// 'ref mut' accepté là où 'ref' est attendu : toléré (dégradation).
					_ = pp
				}
			}
		} else {
			// Un paramètre `ref` attend un emprunt : le passer par valeur
			// déplacerait la variable et perdrait les modifications.
			if hasSig && idx < len(s.params) && s.params[idx].ref {
				kw := "ref"
				if s.params[idx].mut {
					kw = "ref mut"
				}
				c.errorf("line %d: '%s' expects a reference as argument %d (use %s)", call.Line, call.Callee, idx+1, kw)
			}
			if id, ok := a.(*ast.Identifier); ok && c.Strict && hasSig && idx < len(s.params) && s.params[idx].borrow {
				c.useVar(id.Name, id.Line) // paramètre seulement lu : emprunt implicite
				continue
			}
			call.Arguments[idx], _ = c.own(a) // argument par valeur : prend la propriété
		}
	}
}

// checkBorrowAliasing applique la règle d'exclusivité au sein d'un même appel :
// un emprunt mutable d'une variable ne peut coexister avec aucun autre emprunt
// de cette même variable.
func (c *Checker) checkBorrowAliasing(call *ast.CallExpression) {
	mutBorrow := map[string]bool{}
	anyBorrow := map[string]bool{}
	for _, a := range call.Arguments {
		b, ok := a.(*ast.BorrowExpression)
		if !ok {
			continue
		}
		if (b.Mutable && anyBorrow[b.Name]) || (!b.Mutable && mutBorrow[b.Name]) || (b.Mutable && mutBorrow[b.Name]) {
			c.errorf("line %d: mutable borrow of '%s' conflicts with another borrow in the same call", b.Line, b.Name)
		}
		if b.Mutable {
			mutBorrow[b.Name] = true
		}
		anyBorrow[b.Name] = true
	}
}

// ---------------------------------------------------------------------------
// Opérations élémentaires sur les variables
// ---------------------------------------------------------------------------

// useVar signale une lecture et vérifie que la variable n'a pas été déplacée.
func (c *Checker) useVar(name string, line int) *binding {
	b := c.resolve(name)
	if b == nil {
		return nil // variable inconnue : déjà signalée par le type-checker
	}
	if b.st == moved && b.reported != b.movedLine {
		c.errorf("line %d: use of '%s' after it was moved (moved at line %d)",
			line, name, b.movedLine)
		b.reported = b.movedLine // les usages suivants ont la même cause
	}
	return b
}

// moveVar lit puis, si le type est Move, marque la variable comme déplacée.
func (c *Checker) moveVar(name string, line int) {
	b := c.useVar(name, line)
	if b == nil {
		return
	}
	if types.IsMove(b.typ) {
		b.st = moved
		b.movedLine = line
	}
}

// ---------------------------------------------------------------------------
// Typage léger (juste assez pour distinguer Copy / Move)
// ---------------------------------------------------------------------------

func (c *Checker) typeOf(e ast.Expression) types.Type {
	switch n := e.(type) {
	case *ast.IntegerLiteral:
		return types.Int
	case *ast.StringLiteral:
		return types.String
	case *ast.BooleanLiteral:
		return types.Bool
	case *ast.NullLiteral:
		return types.Unknown
	case *ast.ArrayLiteral:
		return types.Array
	case *ast.Identifier:
		if b := c.resolve(n.Name); b != nil {
			return b.typ
		}
		return types.Unknown
	case *ast.BorrowExpression:
		return types.Unknown // une référence est traitée comme Copy
	case *ast.PrefixExpression:
		if n.Operator == "!" {
			return types.Bool
		}
		return types.Int
	case *ast.InfixExpression:
		switch n.Operator {
		case "<", ">", "<=", ">=", "==", "!=":
			return types.Bool
		case "+":
			if c.typeOf(n.Left) == types.String && c.typeOf(n.Right) == types.String {
				return types.String
			}
			return types.Int
		default:
			return types.Int
		}
	case *ast.CallExpression:
		if s, ok := c.funcs[n.Callee]; ok {
			return s.ret
		}
		if c.Strict && n.Callee == "get" && len(n.Arguments) == 2 && c.builtins["get"] {
			if v, ok := mapValueType(c.typeOf(n.Arguments[0])); ok {
				return v // get(m, k) d'une map typée
			}
		}
		if c.Strict {
			if t, ok := builtinType[n.Callee]; ok && c.builtins[n.Callee] {
				return t
			}
		}
		return types.Unknown
	}
	if c.Strict {
		switch n := e.(type) {
		case *ast.IndexExpression:
			if el, ok := elemType(c.typeOf(n.Left)); ok {
				return el
			}
			if v, ok := mapValueType(c.typeOf(n.Left)); ok {
				return v
			}
		case *ast.FieldAccess:
			// Struct générique `Boite[int]` : le champ `T` est un int.
			base, args, _ := types.SplitType(string(c.typeOf(n.Target)))
			if ft, ok := c.fieldTyps[base][n.Field]; ok {
				return types.Type(types.Subst(string(ft), c.typeParms[base], args))
			}
		case *ast.FloatLiteral:
			return types.Float
		case *ast.StructLiteral:
			return types.Type(types.JoinType(n.Name, n.TypeArgs))
		case *ast.FunctionLiteral:
			return types.Func
		}
	}
	return types.Unknown
}
