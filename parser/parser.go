// Package parser transforme une suite de tokens en AST via l'algorithme de
// Pratt (descente récursive guidée par la précédence des opérateurs).
package parser

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"hafizbkrcompiler/ast"
	"hafizbkrcompiler/lexer"
	"hafizbkrcompiler/token"
)

// Niveaux de précédence, du plus faible au plus fort.
const (
	_ int = iota
	LOWEST
	LOGIC_OR    // ||
	LOGIC_AND   // &&
	EQUALS      // == !=
	LESSGREATER // < > <= >=
	SUM         // + -
	PRODUCT     // * /
	PREFIX      // -x !x
	CALL        // f(...)
	INDEX       // x[i]
)

var precedences = map[token.Type]int{
	token.OR:       LOGIC_OR,
	token.AND:      LOGIC_AND,
	token.EQ:       EQUALS,
	token.NEQ:      EQUALS,
	token.LT:       LESSGREATER,
	token.GT:       LESSGREATER,
	token.LE:       LESSGREATER,
	token.GE:       LESSGREATER,
	token.PLUS:     SUM,
	token.MINUS:    SUM,
	token.STAR:     PRODUCT,
	token.SLASH:    PRODUCT,
	token.PERCENT:  PRODUCT,
	token.LPAREN:   CALL,
	token.LBRACKET: INDEX,
	token.DOT:      INDEX,
}

// Parser consomme les tokens d'un lexer et produit un *ast.Program.
type Parser struct {
	lex  *lexer.Lexer
	cur  token.Token
	peek token.Token

	structNames map[string]bool     // noms de structures déclarées (pour les littéraux)
	fieldsOf    map[string][]string // structure -> ses champs (motifs de match)
	enumOf      map[string]string   // variante d'un enum à données -> l'enum
	variants    map[string][]string // enum à données -> ses variantes
	matchN      int                 // compteur des valeurs temporaires de match
	borrowN     int                 // compteur des emprunts d'éléments (ref t[i])
	pending     []elemBorrow        // emprunts d'éléments de l'instruction en cours
	errors      []string

	aliases map[string]bool // alias de modules (`import "x" as m`) : m.nom -> m__nom
	prefix  string          // module importé avec alias : préfixe de ses noms
	renames map[string]bool // noms de premier niveau du module à préfixer

	methodNames []string                // noms de méthodes, par ordre d'apparition
	methods     map[string][]methodInfo // nom -> une entrée par type récepteur
	methodOf    map[string]string       // Type__nom -> nom

	ifaces []ifaceInfo // interfaces déclarées (dans l'ordre)

	uses     []constraintUse            // contraintes [T Interface]
	wrappers map[string][]ast.Statement // nom__g -> enveloppe vérifiant les contraintes
	noWrap   bool                       // texte généré : pas de nouvelle enveloppe
	reg      *Registry                  // programme multi-fichiers
}

// ifaceInfo : `interface Nom { m(a, b) T; ... }` (noms et arités des méthodes).
type ifaceInfo struct {
	name  string
	line  int
	names []string
	arity []int
}

// methodInfo : une méthode `func (r Type) nom(...)`, compilée en fonction
// Type__nom(r, ...) ; un « répartiteur » nom(self_, ...) choisit selon le type.
type methodInfo struct {
	typ    string
	line   int
	params []*ast.Param // sans le récepteur
	recv   string       // mode du récepteur : "", "ref " ou "ref mut "
}

// RenameModule prépare l'analyse d'un module importé avec un alias : ses noms
// de premier niveau (fonctions, variables) sont préfixés par alias + "__".
func (p *Parser) RenameModule(alias string, names map[string]bool) {
	p.prefix, p.renames = alias+"__", names
	if p.cur.Type == token.IDENT && names[p.cur.Literal] {
		p.cur.Literal = p.prefix + p.cur.Literal
	}
	if p.peek.Type == token.IDENT && names[p.peek.Literal] {
		p.peek.Literal = p.prefix + p.peek.Literal
	}
}

// field rend son nom d'origine à un nom de champ (jamais préfixé).
func (p *Parser) field(name string) string {
	if p.prefix != "" && strings.HasPrefix(name, p.prefix) && p.renames[name[len(p.prefix):]] {
		return name[len(p.prefix):]
	}
	return name
}

// New initialise un parser et amorce les deux tokens de lookahead.
func New(lex *lexer.Lexer) *Parser {
	p := &Parser{lex: lex, structNames: map[string]bool{}, aliases: map[string]bool{}}
	p.next()
	p.next()
	return p
}

// Errors renvoie les erreurs de syntaxe accumulées.
func (p *Parser) Errors() []string { return p.errors }

// RegisterStruct déclare un nom de structure connu (pour les littéraux `Nom{…}`),
// utile quand la structure est définie dans un autre fichier importé.
func (p *Parser) RegisterStruct(name string) { p.structNames[name] = true }

func (p *Parser) next() {
	p.cur = p.peek
	p.peek = p.lex.Next()
	if p.renames != nil && p.peek.Type == token.IDENT && p.renames[p.peek.Literal] {
		p.peek.Literal = p.prefix + p.peek.Literal
	}
}

// errorf note une erreur de syntaxe. Seule la PREMIÈRE est conservée : après
// elle, le parseur est désynchronisé et les erreurs suivantes ne seraient que
// des conséquences trompeuses de la première.
func (p *Parser) errorf(format string, args ...any) {
	if len(p.errors) == 0 {
		p.errors = append(p.errors, fmt.Sprintf(format, args...))
	}
}

func (p *Parser) curIs(t token.Type) bool  { return p.cur.Type == t }
func (p *Parser) peekIs(t token.Type) bool { return p.peek.Type == t }

// expectPeek avance si le prochain token est du type attendu, sinon signale.
func (p *Parser) expectPeek(t token.Type) bool {
	if p.peekIs(t) {
		p.next()
		return true
	}
	p.errorf("line %d: expected '%s' but found '%s'",
		p.peek.Pos.Line, t, p.peek.Literal)
	return false
}

func (p *Parser) peekPrecedence() int {
	if pr, ok := precedences[p.peek.Type]; ok {
		return pr
	}
	return LOWEST
}

// ParseProgram lit toutes les instructions jusqu'à EOF.
func (p *Parser) ParseProgram() *ast.Program {
	if msg := lexer.CheckSource(p.lex.Source()); msg != "" {
		p.errorf("%s", msg)
		return &ast.Program{}
	}
	p.maybePrelude()
	p.RegisterDecls(ScanDecls(p.lex.Source())) // match avant la déclaration de l'enum
	prog := &ast.Program{}
	for !p.curIs(token.EOF) {
		prog.Statements = append(prog.Statements, p.parseStatements()...)
		p.next()
	}
	if len(p.wrappers) > 0 && len(p.errors) == 0 { // enveloppes des génériques contraints
		var stmts []ast.Statement
		for _, s := range prog.Statements {
			stmts = append(stmts, s)
			if fn, ok := s.(*ast.FunctionDeclaration); ok && p.wrappers[fn.Name] != nil {
				stmts = append(stmts, p.wrappers[fn.Name]...)
			}
		}
		prog.Statements = stmts
	}
	if p.reg != nil {
		p.reg.add(p)
	} else if (len(p.ifaces) > 0 || len(p.uses) > 0 || len(p.methodNames) > 0) && len(p.errors) == 0 {
		r := NewRegistry() // fichier seul (LSP, tests) : son propre implements
		r.add(p)
		impl, errs := r.Finish(prog.Statements)
		if len(errs) > 0 {
			p.errorf("%s", errs[0])
		} else {
			prog.Statements = append(impl, prog.Statements...)
		}
	}
	return prog
}

// Registry rassemble les méthodes, interfaces et contraintes de tous les
// fichiers d'un programme (imports compris) : implements() les voit toutes.
type Registry struct {
	prelude bool // prélude Option / Result déjà ajouté (une fois par programme)
	methods map[string][]methodInfo
	ifaces  []ifaceInfo
	uses    []constraintUse
}

// constraintUse : une contrainte [T Interface] (vérifiée en fin d'analyse).
type constraintUse struct {
	iface string
	line  int
}

func NewRegistry() *Registry { return &Registry{methods: map[string][]methodInfo{}} }

// UseRegistry : le fichier fait partie d'un programme ; implements() est
// produit une seule fois, par Finish.
func (p *Parser) UseRegistry(r *Registry) { p.reg = r }

func (r *Registry) add(p *Parser) {
	for _, name := range p.methodNames {
		r.methods[name] = append(r.methods[name], p.methods[name]...)
	}
	r.ifaces = append(r.ifaces, p.ifaces...)
	r.uses = append(r.uses, p.uses...)
}

// Finish vérifie les contraintes et produit implements(v_, i_), à placer en
// tête du programme (rien si aucune interface).
func (r *Registry) Finish(stmts []ast.Statement) ([]ast.Statement, []string) {
	disp, errs := r.dispatchers(stmts)
	if len(errs) > 0 {
		return nil, errs
	}
	known := map[string]bool{}
	for _, it := range r.ifaces {
		known[it.name] = true
	}
	for _, u := range r.uses {
		if !known[u.iface] {
			return nil, []string{fmt.Sprintf("line %d: unknown interface '%s'", u.line, u.iface)}
		}
	}
	if len(r.ifaces) == 0 {
		return disp, nil
	}
	impl := New(lexer.New(ImplementsSource(r.methods, r.ifaces))).ParseProgram().Statements
	return append(impl, disp...), nil
}

// dispatchers produit, pour chaque nom de méthode (de tout le programme),
// nom(self_, ...) qui appelle Type__nom selon le type du premier argument.
// Noms et types triés, ligne de la première méthode : même texte que zix.zix.
func (r *Registry) dispatchers(stmts []ast.Statement) ([]ast.Statement, []string) {
	var names []string
	for n := range r.methods {
		names = append(names, n)
	}
	sort.Strings(names)
	var out []ast.Statement
	for _, name := range names {
		infos := append([]methodInfo(nil), r.methods[name]...)
		sort.SliceStable(infos, func(a, b int) bool { return infos[a].typ < infos[b].typ })
		for _, s := range stmts {
			if fn, ok := s.(*ast.FunctionDeclaration); ok && fn.Name == name {
				return nil, []string{fmt.Sprintf("line %d: method '%s' conflicts with function '%s'", infos[0].line, name, name)}
			}
		}
		n, line := len(infos[0].params), infos[0].line
		for _, m := range infos[1:] {
			if len(m.params) != n {
				return nil, []string{fmt.Sprintf("line %d: methods '%s' have different numbers of parameters", m.line, name)}
			}
			if m.recv != infos[0].recv {
				return nil, []string{fmt.Sprintf("line %d: methods '%s' have different receiver modes", m.line, name)}
			}
			if m.line < line {
				line = m.line
			}
		}
		params, args := "self_", infos[0].recv+"self_"
		for k, pr := range infos[0].params {
			params += fmt.Sprintf(", a_%d", k+1)
			mode := ""
			if pr.Ref && pr.Mut {
				mode = "ref mut "
			} else if pr.Ref {
				mode = "ref "
			}
			args += fmt.Sprintf(", %sa_%d", mode, k+1)
		}
		var b strings.Builder
		b.WriteString(strings.Repeat("\n", line-1))
		fmt.Fprintf(&b, "func %s(%s) { var t_ = type_name(self_);", name, params)
		for _, m := range infos {
			fmt.Fprintf(&b, " if t_ == \"%s\" { return %s__%s(%s); }", m.typ, m.typ, name, args)
		}
		fmt.Fprintf(&b, " raise(\"no method %s for \" + t_); }", name)
		out = append(out, New(lexer.New(b.String())).ParseProgram().Statements...)
	}
	return out, nil
}

// ImplementsSource : texte Zix de implements(v_, i_), vrai si le type de v_ a
// toutes les méthodes (nom, nombre de paramètres) de l'interface i_. Interfaces
// et types triés par nom : même texte quel que soit l'ordre des fichiers.
func ImplementsSource(methods map[string][]methodInfo, ifaces []ifaceInfo) string {
	sorted := append([]ifaceInfo(nil), ifaces...)
	sort.SliceStable(sorted, func(a, b int) bool { return sorted[a].name < sorted[b].name })
	has := func(typ, m string, n int) bool {
		for _, mi := range methods[m] {
			if mi.typ == typ && len(mi.params) == n {
				return true
			}
		}
		return false
	}
	var b strings.Builder
	b.WriteString("func implements(v_, i_) bool { var t_ = type_name(v_);")
	for _, it := range sorted {
		var types []string
		if len(it.names) > 0 {
			seen := map[string]bool{}
			for _, mi := range methods[it.names[0]] {
				all := true
				for k, m := range it.names {
					if !has(mi.typ, m, it.arity[k]) {
						all = false
					}
				}
				if all && !seen[mi.typ] {
					seen[mi.typ] = true
					types = append(types, mi.typ)
				}
			}
		}
		sort.Strings(types)
		cond := "false"
		if len(it.names) == 0 {
			cond = "true"
		} else if len(types) > 0 {
			parts := make([]string, len(types))
			for k, t := range types {
				parts[k] = "t_ == \"" + t + "\""
			}
			cond = strings.Join(parts, " || ")
		}
		fmt.Fprintf(&b, " if i_ == \"%s\" { return %s; }", it.name, cond)
	}
	b.WriteString(" return false; }")
	return b.String()
}

// genericWrapper : une fonction dont des paramètres ont un type contraint
// [T Interface] est renommée nom__g ; nom vérifie les contraintes puis l'appelle.
func (p *Parser) genericWrapper(fn *ast.FunctionDeclaration, name string, line int, cons map[string]string) []ast.Statement {
	var params, args, checks []string
	for k, pr := range fn.Parameters {
		a := fmt.Sprintf("a_%d", k+1)
		mode := ""
		if pr.Ref && pr.Mut {
			mode = "ref mut "
		} else if pr.Ref {
			mode = "ref "
		}
		decl := a
		if pr.Type != "" {
			decl += " " + mode + pr.Type
		}
		params = append(params, decl)
		args = append(args, mode+a)
		if iface := cons[pr.Type]; iface != "" {
			checks = append(checks, fmt.Sprintf(" if !implements(%s, \"%s\") { raise(type_name(%s) + \" does not implement %s\"); }", a, iface, a, iface))
		}
	}
	tps := make([]string, len(fn.TypeParams))
	for k, t := range fn.TypeParams {
		tps[k] = t
		if c := cons[t]; c != "" {
			tps[k] += " " + c
		}
	}
	ret := ""
	if fn.ReturnType != "" {
		ret = " " + fn.ReturnType
	}
	src := strings.Repeat("\n", line-1) + fmt.Sprintf("func %s[%s](%s)%s {%s return %s__g(%s); }",
		name, strings.Join(tps, ", "), strings.Join(params, ", "), ret, strings.Join(checks, ""), name, strings.Join(args, ", "))
	sub := New(lexer.New(src))
	sub.noWrap = true
	return sub.ParseProgram().Statements
}

// parseInterface lit `interface Nom { m(a int, b) T; ... }` (cur == "interface").
func (p *Parser) parseInterface() {
	it := ifaceInfo{line: p.cur.Pos.Line}
	if !p.expectPeek(token.IDENT) {
		return
	}
	it.name = p.cur.Literal
	if !p.expectPeek(token.LBRACE) {
		return
	}
	for !p.peekIs(token.RBRACE) {
		if !p.expectPeek(token.IDENT) {
			return
		}
		name, n := p.cur.Literal, 0
		if !p.expectPeek(token.LPAREN) {
			return
		}
		if !p.peekIs(token.RPAREN) {
			n = 1
		}
		for !p.peekIs(token.RPAREN) && !p.peekIs(token.EOF) {
			p.next()
			if p.curIs(token.COMMA) {
				n++
			}
		}
		if !p.expectPeek(token.RPAREN) {
			return
		}
		if p.peekIs(token.IDENT) {
			p.next() // type de retour
		}
		if p.peekIs(token.SEMICOLON) {
			p.next()
		}
		it.names = append(it.names, name)
		it.arity = append(it.arity, n)
	}
	p.next()
	p.ifaces = append(p.ifaces, it)
}

// ---------------------------------------------------------------------------
// Instructions
// ---------------------------------------------------------------------------

func (p *Parser) parseStatement() ast.Statement {
	switch p.cur.Type {
	case token.VAR:
		return p.parseVariableDeclaration()
	case token.RETURN:
		return p.parseReturnStatement()
	case token.FUNC:
		return p.parseFunctionDeclaration()
	case token.IF:
		return p.parseIfStatement()
	case token.WHILE:
		return p.parseWhileStatement()
	case token.FOR:
		return p.parseForStatement()
	case token.TRY:
		return p.parseTryStatement()
	case token.SWITCH:
		return p.parseSwitchStatement()
	case token.STRUCT:
		return p.parseStructDeclaration()
	case token.ENUM:
		return p.parseEnumDeclaration()
	case token.LBRACE:
		// Bloc nu { ... } : une portée, écrite if true { ... } (même arbre dans
		// zix.zix, donc même exécution sur tous les moteurs).
		block := p.parseBlockBody(&ast.BlockStatement{})
		return &ast.IfStatement{Condition: &ast.BooleanLiteral{Value: true}, Consequence: block}
	case token.IDENT:
		if p.cur.Literal == "interface" && p.peekIs(token.IDENT) {
			p.parseInterface()
			return nil
		}
		if p.cur.Literal == "match" && matchStart[p.peek.Type] { // match(s, re) reste le builtin
			return p.parseMatch()
		}
		return p.parseExpressionStatement()
	case token.IMPORT:
		line := p.cur.Pos.Line
		if !p.expectPeek(token.STRING) {
			return nil
		}
		stmt := &ast.ImportStatement{Path: p.cur.Literal, Line: line}
		if p.peekIs(token.IDENT) && p.peek.Literal == "as" { // import "x" as m
			p.next()
			if !p.expectPeek(token.IDENT) {
				return nil
			}
			stmt.Alias = p.cur.Literal
			p.aliases[stmt.Alias] = true
		}
		if p.peekIs(token.SEMICOLON) {
			p.next()
		}
		return stmt
	case token.BREAK:
		line := p.cur.Pos.Line
		if p.peekIs(token.SEMICOLON) {
			p.next()
		}
		return &ast.BreakStatement{Line: line}
	case token.CONTINUE:
		line := p.cur.Pos.Line
		if p.peekIs(token.SEMICOLON) {
			p.next()
		}
		return &ast.ContinueStatement{Line: line}
	default:
		return p.parseExpressionStatement()
	}
}

// parseEnumDeclaration lit `enum Nom { MEMBRE, MEMBRE }`.
func (p *Parser) parseEnumDeclaration() ast.Statement {
	if !p.expectPeek(token.IDENT) {
		return nil
	}
	decl := &ast.EnumDeclaration{Name: p.cur.Literal}
	line := p.cur.Pos.Line
	if !p.expectPeek(token.LBRACE) {
		return nil
	}
	// Membres : NOM ou NOM(champ type, ...) ; virgule finale acceptée.
	type variant struct {
		name         string
		fields, typs []string
		data         bool
	}
	var vs []variant
	for !p.peekIs(token.RBRACE) {
		if !p.expectPeek(token.IDENT) {
			return nil
		}
		v := variant{name: p.field(p.cur.Literal)}
		for _, w := range vs {
			if w.name == v.name {
				p.errorf("line %d: %s is already declared in enum %s", p.cur.Pos.Line, v.name, decl.Name)
				return nil
			}
		}
		if p.peekIs(token.LPAREN) {
			p.next()
			v.data = true
			for !p.peekIs(token.RPAREN) {
				if !p.expectPeek(token.IDENT) {
					return nil
				}
				v.fields = append(v.fields, p.cur.Literal)
				t := ""
				if p.peekIs(token.IDENT) {
					p.next()
					t = p.chanType(p.cur.Literal)
				}
				v.typs = append(v.typs, t)
				if !p.peekIs(token.COMMA) {
					break
				}
				p.next()
			}
			if !p.expectPeek(token.RPAREN) {
				return nil
			}
		}
		vs = append(vs, v)
		decl.Members = append(decl.Members, v.name)
		if !p.peekIs(token.COMMA) {
			break
		}
		p.next()
	}
	if !p.expectPeek(token.RBRACE) {
		return nil
	}
	data := false
	for _, v := range vs {
		data = data || v.data
	}
	if !data {
		return decl
	}
	// Enum à données : chaque variante devient une struct, avec un
	// constructeur Variante(champs...) ; une variante sans données devient une
	// valeur. Le texte généré est relu comme du source (même texte dans zix.zix).
	decl.Data = true
	if p.enumOf == nil {
		p.enumOf, p.variants = map[string]string{}, map[string][]string{}
	}
	p.variants[decl.Name] = decl.Members
	for _, m := range decl.Members {
		p.enumOf[m] = decl.Name
	}
	var src strings.Builder
	for _, v := range vs {
		var fs []string
		for k, f := range v.fields {
			if v.typs[k] != "" {
				f += " " + v.typs[k]
			}
			fs = append(fs, f)
		}
		src.WriteString("struct " + v.name + " { " + strings.Join(fs, ", ") + " } ")
	}
	for _, v := range vs {
		if !v.data {
			src.WriteString("var " + v.name + " = " + v.name + "{}; ")
			continue
		}
		var ps, inits []string
		for k, f := range v.fields {
			pf := f
			if v.typs[k] != "" {
				pf += " " + v.typs[k]
			}
			ps = append(ps, pf)
			inits = append(inits, f+": "+f)
		}
		src.WriteString("func " + v.name + "(" + strings.Join(ps, ", ") + ") " + v.name +
			" { return " + v.name + "{" + strings.Join(inits, ", ") + "}; } ")
	}
	p.inject(src.String(), line)
	return decl
}

// Decls : structs et enums à données d'un source, connus avant l'analyse
// (un match peut précéder la déclaration de son enum, ou l'importer).
type Decls struct {
	Fields   map[string][]string // struct ou variante -> champs
	Variants map[string][]string // enum à données -> variantes
}

// ScanDecls relève les déclarations struct / enum d'un source (jetons seuls).
func ScanDecls(src string) Decls {
	d := Decls{Fields: map[string][]string{}, Variants: map[string][]string{}}
	var toks []token.Token
	l := lexer.New(src)
	for t := l.Next(); t.Type != token.EOF; t = l.Next() {
		toks = append(toks, t)
	}
	// names : identifiants de premier niveau entre l'ouvrant j-1 et sa fermeture,
	// en tête ou après une virgule ; renvoie aussi la position de la fermeture.
	names := func(j int, close token.Type) ([]string, int) {
		var out []string
		depth := 0
		for k := j; k < len(toks); k++ {
			switch toks[k].Type {
			case token.LBRACE, token.LPAREN, token.LBRACKET:
				depth++
			case token.RBRACE, token.RPAREN, token.RBRACKET:
				if depth == 0 {
					return out, k
				}
				depth--
			case token.IDENT:
				if depth == 0 && (toks[k-1].Type == token.COMMA || k == j) {
					out = append(out, toks[k].Literal)
				}
			}
		}
		return out, len(toks)
	}
	for i := 0; i+2 < len(toks); i++ {
		if toks[i+1].Type != token.IDENT || toks[i+2].Type != token.LBRACE {
			continue
		}
		name := toks[i+1].Literal
		switch toks[i].Type {
		case token.STRUCT:
			d.Fields[name], _ = names(i+3, token.RBRACE)
		case token.ENUM:
			var members []string
			fields := map[string][]string{}
			data := false
			depth := 0
			for k := i + 3; k < len(toks); k++ {
				t := toks[k]
				if t.Type == token.RBRACE && depth == 0 {
					break
				}
				if t.Type == token.LPAREN || t.Type == token.LBRACKET || t.Type == token.LBRACE {
					depth++
				} else if t.Type == token.RPAREN || t.Type == token.RBRACKET || t.Type == token.RBRACE {
					depth--
				} else if t.Type == token.IDENT && depth == 0 && (toks[k-1].Type == token.COMMA || k == i+3) {
					members = append(members, t.Literal)
					fields[t.Literal] = nil
					if k+1 < len(toks) && toks[k+1].Type == token.LPAREN {
						data = true
						fields[t.Literal], _ = names(k+2, token.RPAREN)
					}
				}
			}
			if data {
				d.Variants[name] = members
				for _, m := range members {
					d.Fields[m] = fields[m]
				}
			}
		}
	}
	return d
}

// RegisterDecls fait connaître des structs et des enums (même avant leur
// déclaration, ou venant d'un autre fichier).
func (p *Parser) RegisterDecls(d Decls) {
	if p.fieldsOf == nil {
		p.fieldsOf = map[string][]string{}
	}
	if p.enumOf == nil {
		p.enumOf, p.variants = map[string]string{}, map[string][]string{}
	}
	for n, f := range d.Fields {
		if _, ok := p.fieldsOf[n]; !ok {
			p.fieldsOf[n] = f
		}
	}
	for e, ms := range d.Variants {
		if _, ok := p.variants[e]; !ok {
			p.variants[e] = ms
			for _, m := range ms {
				p.enumOf[m] = e
				p.structNames[m] = true
			}
		}
	}
}

// Prélude : Option, Result et leurs fonctions, ajoutés une fois par programme
// (au premier fichier qui en utilise un nom), en Zix, devant le fichier.
var preludeNames = map[string]bool{"Some": true, "None": true, "Ok": true, "Err": true,
	"Option": true, "Result": true, "unwrap": true, "unwrap_or": true, "is_some": true,
	"is_none": true, "is_ok": true, "is_err": true, "parse_int": true, "parse_float": true, "lookup": true}

// preludeFuncs : fonctions du prélude (nom, texte), dans l'ordre.
var preludeFuncs = [][2]string{
	{"unwrap", `func unwrap(x) { match x { Some(v) => return v, Ok(v) => return v, None => raise("unwrap on None"), Err(e) => raise("unwrap on Err: " + str(e)), _ => raise("unwrap expects an Option or a Result") } } `},
	{"unwrap_or", `func unwrap_or(x, d) { match x { Some(v) => return v, Ok(v) => return v, _ => return d } } `},
	{"is_some", `func is_some(x) bool { return type_name(x) == "Some"; } `},
	{"is_none", `func is_none(x) bool { return type_name(x) == "None"; } `},
	{"is_ok", `func is_ok(x) bool { return type_name(x) == "Ok"; } `},
	{"is_err", `func is_err(x) bool { return type_name(x) == "Err"; } `},
	{"parse_int", `func parse_int(s) { var r = try_int(s); if r[0] { return Ok(r[1]); } return Err(r[1]); } `},
	{"parse_float", `func parse_float(s) { var r = try_float(s); if r[0] { return Ok(r[1]); } return Err(r[1]); } `},
	{"lookup", `func lookup(m, k) { if has(m, k) { return Some(m[k]); } return None; } `},
}

// PreludeSource : texte du prélude, sans ce que le fichier déclare lui-même
// (rien si le fichier a ses propres Option / Result).
func PreludeSource(declared map[string]bool) string {
	for _, n := range []string{"Option", "Some", "None", "Result", "Ok", "Err"} {
		if declared[n] {
			return ""
		}
	}
	src := "enum Option { Some(value), None } enum Result { Ok(value), Err(error) } "
	for _, f := range preludeFuncs {
		if !declared[f[0]] {
			src += f[1]
		}
	}
	return src
}

func (p *Parser) maybePrelude() {
	if p.reg != nil && p.reg.prelude {
		return
	}
	used, declared := false, map[string]bool{}
	l := lexer.New(p.lex.Source())
	var prev token.Token
	for t := l.Next(); t.Type != token.EOF; t = l.Next() {
		if t.Type == token.IDENT && preludeNames[t.Literal] {
			used = true
		}
		if t.Type == token.IDENT && (prev.Type == token.FUNC || prev.Type == token.VAR || prev.Type == token.STRUCT || prev.Type == token.ENUM) {
			declared[t.Literal] = true
		}
		prev = t
	}
	if !used {
		return
	}
	if p.reg != nil {
		p.reg.prelude = true
	}
	if src := PreludeSource(declared); src != "" {
		var toks []token.Token
		pl := lexer.New(src)
		for t := pl.Next(); t.Type != token.EOF; t = pl.Next() {
			t.Pos = token.Position{Line: 1, Column: t.Pos.Column}
			toks = append(toks, t)
		}
		all := append(toks, p.cur, p.peek)
		p.cur, p.peek = all[0], all[1]
		p.lex.Push(all[2:])
	}
}

// inject insère le texte src (relu comme du source, à la ligne line) juste
// après le jeton courant.
func (p *Parser) inject(src string, line int) {
	var toks []token.Token
	l := lexer.New(src)
	for t := l.Next(); t.Type != token.EOF; t = l.Next() {
		t.Pos = token.Position{Line: line, Column: t.Pos.Column}
		toks = append(toks, t)
	}
	if len(toks) == 0 {
		return
	}
	p.lex.Push(append(toks[1:], p.peek))
	p.peek = toks[0]
}

// parseNameList lit `a, b, c }` (cur == '{' à l'entrée, cur == '}' à la
// sortie). Virgule finale acceptée ; si withTypes, un type optionnel peut
// suivre chaque nom (`x int, y int,`) — il est ignoré (champs dynamiques).
func (p *Parser) parseNameList(withTypes bool) []string {
	names, _ := p.parseTypedNames(withTypes)
	return names
}

// parseTypedNames : `{ a T, b, c array[T] }` ; le type vaut "" s'il est absent.
func (p *Parser) parseTypedNames(withTypes bool) ([]string, []string) {
	var names, typs []string
	for !p.peekIs(token.RBRACE) {
		if !p.expectPeek(token.IDENT) {
			return names, typs
		}
		names = append(names, p.field(p.cur.Literal))
		t := ""
		if withTypes && p.peekIs(token.IDENT) {
			p.next() // type annoté
			t = p.chanType(p.cur.Literal)
		}
		typs = append(typs, t)
		if !p.peekIs(token.COMMA) {
			break
		}
		p.next()
	}
	p.expectPeek(token.RBRACE)
	return names, typs
}

func (p *Parser) parseStructDeclaration() ast.Statement {
	line := p.cur.Pos.Line
	if !p.expectPeek(token.IDENT) {
		return nil
	}
	decl := &ast.StructDeclaration{Name: p.cur.Literal, Line: line}
	p.structNames[decl.Name] = true
	if p.peekIs(token.LBRACKET) { // struct générique : paramètres de type [T, U]
		p.next()
		decl.TypeParams = p.parseTypeParamNames("struct " + decl.Name)
		if decl.TypeParams == nil {
			return nil
		}
	}
	if !p.expectPeek(token.LBRACE) {
		return nil
	}
	decl.Fields, decl.FieldTypes = p.parseTypedNames(true)
	if p.fieldsOf == nil {
		p.fieldsOf = map[string][]string{}
	}
	p.fieldsOf[decl.Name] = decl.Fields
	return decl
}

func (p *Parser) parseVariableDeclaration() ast.Statement {
	line := p.cur.Pos.Line
	if !p.expectPeek(token.IDENT) {
		return nil
	}
	name := p.cur.Literal
	typ := ""
	if p.peekIs(token.IDENT) { // type annoté : var t array[int] = []
		p.next()
		typ = p.chanType(p.cur.Literal)
	}
	if !p.expectPeek(token.ASSIGN) {
		return nil
	}
	p.next()
	value := p.parseExpression(LOWEST)
	if p.peekIs(token.SEMICOLON) {
		p.next()
	}
	return &ast.VariableDeclaration{Name: name, Type: typ, Value: value, Line: line}
}

// finishAssign construit une affectation une fois la cible (lvalue) parsée :
// `x = v` (variable) ou `x.champ = v` (champ de structure).
func (p *Parser) finishAssign(lvalue ast.Expression) ast.Statement {
	p.next() // cur = '='
	line := p.cur.Pos.Line
	p.next() // début de la valeur
	value := p.parseExpression(LOWEST)
	if p.peekIs(token.SEMICOLON) {
		p.next()
	}
	switch lv := lvalue.(type) {
	case *ast.Identifier:
		return &ast.AssignStatement{Name: lv.Name, Value: value, Line: lv.Line}
	case *ast.FieldAccess:
		return &ast.FieldAssignStatement{Target: lv.Target, Field: lv.Field, Value: value, Line: lv.Line}
	case *ast.IndexExpression:
		return &ast.IndexAssignStatement{Target: lv.Left, Index: lv.Index, Value: value, Line: lv.Line}
	default:
		p.errorf("line %d: invalid assignment target", line)
		return nil
	}
}

// compoundOps : x op= v, x++ et x-- sont réécrits en x = x op v.
var compoundOps = map[token.Type]string{
	token.PLUS_ASSIGN: "+", token.MINUS_ASSIGN: "-", token.STAR_ASSIGN: "*",
	token.SLASH_ASSIGN: "/", token.PERCENT_ASSIGN: "%", token.INC: "+", token.DEC: "-",
}

// finishCompound : `x += v`, `t[i] -= v`, `p.f *= v`, `x++`, `x--`.
func (p *Parser) finishCompound(lvalue ast.Expression, op string) ast.Statement {
	p.next() // cur = opérateur
	line := p.cur.Pos.Line
	var value ast.Expression
	if p.curIs(token.INC) || p.curIs(token.DEC) {
		value = &ast.IntegerLiteral{Value: 1}
	} else {
		p.next()
		value = p.parseExpression(LOWEST)
	}
	if p.peekIs(token.SEMICOLON) {
		p.next()
	}
	switch lvalue.(type) {
	case *ast.Identifier, *ast.FieldAccess, *ast.IndexExpression:
	default:
		p.errorf("line %d: invalid assignment target", line)
		return nil
	}
	cp := copyPlace(lvalue)
	if cp == nil {
		p.errorf("line %d: compound assignment needs a simple target (write t[i] = t[i] %s v)", line, op)
		return nil
	}
	sum := &ast.InfixExpression{Left: cp, Operator: op, Right: value}
	switch lv := lvalue.(type) {
	case *ast.Identifier:
		return &ast.AssignStatement{Name: lv.Name, Value: sum, Line: lv.Line}
	case *ast.FieldAccess:
		return &ast.FieldAssignStatement{Target: lv.Target, Field: lv.Field, Value: sum, Line: lv.Line}
	default:
		lv2 := lvalue.(*ast.IndexExpression)
		return &ast.IndexAssignStatement{Target: lv2.Left, Index: lv2.Index, Value: sum, Line: lv2.Line}
	}
}

// copyPlace copie une place sans effet de bord (variables, champs, indices,
// littéraux, opérateurs) ; nil si elle contient un appel (évalué deux fois).
func copyPlace(e ast.Expression) ast.Expression {
	switch n := e.(type) {
	case *ast.Identifier:
		c := *n
		return &c
	case *ast.IntegerLiteral:
		c := *n
		return &c
	case *ast.FloatLiteral:
		c := *n
		return &c
	case *ast.StringLiteral:
		c := *n
		return &c
	case *ast.BooleanLiteral:
		c := *n
		return &c
	case *ast.FieldAccess:
		t := copyPlace(n.Target)
		if t == nil {
			return nil
		}
		c := *n
		c.Target = t
		return &c
	case *ast.IndexExpression:
		l, i := copyPlace(n.Left), copyPlace(n.Index)
		if l == nil || i == nil {
			return nil
		}
		c := *n
		c.Left, c.Index = l, i
		return &c
	case *ast.InfixExpression:
		l, r := copyPlace(n.Left), copyPlace(n.Right)
		if l == nil || r == nil {
			return nil
		}
		c := *n
		c.Left, c.Right = l, r
		return &c
	case *ast.PrefixExpression:
		r := copyPlace(n.Right)
		if r == nil {
			return nil
		}
		c := *n
		c.Right = r
		return &c
	}
	return nil
}

func (p *Parser) parseReturnStatement() ast.Statement {
	stmt := &ast.ReturnStatement{Line: p.cur.Pos.Line}
	if p.peekIs(token.SEMICOLON) {
		p.next()
		return stmt
	}
	p.next()
	stmt.Value = p.parseExpression(LOWEST)
	if p.peekIs(token.SEMICOLON) {
		p.next()
	}
	return stmt
}

func (p *Parser) parseExpressionStatement() ast.Statement {
	expr := p.parseExpression(LOWEST)
	if p.peekIs(token.ASSIGN) {
		return p.finishAssign(expr) // c'était en fait une affectation
	}
	if op, ok := compoundOps[p.peek.Type]; ok {
		return p.finishCompound(expr, op)
	}
	if p.peekIs(token.SEMICOLON) {
		p.next()
	}
	if expr == nil {
		return nil
	}
	return &ast.ExpressionStatement{Expression: expr}
}

func (p *Parser) parseBlock() *ast.BlockStatement {
	block := &ast.BlockStatement{}
	if !p.expectPeek(token.LBRACE) {
		return block
	}
	return p.parseBlockBody(block)
}

// parseBlockBody : instructions jusqu'à « } » (cur == '{' à l'entrée).
func (p *Parser) parseBlockBody(block *ast.BlockStatement) *ast.BlockStatement {
	open := p.cur.Pos.Line
	p.next()
	for !p.curIs(token.RBRACE) && !p.curIs(token.EOF) {
		block.Statements = append(block.Statements, p.parseStatements()...)
		p.next()
	}
	if !p.curIs(token.RBRACE) {
		p.errorf("line %d: expected '}' at end of block (opened on line %d)", p.cur.Pos.Line, open)
	}
	return block
}

// Jetons qui peuvent suivre le mot « match » d'une instruction match.
var matchStart = map[token.Type]bool{token.IDENT: true, token.INT: true, token.FLOAT: true,
	token.STRING: true, token.TRUE: true, token.FALSE: true, token.MINUS: true, token.BANG: true, token.LBRACKET: true}

// parseMatch : `match valeur { Variante(a, b) => corps, Autre => corps, _ => corps }`.
// Réécrit en if / else if sur type_name(valeur), les champs étant liés dans
// chaque branche ; une valeur qui n'est pas une variable est d'abord rangée
// dans une variable temporaire (if true { var __matchN = valeur; ... }).
// Mêmes erreurs que zix.zix : variante inconnue, nombre de champs, cas en
// double, cas après _, match non exhaustif sur un enum à données.
func (p *Parser) parseMatch() ast.Statement {
	line := p.cur.Pos.Line
	p.next() // début de la valeur
	name, bare := "", p.curIs(token.IDENT) && p.peekIs(token.LBRACE)
	var subject ast.Expression
	if bare {
		name = p.cur.Literal
	} else {
		subject = p.parseExpression(LOWEST)
		p.matchN++
		name = fmt.Sprintf("__match%d", p.matchN)
	}
	if !p.expectPeek(token.LBRACE) {
		return nil
	}
	type arm struct {
		variant string
		binds   []string
		paren   bool
		body    []ast.Statement
		line    int
	}
	var arms []arm
	var wild []ast.Statement
	hasWild := false
	seen := map[string]bool{}
	for !p.peekIs(token.RBRACE) {
		if !p.expectPeek(token.IDENT) {
			return nil
		}
		a := arm{variant: p.cur.Literal, line: p.cur.Pos.Line}
		if hasWild {
			p.errorf("line %d: case after _ is never reached", a.line)
			return nil
		}
		if p.peekIs(token.LPAREN) {
			p.next()
			a.paren = true
			for !p.peekIs(token.RPAREN) {
				if !p.expectPeek(token.IDENT) {
					return nil
				}
				a.binds = append(a.binds, p.cur.Literal)
				if !p.peekIs(token.COMMA) {
					break
				}
				p.next()
			}
			if !p.expectPeek(token.RPAREN) {
				return nil
			}
		}
		if !p.expectPeek(token.ASSIGN) || !p.expectPeek(token.GT) {
			return nil
		}
		if a.variant != "_" {
			fields, ok := p.fieldsOf[a.variant]
			switch {
			case !ok:
				p.errorf("line %d: unknown variant %s in match (declare its enum or struct before the match)", a.line, a.variant)
				return nil
			case seen[a.variant]:
				p.errorf("line %d: duplicate case %s in match", a.line, a.variant)
				return nil
			case a.paren && len(a.binds) != len(fields):
				p.errorf("line %d: %s has %d field(s), the pattern gives %d", a.line, a.variant, len(fields), len(a.binds))
				return nil
			}
			seen[a.variant] = true
		}
		p.next() // début du corps
		var body []ast.Statement
		if p.curIs(token.LBRACE) {
			body = p.parseBlockBody(&ast.BlockStatement{}).Statements
		} else {
			body = p.parseStatements()
		}
		if p.peekIs(token.COMMA) {
			p.next()
		}
		if a.variant == "_" {
			hasWild, wild = true, body
			continue
		}
		a.body = body
		arms = append(arms, a)
	}
	if !p.expectPeek(token.RBRACE) {
		return nil
	}
	exhaustive := false
	if !hasWild && len(arms) > 0 {
		if e, ok := p.enumOf[arms[0].variant]; ok {
			exhaustive = true
			var missing []string
			for _, m := range p.variants[e] {
				if !seen[m] {
					missing = append(missing, m)
				}
			}
			if len(missing) > 0 {
				p.errorf("line %d: match is not exhaustive: missing %s (add them or a _ case)", line, strings.Join(missing, ", "))
				return nil
			}
		}
	}
	// Chaîne de if : du dernier cas au premier.
	var chain ast.Statement
	var alt *ast.BlockStatement
	if hasWild {
		alt = &ast.BlockStatement{Statements: wild}
	}
	for k := len(arms) - 1; k >= 0; k-- {
		a := arms[k]
		var stmts []ast.Statement
		for i, b := range a.binds {
			if b == "_" {
				continue
			}
			stmts = append(stmts, &ast.VariableDeclaration{Name: b, Line: a.line,
				Value: &ast.FieldAccess{Target: &ast.Identifier{Name: name, Line: a.line}, Field: p.fieldsOf[a.variant][i], Line: a.line}})
		}
		cond := &ast.InfixExpression{Operator: "==",
			Left:  &ast.CallExpression{Callee: "type_name", Arguments: []ast.Expression{&ast.Identifier{Name: name, Line: a.line}}, Line: a.line},
			Right: &ast.StringLiteral{Value: a.variant}}
		ifs := &ast.IfStatement{Condition: cond, Consequence: &ast.BlockStatement{Statements: append(stmts, a.body...)}, Alternative: alt}
		chain = ifs
		alt = &ast.BlockStatement{Statements: []ast.Statement{ifs}}
	}
	if ifs, ok := chain.(*ast.IfStatement); ok && exhaustive {
		ifs.Exhaustive = true
	}
	if chain == nil { // seulement _ (ou rien)
		chain = &ast.IfStatement{Condition: &ast.BooleanLiteral{Value: true}, Consequence: &ast.BlockStatement{Statements: wild}}
	}
	if subject == nil {
		return chain
	}
	return &ast.IfStatement{Condition: &ast.BooleanLiteral{Value: true}, Consequence: &ast.BlockStatement{Statements: []ast.Statement{
		&ast.VariableDeclaration{Name: name, Value: subject, Line: line}, chain}}}
}

func (p *Parser) parseFunctionDeclaration() ast.Statement {
	// Méthode : `func (r Type) nom(...)`, ou `func (r Pile[T]) nom(...)`.
	var recv *ast.Param
	var recvTypeParams []string
	line := p.cur.Pos.Line
	if p.peekIs(token.LPAREN) {
		p.next()
		if !p.expectPeek(token.IDENT) {
			return nil
		}
		recv = &ast.Param{Name: p.cur.Literal}
		if p.peekIs(token.REF) { // récepteur emprunté : (r ref [mut] Type)
			p.next()
			recv.Ref = true
			if p.peekIs(token.MUT) {
				p.next()
				recv.Mut = true
			}
		}
		if !p.expectPeek(token.IDENT) {
			return nil
		}
		recv.Type = p.cur.Literal
		if p.peekIs(token.LBRACKET) { // récepteur générique : (p Pile[T])
			p.next()
			recvTypeParams = p.parseTypeParamNames("method of " + recv.Type)
			if recvTypeParams == nil {
				return nil
			}
		}
		if !p.expectPeek(token.RPAREN) {
			return nil
		}
	}
	if !p.expectPeek(token.IDENT) {
		return nil
	}
	fn := &ast.FunctionDeclaration{Name: p.cur.Literal, Line: line, TypeParams: recvTypeParams}
	cons := map[string]string{}   // paramètre de type -> interface
	if p.peekIs(token.LBRACKET) { // paramètres de type [T, U Contrainte]
		p.next()
		for {
			if !p.expectPeek(token.IDENT) {
				return nil
			}
			t := p.cur.Literal
			fn.TypeParams = append(fn.TypeParams, t)
			if p.peekIs(token.IDENT) {
				p.next()
				cons[t] = p.cur.Literal
				if !p.noWrap {
					p.uses = append(p.uses, constraintUse{iface: p.cur.Literal, line: line})
				}
			}
			if !p.peekIs(token.COMMA) {
				break
			}
			p.next()
		}
		if !p.expectPeek(token.RBRACKET) {
			return nil
		}
	}
	if !p.expectPeek(token.LPAREN) {
		return nil
	}
	fn.Parameters = p.parseParameters()
	if len(cons) > 0 {
		fn.Constraints = cons
	}
	if recv != nil {
		name := fn.Name
		if p.methods == nil {
			p.methods = map[string][]methodInfo{}
			p.methodOf = map[string]string{}
		}
		p.methodOf[recv.Type+"__"+name] = name
		if _, ok := p.methods[name]; !ok {
			p.methodNames = append(p.methodNames, name)
		}
		mode := ""
		if recv.Ref && recv.Mut {
			mode = "ref mut "
		} else if recv.Ref {
			mode = "ref "
		}
		p.methods[name] = append(p.methods[name], methodInfo{typ: recv.Type, line: line, params: fn.Parameters, recv: mode})
		fn.Name = recv.Type + "__" + name
		fn.Parameters = append([]*ast.Param{recv}, fn.Parameters...)
	}
	// Type de retour optionnel : un IDENT entre `)` et `{`.
	if p.peekIs(token.IDENT) {
		p.next()
		fn.ReturnType = p.chanType(p.cur.Literal)
	}
	fn.Body = p.parseBlock()
	if recv == nil && len(cons) > 0 && !p.noWrap {
		name := fn.Name
		if w := p.genericWrapper(fn, name, line, cons); w != nil {
			fn.Name = name + "__g"
			if p.wrappers == nil {
				p.wrappers = map[string][]ast.Statement{}
			}
			p.wrappers[fn.Name] = w
		}
	}
	return fn
}

// parseTypeParamNames lit `T, U ]` (cur == '[' à l'entrée, cur == ']' à la
// sortie) : les paramètres de type d'une struct ou d'un récepteur de méthode.
func (p *Parser) parseTypeParamNames(what string) []string {
	var names []string
	for {
		if !p.expectPeek(token.IDENT) {
			return nil
		}
		names = append(names, p.cur.Literal)
		if p.peekIs(token.IDENT) {
			p.errorf("line %d: %s: a type parameter of a struct cannot have a constraint (write [%s])", p.cur.Pos.Line, what, p.cur.Literal)
			return nil
		}
		if !p.peekIs(token.COMMA) {
			break
		}
		p.next()
	}
	if !p.expectPeek(token.RBRACKET) {
		return nil
	}
	return names
}

// structTypeArgs lit les arguments de type `[int, string]` d'une struct
// (cur == nom de la struct, peek == '[') et renvoie `Nom[int, string]`.
func (p *Parser) structTypeArgs(t string) (string, []string) {
	p.next() // [
	var args []string
	for {
		if !p.expectPeek(token.IDENT) {
			return t, args
		}
		args = append(args, p.chanType(p.cur.Literal))
		if !p.peekIs(token.COMMA) {
			break
		}
		p.next()
	}
	p.expectPeek(token.RBRACKET)
	return t + "[" + strings.Join(args, ", ") + "]", args
}

// chanType complète un type composé `chan[T]`, `array[T]`, `map[K, V]` ou
// `Pile[T]` (struct générique) (cur == nom du type).
func (p *Parser) chanType(t string) string {
	if p.structNames[t] && p.peekIs(token.LBRACKET) {
		full, _ := p.structTypeArgs(t)
		return full
	}
	if (t != "chan" && t != "array" && t != "map") || !p.peekIs(token.LBRACKET) {
		return t
	}
	p.next()
	if !p.expectPeek(token.IDENT) {
		return t
	}
	elem := p.chanType(p.cur.Literal)
	if t == "map" { // map[K, V]
		if !p.expectPeek(token.COMMA) || !p.expectPeek(token.IDENT) {
			return t
		}
		val := p.chanType(p.cur.Literal)
		p.expectPeek(token.RBRACKET)
		return "map[" + elem + ", " + val + "]"
	}
	p.expectPeek(token.RBRACKET)
	return t + "[" + elem + "]"
}

// parseParameters lit une liste `nom Type, nom Type` (cur == '(' à l'entrée).
func (p *Parser) parseParameters() []*ast.Param {
	var params []*ast.Param
	if p.peekIs(token.RPAREN) {
		p.next()
		return params
	}
	parseOne := func() *ast.Param {
		p.next() // nom
		pr := &ast.Param{Name: p.cur.Literal}
		// type optionnel : [ 'ref' [ 'mut' ] ] IDENT
		if p.peekIs(token.REF) {
			p.next()
			pr.Ref = true
			if p.peekIs(token.MUT) {
				p.next()
				pr.Mut = true
			}
			if !p.expectPeek(token.IDENT) { // un emprunt exige un type
				return nil
			}
			pr.Type = p.chanType(p.cur.Literal)
		} else if p.peekIs(token.IDENT) { // type annoté (sinon paramètre non typé)
			p.next()
			pr.Type = p.chanType(p.cur.Literal)
		}
		return pr
	}
	if pr := parseOne(); pr != nil {
		params = append(params, pr)
	}
	for p.peekIs(token.COMMA) {
		p.next()
		if pr := parseOne(); pr != nil {
			params = append(params, pr)
		}
	}
	p.expectPeek(token.RPAREN)
	return params
}

func (p *Parser) parseIfStatement() ast.Statement {
	stmt := &ast.IfStatement{}
	p.next()
	stmt.Condition = p.parseExpression(LOWEST)
	stmt.Consequence = p.parseBlock()
	if p.peekIs(token.ELSE) {
		p.next()
		if p.peekIs(token.IF) {
			// `else if` : la branche alternative est un bloc contenant le if suivant.
			p.next()
			stmt.Alternative = &ast.BlockStatement{Statements: []ast.Statement{p.parseIfStatement()}}
		} else {
			stmt.Alternative = p.parseBlock()
		}
	}
	return stmt
}

func (p *Parser) parseWhileStatement() ast.Statement {
	stmt := &ast.WhileStatement{Line: p.cur.Pos.Line}
	p.next()
	stmt.Condition = p.parseExpression(LOWEST)
	stmt.Body = p.parseBlock()
	return stmt
}

// parseForStatement lit `for <var> in <iterable> { ... }`.
func (p *Parser) parseForStatement() ast.Statement {
	stmt := &ast.ForStatement{Line: p.cur.Pos.Line}
	if !p.expectPeek(token.IDENT) {
		return nil
	}
	stmt.Var = p.cur.Literal
	if !p.expectPeek(token.IN) {
		return nil
	}
	p.next()
	stmt.Iterable = p.parseExpression(LOWEST)
	stmt.Body = p.parseBlock()
	return stmt
}

// parseTryStatement lit `try { ... } catch [e] { ... }`.
func (p *Parser) parseTryStatement() ast.Statement {
	stmt := &ast.TryStatement{}
	stmt.Body = p.parseBlock()
	if !p.expectPeek(token.CATCH) {
		return nil
	}
	if p.peekIs(token.IDENT) {
		p.next()
		stmt.ErrVar = p.cur.Literal
	}
	stmt.Handler = p.parseBlock()
	return stmt
}

// parseSwitchStatement lit `switch <sujet> { case v, w { } default { } }`.
func (p *Parser) parseSwitchStatement() ast.Statement {
	stmt := &ast.SwitchStatement{Line: p.cur.Pos.Line}
	p.next() // passe 'switch', cur == début du sujet
	stmt.Subject = p.parseExpression(LOWEST)
	if !p.expectPeek(token.LBRACE) {
		return nil
	}
	for !p.peekIs(token.RBRACE) && !p.peekIs(token.EOF) {
		p.next() // cur == 'case' ou 'default'
		c := &ast.SwitchCase{}
		switch {
		case p.curIs(token.CASE):
			p.next() // première valeur
			c.Values = append(c.Values, p.parseExpression(LOWEST))
			for p.peekIs(token.COMMA) {
				p.next() // ','
				p.next() // valeur suivante
				c.Values = append(c.Values, p.parseExpression(LOWEST))
			}
			c.Body = p.parseBlock()
		case p.curIs(token.DEFAULT):
			c.Body = p.parseBlock()
		default:
			p.errorf("line %d: expected 'case' or 'default' in switch", p.cur.Pos.Line)
			return nil
		}
		stmt.Cases = append(stmt.Cases, c)
	}
	if !p.expectPeek(token.RBRACE) {
		return nil
	}
	return stmt
}

// ---------------------------------------------------------------------------
// Expressions (cœur de l'algorithme de Pratt)
// ---------------------------------------------------------------------------

func (p *Parser) parseExpression(precedence int) ast.Expression {
	left := p.parsePrefix()
	if left == nil {
		return nil
	}
	for !p.peekIs(token.SEMICOLON) && precedence < p.peekPrecedence() {
		switch p.peek.Type {
		case token.PLUS, token.MINUS, token.STAR, token.SLASH, token.PERCENT,
			token.EQ, token.NEQ, token.LT, token.GT, token.LE, token.GE,
			token.AND, token.OR:
			p.next()
			left = p.parseInfix(left)
		case token.LPAREN:
			p.next()
			left = p.parseCall(left)
		case token.LBRACKET:
			p.next()
			left = p.parseIndex(left)
		case token.DOT:
			p.next()
			left = p.parseFieldAccess(left)
		default:
			return left
		}
	}
	return left
}

func (p *Parser) parsePrefix() ast.Expression {
	switch p.cur.Type {
	case token.IDENT:
		if p.cur.Literal == "null" {
			return &ast.NullLiteral{}
		}
		if p.cur.Literal == "channel" && p.peekIs(token.LBRACKET) { // channel[T](n)
			line := p.cur.Pos.Line
			p.next()
			if !p.expectPeek(token.IDENT) {
				return nil
			}
			elem := p.chanType(p.cur.Literal)
			if !p.expectPeek(token.RBRACKET) || !p.expectPeek(token.LPAREN) {
				return nil
			}
			call := &ast.CallExpression{Callee: "channel", Line: line}
			call.Arguments = p.parseExpressionList(token.RPAREN)
			if len(call.Arguments) == 0 {
				call.Arguments = append(call.Arguments, &ast.IntegerLiteral{Value: 0})
			}
			call.Arguments = append(call.Arguments, &ast.StringLiteral{Value: elem})
			return call
		}
		// `m.nom` où m est l'alias d'un module : le nom préfixé du module.
		if p.aliases[p.cur.Literal] && p.peekIs(token.DOT) {
			alias := p.cur.Literal
			p.next()
			if !p.expectPeek(token.IDENT) {
				return nil
			}
			return &ast.Identifier{Name: alias + "__" + p.cur.Literal, Line: p.cur.Pos.Line}
		}
		// `Nom { ... }` est un littéral de structure si Nom est un type déclaré ;
		// `Pile[int]{ ... }` aussi, avec des arguments de type.
		if p.peekIs(token.LBRACE) && p.structNames[p.cur.Literal] {
			return p.parseStructLiteral(nil)
		}
		if p.peekIs(token.LBRACKET) && p.structNames[p.cur.Literal] {
			name := p.cur.Literal
			full, args := p.structTypeArgs(name)
			if !p.peekIs(token.LBRACE) {
				p.errorf("line %d: expected '{' after %s (a struct type is not a value)", p.cur.Pos.Line, full)
				return nil
			}
			p.cur.Literal = name
			return p.parseStructLiteral(args)
		}
		return &ast.Identifier{Name: p.cur.Literal, Line: p.cur.Pos.Line}
	case token.INT:
		return p.parseIntegerLiteral()
	case token.FLOAT:
		v, err := strconv.ParseFloat(p.cur.Literal, 64)
		if err != nil {
			p.errorf("line %d: invalid float '%s'", p.cur.Pos.Line, p.cur.Literal)
			return nil
		}
		return &ast.FloatLiteral{Value: v}
	case token.STRING:
		return &ast.StringLiteral{Value: p.cur.Literal}
	case token.TRUE:
		return &ast.BooleanLiteral{Value: true}
	case token.FALSE:
		return &ast.BooleanLiteral{Value: false}
	case token.LBRACKET:
		return p.parseArrayLiteral()
	case token.MINUS, token.BANG:
		op := p.cur.Literal
		p.next()
		return &ast.PrefixExpression{Operator: op, Right: p.parseExpression(PREFIX)}
	case token.REF:
		return p.parseBorrow()
	case token.FUNC:
		return p.parseFunctionLiteral()
	case token.LPAREN:
		p.next()
		expr := p.parseExpression(LOWEST)
		if !p.expectPeek(token.RPAREN) {
			return nil
		}
		return expr
	default:
		p.errorf("line %d: unexpected expression near '%s'", p.cur.Pos.Line, p.cur.Literal)
		return nil
	}
}

// parseFunctionLiteral lit une fonction anonyme `func(params) ret { ... }`.
func (p *Parser) parseFunctionLiteral() ast.Expression {
	lit := &ast.FunctionLiteral{Line: p.cur.Pos.Line}
	if !p.expectPeek(token.LPAREN) {
		return nil
	}
	lit.Parameters = p.parseParameters()
	if p.peekIs(token.IDENT) {
		p.next()
		lit.ReturnType = p.chanType(p.cur.Literal)
	}
	lit.Body = p.parseBlock()
	return lit
}

// parseBorrow lit `ref x` ou `ref mut x` (cur == 'ref' à l'entrée).
func (p *Parser) parseBorrow() ast.Expression {
	line := p.cur.Pos.Line
	mutable := false
	if p.peekIs(token.MUT) {
		p.next()
		mutable = true
	}
	if !p.peekIs(token.IDENT) {
		p.errorf("line %d: only a variable, an element or a field can be borrowed (found '%s')", p.peek.Pos.Line, p.peek.Literal)
		return nil
	}
	p.next()
	if !p.peekIs(token.LBRACKET) && !p.peekIs(token.DOT) {
		return &ast.BorrowExpression{Mutable: mutable, Name: p.cur.Literal, Line: line}
	}
	// Emprunt d'un élément ou d'un champ : ref t[i], ref mut p.x, ref t[i].f.
	// L'instruction devient : var __refN = place (retirée, sans copie) ;
	// l'instruction avec ref __refN ; place = __refN (voir parseStatements).
	root := p.cur.Literal
	var place ast.Expression = &ast.Identifier{Name: root, Line: p.cur.Pos.Line}
	for place != nil && (p.peekIs(token.LBRACKET) || p.peekIs(token.DOT)) {
		p.next()
		if p.curIs(token.LBRACKET) {
			place = p.parseIndex(place)
		} else {
			place = p.parseFieldAccess(place)
		}
	}
	if place == nil {
		return nil
	}
	back := copyPlace(place)
	if back == nil || p.peekIs(token.LPAREN) {
		p.errorf("line %d: ref of an element needs a simple place (no call in it)", line)
		return nil
	}
	switch pl := place.(type) {
	case *ast.IndexExpression:
		pl.Take = true
	case *ast.FieldAccess:
		pl.Take = true
	}
	p.borrowN++
	name := fmt.Sprintf("__ref%d", p.borrowN)
	p.pending = append(p.pending, elemBorrow{name: name, take: place, back: back, root: root, line: line})
	return &ast.BorrowExpression{Mutable: mutable, Name: name, Line: line}
}

// elemBorrow : un emprunt d'élément de l'instruction en cours.
type elemBorrow struct {
	name       string
	take, back ast.Expression
	root       string
	line       int
}

// parseStatements analyse une instruction ; si elle emprunte des éléments
// (ref t[i]), elle est entourée de leur extraction et de leur remise en place.
func (p *Parser) parseStatements() []ast.Statement {
	saved := p.pending
	p.pending = nil
	st := p.parseStatement()
	pend := p.pending
	p.pending = saved
	if st == nil {
		return nil
	}
	if len(pend) == 0 {
		return []ast.Statement{st}
	}
	switch st.(type) {
	case *ast.ExpressionStatement, *ast.VariableDeclaration, *ast.AssignStatement,
		*ast.FieldAssignStatement, *ast.IndexAssignStatement, *ast.ReturnStatement:
	default:
		p.errorf("line %d: ref of an element is only allowed in a var, assignment, return or call statement", pend[0].line)
		return nil
	}
	used := map[string]bool{}
	stmtNames([]ast.Statement{st}, used)
	roots := map[string]bool{}
	for _, b := range pend {
		if used[b.root] || roots[b.root] {
			p.errorf("line %d: %s is borrowed by ref in this statement and cannot be used elsewhere in it", b.line, b.root)
			return nil
		}
		roots[b.root] = true
	}
	var before, after []ast.Statement
	for _, b := range pend {
		before = append(before, &ast.VariableDeclaration{Name: b.name, Value: b.take, Line: b.line})
		val := &ast.Identifier{Name: b.name, Line: b.line}
		switch t := b.back.(type) {
		case *ast.IndexExpression:
			after = append(after, &ast.IndexAssignStatement{Target: t.Left, Index: t.Index, Value: val, Line: b.line})
		case *ast.FieldAccess:
			after = append(after, &ast.FieldAssignStatement{Target: t.Target, Field: t.Field, Value: val, Line: b.line})
		}
	}
	if ret, ok := st.(*ast.ReturnStatement); ok && ret.Value != nil {
		p.borrowN++
		tmp := fmt.Sprintf("__ref%d", p.borrowN)
		before = append(before, &ast.VariableDeclaration{Name: tmp, Value: ret.Value, Line: ret.Line})
		before = append(before, after...)
		return append(before, &ast.ReturnStatement{Value: &ast.Identifier{Name: tmp, Line: ret.Line}, Line: ret.Line})
	}
	return append(append(before, st), after...)
}

// stmtNames : noms lus, empruntés ou affectés dans des instructions (comme
// cap_stmts dans check.zix).
func stmtNames(list []ast.Statement, acc map[string]bool) {
	var e func(ast.Expression)
	e = func(x ast.Expression) {
		switch n := x.(type) {
		case *ast.Identifier:
			acc[n.Name] = true
		case *ast.BorrowExpression:
			acc[n.Name] = true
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
		case *ast.CallExpression:
			for _, a := range n.Arguments {
				e(a)
			}
		case *ast.ArrayLiteral:
			for _, y := range n.Elements {
				e(y)
			}
		case *ast.StructLiteral:
			for _, f := range n.Fields {
				e(f.Value)
			}
		case *ast.FunctionLiteral:
			stmtNames(n.Body.Statements, acc)
		}
	}
	for _, s := range list {
		switch n := s.(type) {
		case *ast.VariableDeclaration:
			e(n.Value)
		case *ast.AssignStatement:
			acc[n.Name] = true
			e(n.Value)
		case *ast.FieldAssignStatement:
			e(n.Target)
			e(n.Value)
		case *ast.IndexAssignStatement:
			e(n.Target)
			e(n.Index)
			e(n.Value)
		case *ast.ReturnStatement:
			if n.Value != nil {
				e(n.Value)
			}
		case *ast.ExpressionStatement:
			e(n.Expression)
		}
	}
}

func (p *Parser) parseIntegerLiteral() ast.Expression {
	v, err := strconv.ParseInt(p.cur.Literal, 10, 64)
	if err != nil {
		p.errorf("line %d: invalid integer '%s'", p.cur.Pos.Line, p.cur.Literal)
		return nil
	}
	return &ast.IntegerLiteral{Value: v}
}

func (p *Parser) parseInfix(left ast.Expression) ast.Expression {
	op := p.cur.Literal
	prec := precedences[p.cur.Type]
	p.next()
	return &ast.InfixExpression{Left: left, Operator: op, Right: p.parseExpression(prec)}
}

func (p *Parser) parseArrayLiteral() ast.Expression {
	arr := &ast.ArrayLiteral{}
	arr.Elements = p.parseExpressionList(token.RBRACKET)
	return arr
}

// parseCall traite `callee(args...)`. L'appel du résultat d'une expression
// (adder(5)(10), t[0](x)) devient __call(valeur, args...) : un builtin dont la
// valeur appelée est un argument ordinaire pour toutes les analyses.
// CallValue : builtin caché de l'appel d'une valeur calculée.
const CallValue = "__call"

func (p *Parser) parseCall(left ast.Expression) ast.Expression {
	// Appel de méthode : `x.f(a, b)` est l'appel `f(x, a, b)` (syntaxe d'appel
	// uniforme) ; marche avec les fonctions de l'utilisateur et les builtins.
	if fa, ok := left.(*ast.FieldAccess); ok {
		call := &ast.CallExpression{Callee: fa.Field, Line: fa.Line, Method: true}
		call.Arguments = append([]ast.Expression{fa.Target}, p.parseExpressionList(token.RPAREN)...)
		return call
	}
	ident, ok := left.(*ast.Identifier)
	if !ok {
		if left == nil {
			return nil
		}
		call := &ast.CallExpression{Callee: CallValue, Line: p.cur.Pos.Line}
		call.Arguments = append([]ast.Expression{left}, p.parseExpressionList(token.RPAREN)...)
		return call
	}
	call := &ast.CallExpression{Callee: ident.Name, Line: ident.Line}
	call.Arguments = p.parseExpressionList(token.RPAREN)
	return call
}

// parseStructLiteral traite `Nom { champ: valeur, ... }` (cur == Nom à l'entrée).
func (p *Parser) parseStructLiteral(typeArgs []string) ast.Expression {
	lit := &ast.StructLiteral{Name: p.cur.Literal, TypeArgs: typeArgs, Line: p.cur.Pos.Line}
	p.expectPeek(token.LBRACE) // cur = {
	if p.peekIs(token.RBRACE) {
		p.next()
		return lit
	}
	for {
		if !p.expectPeek(token.IDENT) {
			return nil
		}
		field := p.field(p.cur.Literal)
		if !p.expectPeek(token.COLON) {
			return nil
		}
		p.next()
		val := p.parseExpression(LOWEST)
		lit.Fields = append(lit.Fields, &ast.StructField{Name: field, Value: val})
		if p.peekIs(token.COMMA) {
			p.next()
			continue
		}
		break
	}
	if !p.expectPeek(token.RBRACE) {
		return nil
	}
	return lit
}

// parseFieldAccess traite `left.champ` (cur == '.' à l'entrée).
func (p *Parser) parseFieldAccess(left ast.Expression) ast.Expression {
	fa := &ast.FieldAccess{Target: left, Line: p.cur.Pos.Line}
	if !p.expectPeek(token.IDENT) {
		return nil
	}
	fa.Field = p.field(p.cur.Literal)
	return fa
}

// parseIndex traite `left[index]` (cur == '[' à l'entrée).
func (p *Parser) parseIndex(left ast.Expression) ast.Expression {
	ix := &ast.IndexExpression{Left: left, Line: p.cur.Pos.Line}
	p.next()
	ix.Index = p.parseExpression(LOWEST)
	if !p.expectPeek(token.RBRACKET) {
		return nil
	}
	return ix
}

// parseExpressionList lit une liste séparée par des virgules jusqu'à `end`.
// Le token courant est le délimiteur ouvrant à l'appel.
func (p *Parser) parseExpressionList(end token.Type) []ast.Expression {
	var list []ast.Expression
	if p.peekIs(end) {
		p.next()
		return list
	}
	p.next()
	list = append(list, p.parseExpression(LOWEST))
	for p.peekIs(token.COMMA) {
		p.next()
		p.next()
		list = append(list, p.parseExpression(LOWEST))
	}
	p.expectPeek(end)
	return list
}
