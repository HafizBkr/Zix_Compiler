package ctranspile

// Mode DYNAMIQUE du transpileur C : il couvre TOUT le langage.
//
// Le C généré manipule des valeurs Zix (type V du runtime zrt.c, recopié en
// tête du fichier) et reproduit la sémantique de l'interpréteur :
//   - code en forme normale A : chaque sous-expression est calculée dans un
//     temporaire, dans l'ordre (C ne fixe pas l'ordre d'évaluation des
//     arguments, Zix évalue de gauche à droite) ;
//   - closures : les lambdas et fonctions locales deviennent des fonctions C
//     de premier niveau ; une variable capturée vit dans une cellule partagée ;
//   - try / catch : setjmp / longjmp (les locales d'une fonction qui contient
//     un try sont volatile, comme l'exige la norme C) ;
//   - la ligne courante (messages d'erreur) est notée aux mêmes nœuds et au
//     même moment que dans l'interpréteur ;
//   - mémoire : sans GC ; chaque valeur est libérée par son propriétaire
//     (mode strict), ou par comptage de références en mode partagé.

import (
	_ "embed"
	"fmt"
	"math"
	"strconv"
	"strings"

	"hafizbkrcompiler/ast"
	"hafizbkrcompiler/compiler"
	"hafizbkrcompiler/interp"
)

//go:embed zrt.c.in
var runtimeC string

type cvar struct {
	access string // expression C (lvalue) qui désigne la valeur
	ref    bool   // peut contenir un emprunt (lecture / écriture à travers)
	fn     *cfn   // fonction propriétaire (nil : globale)
	boxed  bool   // vit dans une cellule (capturée par une closure)
	cname  string // nom de la variable C (locale) qui contient la valeur ou la cellule
}

type cloop struct{ tryDepth, dropDepth int }

type cfn struct {
	outer    *cfn
	captured map[string]bool
	free     []*cvar         // pour chaque cellule capturée : le symbole côté parent
	freeSyms map[*cvar]*cvar // symbole d'origine -> symbole libre
	tries    []int           // identifiants des try ouverts (dans cette fonction)
	loops    []cloop
	volatile bool // la fonction contient un try
	isMain   bool
	hints    map[string]string // types probables (boucles natives, voir native.go)
}

type cdyn struct {
	out      *strings.Builder
	indent   int
	protos   strings.Builder
	funcs    strings.Builder
	statics  strings.Builder
	inNative bool // version générique d'une boucle native en cours
	consts   []string
	constIdx map[string]int
	globals  map[string]*cvar
	nglobals int
	structs  map[string]*ast.StructDeclaration
	enums    map[string]bool
	topFuncs map[string]*ast.FunctionDeclaration
	assigned map[string]bool
	scopes   []map[string]*cvar
	fn       *cfn
	tmp      int
	errs     []string

	// Sans GC (-strict -nogc) : chaque valeur est libérée par son propriétaire.
	nogc     bool
	pending  []string   // temporaires possédés de l'instruction en cours
	drops    [][]string // par portée : variables à libérer en sortie
	fnBase   int        // première portée de la fonction en cours
	noDrop   bool       // declare : variable empruntée (boucle for)
	unwind   bool       // le programme rattrape des erreurs (try) : cadres de nettoyage
	slots    int        // variables possédées enregistrées (cadre de la fonction)
	slotMax  int
	slotMark []int // par portée : nombre de variables enregistrées à son entrée
}

// GenerateNoGC : C sans ramasse-miettes, pour un programme vérifié et réécrit
// par le mode strict (ownership.NewStrict) : propriété unique, libérations
// insérées à la compilation.
func GenerateNoGC(prog *ast.Program) (string, []string) {
	return generateDynamicMode(prog, true)
}

// generateDynamic produit un programme C complet et autonome, sans GC : en
// mode strict (propriété unique) les libérations suivent les propriétaires ;
// un programme en mode partagé est géré par comptage de références.
func generateDynamic(prog *ast.Program) (string, []string) {
	return generateDynamicMode(prog, true)
}

func generateDynamicMode(prog *ast.Program, nogc bool) (string, []string) {
	g := &cdyn{nogc: nogc, unwind: nogc && anyTry(prog.Statements),
		constIdx: map[string]int{},
		globals:  map[string]*cvar{},
		structs:  map[string]*ast.StructDeclaration{},
		enums:    map[string]bool{},
		topFuncs: map[string]*ast.FunctionDeclaration{},
		assigned: map[string]bool{},
	}
	g.scan(prog.Statements)
	for _, name := range sortedNames(g.structs) {
		fmt.Fprintf(&g.statics, "static const char *zsf_%s[] = {%s};\n", name, cStrings(g.structs[name].Fields))
	}
	// Globales : variables et fonctions de premier niveau (zg[i]).
	addGlobal := func(name string) {
		if g.globals[name] == nil {
			g.globals[name] = &cvar{access: fmt.Sprintf("zg[%d]", g.nglobals)}
			g.nglobals++
		}
	}
	for _, s := range prog.Statements {
		switch n := s.(type) {
		case *ast.VariableDeclaration:
			addGlobal(n.Name)
		case *ast.FunctionDeclaration:
			addGlobal(n.Name)
			g.topFuncs[n.Name] = n
		}
	}
	g.scopes = []map[string]*cvar{g.globals}
	g.drops = [][]string{nil}

	for _, s := range prog.Statements {
		if fn, ok := s.(*ast.FunctionDeclaration); ok {
			g.topFunction(fn)
		}
	}

	var main strings.Builder
	g.out, g.indent = &main, 1
	g.fn = &cfn{isMain: true, freeSyms: map[*cvar]*cvar{},
		captured: compiler.CapturedNames(nil, prog.Statements), volatile: hasTry(prog.Statements),
		hints: nativeHints(nil, prog.Statements)}
	g.slots, g.slotMax, g.slotMark = 0, 0, []int{0}
	main.WriteString(frameMarker)
	for _, s := range prog.Statements {
		if _, ok := s.(*ast.FunctionDeclaration); !ok {
			g.stmt(s)
		}
	}
	mainBody := g.frameDecl(main.String(), g.fn.volatile)
	main.Reset()
	main.WriteString(mainBody)

	// Noms des paramètres des fonctions de premier niveau (avant d'écrire les
	// déclarations statiques, qui les contiennent).
	topParams := map[string]string{}
	for _, s := range prog.Statements {
		if fn, ok := s.(*ast.FunctionDeclaration); ok {
			topParams[fn.Name] = g.paramArray(fn.Parameters)
		}
	}

	var out strings.Builder
	out.WriteString(runtimeC)
	out.WriteString("\n/* ======== programme généré par zix -c (mode dynamique) ======== */\n")
	fmt.Fprintf(&out, "static V zk[%d];\nstatic V zg[%d];\n", max1(len(g.consts)), max1(g.nglobals))
	out.WriteString(g.statics.String())
	out.WriteString(g.protos.String())
	out.WriteString("\n")
	out.WriteString(g.funcs.String())
	out.WriteString("int main(int argc, char **argv) {\n")
	out.WriteString("\tzrt_init(argc, argv, (char *)__builtin_frame_address(0) + 256);\n")
	for k, c := range g.consts {
		fmt.Fprintf(&out, "\tzk[%d] = %s;\n", k, c)
		if g.nogc {
			fmt.Fprintf(&out, "\tzimmortal(zk[%d]);\n", k) // constantes : jamais libérées
		}
	}
	for _, s := range prog.Statements {
		if fn, ok := s.(*ast.FunctionDeclaration); ok {
			fmt.Fprintf(&out, "\t%s = zr_func(%s, %d, %s, zw_%s, 0, NULL);\n", g.globals[fn.Name].access,
				cQuote(fn.Name), len(fn.Parameters), topParams[fn.Name], fn.Name)
			if g.nogc {
				fmt.Fprintf(&out, "\tzimmortal(%s);\n", g.globals[fn.Name].access)
			}
		}
	}
	out.WriteString(main.String())
	if g.nogc { // fin du programme : les globales sont libérées
		for k := g.nglobals - 1; k >= 0; k-- {
			fmt.Fprintf(&out, "\tzdrop(zg[%d]);\n", k)
		}
		out.WriteString("\tzrt_finish();\n")
	}
	out.WriteString("\tfflush(stdout);\n\treturn 0;\n}\n")
	return out.String(), g.errs
}

func max1(n int) int {
	if n < 1 {
		return 1
	}
	return n
}

func sortedNames(m map[string]*ast.StructDeclaration) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	for i := 1; i < len(out); i++ {
		for j := i; j > 0 && out[j] < out[j-1]; j-- {
			out[j], out[j-1] = out[j-1], out[j]
		}
	}
	return out
}

// anyTry : le programme (fonctions et lambdas comprises) contient-il un try ?
func anyTry(stmts []ast.Statement) bool {
	found := false
	var walkS func([]ast.Statement)
	var walkE func(ast.Expression)
	walkE = func(e ast.Expression) {
		switch n := e.(type) {
		case *ast.FunctionLiteral:
			walkS(n.Body.Statements)
		case *ast.CallExpression:
			for _, a := range n.Arguments {
				walkE(a)
			}
		case *ast.InfixExpression:
			walkE(n.Left)
			walkE(n.Right)
		case *ast.PrefixExpression:
			walkE(n.Right)
		case *ast.ArrayLiteral:
			for _, x := range n.Elements {
				walkE(x)
			}
		case *ast.StructLiteral:
			for _, f := range n.Fields {
				walkE(f.Value)
			}
		case *ast.IndexExpression:
			walkE(n.Left)
			walkE(n.Index)
		case *ast.FieldAccess:
			walkE(n.Target)
		}
	}
	walkS = func(list []ast.Statement) {
		for _, s := range list {
			switch n := s.(type) {
			case *ast.TryStatement:
				found = true
			case *ast.FunctionDeclaration:
				walkS(n.Body.Statements)
			case *ast.VariableDeclaration:
				walkE(n.Value)
			case *ast.AssignStatement:
				walkE(n.Value)
			case *ast.ExpressionStatement:
				walkE(n.Expression)
			case *ast.ReturnStatement:
				if n.Value != nil {
					walkE(n.Value)
				}
			case *ast.IfStatement:
				walkE(n.Condition)
				walkS(n.Consequence.Statements)
				if n.Alternative != nil {
					walkS(n.Alternative.Statements)
				}
			case *ast.WhileStatement:
				walkE(n.Condition)
				walkS(n.Body.Statements)
			case *ast.ForStatement:
				walkE(n.Iterable)
				walkS(n.Body.Statements)
			case *ast.SwitchStatement:
				for _, c := range n.Cases {
					walkS(c.Body.Statements)
				}
			case *ast.FieldAssignStatement:
				walkE(n.Value)
			case *ast.IndexAssignStatement:
				walkE(n.Value)
			}
		}
	}
	walkS(stmts)
	return found
}

// hasTry : la fonction (hors fonctions imbriquées) contient-elle un try ?
func hasTry(stmts []ast.Statement) bool {
	for _, s := range stmts {
		switch n := s.(type) {
		case *ast.TryStatement:
			return true
		case *ast.IfStatement:
			if hasTry(n.Consequence.Statements) || (n.Alternative != nil && hasTry(n.Alternative.Statements)) {
				return true
			}
		case *ast.WhileStatement:
			if hasTry(n.Body.Statements) {
				return true
			}
		case *ast.ForStatement:
			if hasTry(n.Body.Statements) {
				return true
			}
		case *ast.SwitchStatement:
			for _, c := range n.Cases {
				if hasTry(c.Body.Statements) {
					return true
				}
			}
		}
	}
	return false
}

// scan relève structs, énums et noms réaffectés.
func (g *cdyn) scan(stmts []ast.Statement) {
	var walkS func([]ast.Statement)
	var walkE func(ast.Expression)
	walkE = func(e ast.Expression) {
		switch n := e.(type) {
		case *ast.FunctionLiteral:
			walkS(n.Body.Statements)
		case *ast.InfixExpression:
			walkE(n.Left)
			walkE(n.Right)
		case *ast.PrefixExpression:
			walkE(n.Right)
		case *ast.CallExpression:
			for _, a := range n.Arguments {
				walkE(a)
			}
		case *ast.ArrayLiteral:
			for _, a := range n.Elements {
				walkE(a)
			}
		case *ast.IndexExpression:
			walkE(n.Left)
			walkE(n.Index)
		case *ast.FieldAccess:
			walkE(n.Target)
		case *ast.StructLiteral:
			for _, f := range n.Fields {
				walkE(f.Value)
			}
		}
	}
	walkS = func(list []ast.Statement) {
		for _, s := range list {
			switch n := s.(type) {
			case *ast.StructDeclaration:
				g.structs[n.Name] = n
			case *ast.EnumDeclaration:
				g.enums[n.Name] = true
			case *ast.AssignStatement:
				g.assigned[n.Name] = true
				walkE(n.Value)
			case *ast.VariableDeclaration:
				walkE(n.Value)
			case *ast.ExpressionStatement:
				walkE(n.Expression)
			case *ast.ReturnStatement:
				if n.Value != nil {
					walkE(n.Value)
				}
			case *ast.FunctionDeclaration:
				walkS(n.Body.Statements)
			case *ast.IfStatement:
				walkE(n.Condition)
				walkS(n.Consequence.Statements)
				if n.Alternative != nil {
					walkS(n.Alternative.Statements)
				}
			case *ast.WhileStatement:
				walkE(n.Condition)
				walkS(n.Body.Statements)
			case *ast.ForStatement:
				walkE(n.Iterable)
				walkS(n.Body.Statements)
			case *ast.SwitchStatement:
				walkE(n.Subject)
				for _, c := range n.Cases {
					for _, v := range c.Values {
						walkE(v)
					}
					walkS(c.Body.Statements)
				}
			case *ast.TryStatement:
				walkS(n.Body.Statements)
				walkS(n.Handler.Statements)
			case *ast.FieldAssignStatement:
				walkE(n.Target)
				walkE(n.Value)
			case *ast.IndexAssignStatement:
				walkE(n.Target)
				walkE(n.Index)
				walkE(n.Value)
			}
		}
	}
	walkS(stmts)
}

// --- émission ----------------------------------------------------------------

func (g *cdyn) line(format string, args ...any) {
	g.out.WriteString(strings.Repeat("\t", g.indent))
	fmt.Fprintf(g.out, format, args...)
	g.out.WriteByte('\n')
}

func (g *cdyn) errorf(format string, args ...any) {
	g.errs = append(g.errs, fmt.Sprintf("C transpiler: "+format, args...))
}

func (g *cdyn) vtype() string {
	if g.fn.volatile {
		return "volatile V"
	}
	return "V"
}

// temp range une valeur dans un nouveau temporaire (ordre d'évaluation figé).
// Sans GC, c'est un résultat possédé (+1) : libéré en fin d'instruction s'il
// n'est pas transmis à un propriétaire.
func (g *cdyn) temp(cexpr string) string {
	name := g.btemp(cexpr)
	if g.nogc {
		g.pending = append(g.pending, name)
		g.register(name) // libéré aussi si une erreur interrompt l'instruction
	}
	return name
}

// register inscrit une variable C possédée dans le cadre de la fonction.
func (g *cdyn) register(cname string) {
	if !g.unwind {
		return // sans try, une erreur termine le programme : rien à nettoyer
	}
	g.line("zsl[%d] = (V *)&%s; zfr.n = %d;", g.slots, cname, g.slots+1)
	g.slots++
	if g.slots > g.slotMax {
		g.slotMax = g.slots
	}
}

// tmark : état des temporaires (pour les libérer jusqu'à ce point).
type tmark struct{ p, s int }

func (g *cdyn) tmark() tmark { return tmark{len(g.pending), g.slots} }

// handOver : le temporaire t passe à un nouveau propriétaire ; il est vidé
// (pour ne pas être libéré deux fois) et sa valeur transite par une copie.
func (g *cdyn) handOver(t string) string {
	if !g.nogc || !g.take(t) {
		return t
	}
	g.tmp++
	u := fmt.Sprintf("u%d", g.tmp)
	g.line("V %s = %s; %s = ZNIL;", u, t, t)
	return u
}

// btemp : temporaire emprunté (lecture d'une variable) : jamais libéré.
func (g *cdyn) btemp(cexpr string) string {
	g.tmp++
	name := fmt.Sprintf("t%d", g.tmp)
	g.line("%s %s = %s;", g.vtype(), name, cexpr)
	return name
}

// take : le temporaire possédé t change de propriétaire (plus libéré ici).
func (g *cdyn) take(t string) bool {
	for k := len(g.pending) - 1; k >= 0; k-- {
		if g.pending[k] == t {
			g.pending = append(g.pending[:k], g.pending[k+1:]...)
			return true
		}
	}
	return false
}

// flush libère les temporaires possédés créés depuis m et les retire du cadre.
func (g *cdyn) flush(m tmark) {
	if !g.nogc {
		return
	}
	for k := len(g.pending) - 1; k >= m.p; k-- {
		g.line("zdrop(%s);", g.pending[k])
	}
	if len(g.pending) > m.p {
		g.pending = g.pending[:m.p]
	}
	if g.unwind && g.slots > m.s {
		g.line("zfr.n = %d;", m.s)
		g.slots = m.s
	}
}

// own calcule e pour un nouveau propriétaire (variable, argument par valeur,
// élément stocké, retour) et renvoie une valeur qui lui appartient : un
// temporaire possédé, une variable déplacée (vidée), ou une valeur retenue.
func (g *cdyn) own(e ast.Expression) string {
	val := g.expr(e)
	if !g.nogc {
		return val
	}
	if u := g.handOver(val); u != val {
		return u
	}
	if id, ok := e.(*ast.Identifier); ok && id.Moved {
		if v := g.lookup(id.Name); v != nil && !v.ref {
			g.line("%s = ZNIL;", v.access) // déplacée : la source ne possède plus rien
			return val
		}
	}
	g.line("zretain(%s);", val)
	return val
}

// dropFrom libère les variables des portées level.. (de la plus interne).
func (g *cdyn) dropFrom(level int) {
	if !g.nogc {
		return
	}
	for k := len(g.drops) - 1; k >= level && k >= 0; k-- {
		for i := len(g.drops[k]) - 1; i >= 0; i-- {
			g.line("zdrop(%s);", g.drops[k][i])
		}
	}
}

// constant : valeur constante initialisée au démarrage (zk[i], racine du GC).
func (g *cdyn) constant(init string) string {
	if k, ok := g.constIdx[init]; ok {
		return fmt.Sprintf("zk[%d]", k)
	}
	k := len(g.consts)
	g.consts = append(g.consts, init)
	g.constIdx[init] = k
	return fmt.Sprintf("zk[%d]", k)
}

func (g *cdyn) setLine(line int) {
	if line > 0 {
		g.line("zline = %d;", line)
	}
}

// cQuote : littéral de chaîne C exact (octets non imprimables en octal).
func cQuote(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c == '"' || c == '\\' || c == '?':
			b.WriteByte('\\')
			b.WriteByte(c)
		case c >= 0x20 && c < 0x7f:
			b.WriteByte(c)
		default:
			fmt.Fprintf(&b, "\\%03o", c)
		}
	}
	b.WriteByte('"')
	return b.String()
}

func cStrings(list []string) string {
	q := make([]string, len(list))
	for k, s := range list {
		q[k] = cQuote(s)
	}
	if len(q) == 0 {
		return "NULL"
	}
	return strings.Join(q, ", ")
}

// paramArray : tableau statique des noms de paramètres (affichage des fonctions).
func (g *cdyn) paramArray(ps []*ast.Param) string {
	if len(ps) == 0 {
		return "NULL"
	}
	g.tmp++
	name := fmt.Sprintf("zp_%d", g.tmp)
	names := make([]string, len(ps))
	for k, p := range ps {
		names[k] = p.Name
	}
	fmt.Fprintf(&g.statics, "static const char *%s[] = {%s};\n", name, cStrings(names))
	return name
}

// --- portées et variables ----------------------------------------------------

func (g *cdyn) push() {
	g.scopes = append(g.scopes, map[string]*cvar{})
	g.drops = append(g.drops, nil)
	g.slotMark = append(g.slotMark, g.slots)
}
func (g *cdyn) pop() {
	g.scopes = g.scopes[:len(g.scopes)-1]
	g.drops = g.drops[:len(g.drops)-1]
	mark := g.slotMark[len(g.slotMark)-1]
	g.slotMark = g.slotMark[:len(g.slotMark)-1]
	if g.unwind && g.slots != mark { // les variables de la portée ne sont plus vivantes
		g.line("zfr.n = %d;", mark)
		g.slots = mark
	}
}

// frameMarker : remplacé par la déclaration du cadre de la fonction
// (variables possédées) une fois sa taille connue.
const frameMarker = "\t/*@ZFRAME@*/\n"

func (g *cdyn) frameDecl(body string, volatile bool) string {
	if !g.unwind {
		return strings.Replace(body, frameMarker, "", 1)
	}
	q := ""
	if volatile {
		q = "volatile "
	}
	decl := fmt.Sprintf("\tV *zsl[%d]; %sZFrame zfr = {zsl, 0, zframe_top}; zframe_top = (ZFrame *)&zfr;\n", max1(g.slotMax), q)
	return strings.Replace(body, frameMarker, decl, 1)
}

// leaveFrame : la fonction se termine, son cadre n'est plus le cadre courant.
func (g *cdyn) leaveFrame() {
	if g.unwind {
		g.line("zframe_top = zfr.prev;")
	}
}

func (g *cdyn) lookup(name string) *cvar {
	for k := len(g.scopes) - 1; k >= 0; k-- {
		v, ok := g.scopes[k][name]
		if !ok {
			continue
		}
		if v.fn == nil || v.fn == g.fn {
			return v
		}
		return g.capture(g.fn, v)
	}
	return nil
}

// capture rend une locale d'une fonction englobante accessible (cellule).
func (g *cdyn) capture(fn *cfn, v *cvar) *cvar {
	if v.fn == fn {
		return v
	}
	if f, ok := fn.freeSyms[v]; ok {
		return f
	}
	if !v.boxed {
		g.errorf("internal: captured variable is not boxed (%s)", v.access)
	}
	parent := g.capture(fn.outer, v)
	f := &cvar{access: fmt.Sprintf("self->free[%d]->v", len(fn.free)), ref: v.ref, fn: fn, boxed: true}
	fn.free = append(fn.free, parent)
	fn.freeSyms[v] = f
	return f
}

// cellOf : la cellule d'une variable capturée, vue depuis la fonction courante.
func cellOf(v *cvar) string {
	if v.cname != "" {
		return fmt.Sprintf("((ZCell *)%s.u.p)", v.cname)
	}
	return strings.TrimSuffix(v.access, "->v") // self->free[k]
}

func (g *cdyn) read(v *cvar) string {
	if v.ref {
		return "zr_deref(" + v.access + ")"
	}
	return v.access
}

func (g *cdyn) store(v *cvar, val, name string) {
	if v.ref {
		g.line("zr_store((V *)&%s, %s, %s);", v.access, val, cQuote(name))
		return
	}
	if g.nogc {
		g.line("{ V zo = %s; %s = %s; zdrop(zo); }", v.access, v.access, val)
		return
	}
	g.line("%s = %s;", v.access, val)
}

// declare déclare name dans la portée courante (réaffectation si elle y existe).
func (g *cdyn) declare(name, val string, ref bool) {
	scope := g.scopes[len(g.scopes)-1]
	if v, ok := scope[name]; ok {
		v.ref = v.ref || ref
		if g.nogc {
			g.line("{ V zo = %s; %s = %s; zdrop(zo); }", v.access, v.access, val)
		} else {
			g.line("%s = %s;", v.access, val)
		}
		return
	}
	if len(g.scopes) == 1 { // premier niveau : globale
		v := g.globals[name]
		v.ref = v.ref || ref
		scope[name] = v
		if g.nogc {
			g.line("{ V zo = %s; %s = %s; zdrop(zo); }", v.access, v.access, val)
		} else {
			g.line("%s = %s;", v.access, val)
		}
		return
	}
	g.tmp++
	cname := fmt.Sprintf("v_%s_%d", name, g.tmp)
	v := &cvar{access: cname, ref: ref, fn: g.fn, cname: cname}
	if g.fn.captured[name] {
		v.boxed = true
		v.access = "ZC(" + cname + ")"
		g.line("%s %s = zr_cell(%s);", g.vtype(), cname, val)
	} else {
		g.line("%s %s = %s;", g.vtype(), cname, val)
	}
	scope[name] = v
	if g.nogc && !g.noDrop {
		g.drops[len(g.drops)-1] = append(g.drops[len(g.drops)-1], cname)
		g.register(cname)
	}
}

// --- fonctions ----------------------------------------------------------------

// bindParams déclare les paramètres (copiés dans des locales, en cellule si
// capturés) ; src(k) donne l'expression C du k-ième argument.
func (g *cdyn) bindParams(ps []*ast.Param, src func(int) string) {
	for k, p := range ps {
		g.declare(p.Name, src(k), p.Ref || p.Type == "")
	}
}

func (g *cdyn) topFunction(fn *ast.FunctionDeclaration) {
	var b strings.Builder
	params := make([]string, len(fn.Parameters))
	for k, p := range fn.Parameters {
		params[k] = "V p_" + p.Name
	}
	sig := strings.Join(params, ", ")
	if sig == "" {
		sig = "void"
	}
	fmt.Fprintf(&g.protos, "static V zt_%s(%s);\n", fn.Name, sig)
	fmt.Fprintf(&g.protos, "static V zw_%s(ZFunc *self, V *a, int64_t n);\n", fn.Name)

	saved := g.saveState()
	g.out, g.indent = &b, 1
	g.scopes = []map[string]*cvar{g.globals, {}}
	g.drops, g.fnBase, g.pending = [][]string{nil, nil}, 1, nil
	g.slots, g.slotMax, g.slotMark = 0, 0, []int{0, 0}
	g.fn = &cfn{freeSyms: map[*cvar]*cvar{}, captured: compiler.CapturedNames(paramNamesOf(fn.Parameters), fn.Body.Statements),
		volatile: hasTry(fn.Body.Statements), hints: nativeHints(fn.Parameters, fn.Body.Statements)}
	b.WriteString(frameMarker)
	g.bindParams(fn.Parameters, func(k int) string { return "p_" + fn.Parameters[k].Name })
	for _, s := range fn.Body.Statements {
		g.stmt(s)
	}
	g.dropFrom(g.fnBase)
	g.leaveFrame()
	g.line("return ZNIL;")
	body := g.frameDecl(b.String(), g.fn.volatile)
	b.Reset()
	b.WriteString(body)
	g.restoreState(saved)

	// zt_ : enregistre l'appel dans la pile (affichée si une erreur n'est pas
	// rattrapée) puis exécute le corps zu_.
	fmt.Fprintf(&g.protos, "static V zu_%s(%s);\n", fn.Name, sig)
	fmt.Fprintf(&g.funcs, "static V zu_%s(%s) {\n%s}\n", fn.Name, sig, b.String())
	fmt.Fprintf(&g.funcs, "static V zt_%s(%s) { zstk_push(%q); V r = zu_%s(%s); zstk_n--; return r; }\n",
		fn.Name, sig, fn.Name, fn.Name, strings.Join(paramNamesC(fn.Parameters), ", "))
	args := make([]string, len(fn.Parameters))
	for k := range fn.Parameters {
		args[k] = fmt.Sprintf("a[%d]", k)
	}
	// zw_ : la fonction comme valeur ; zr_call l'a déjà entrée dans la pile.
	fmt.Fprintf(&g.funcs, "static V zw_%s(ZFunc *self, V *a, int64_t n) { (void)self; (void)n; return zu_%s(%s); }\n\n",
		fn.Name, fn.Name, strings.Join(args, ", "))
}

func paramNamesC(ps []*ast.Param) []string {
	out := make([]string, len(ps))
	for k, p := range ps {
		out[k] = "p_" + p.Name
	}
	return out
}

func paramNamesOf(ps []*ast.Param) []string {
	out := make([]string, len(ps))
	for k, p := range ps {
		out[k] = p.Name
	}
	return out
}

type cstate struct {
	out     *strings.Builder
	indent  int
	scopes  []map[string]*cvar
	fn      *cfn
	drops   [][]string
	fnBase  int
	pending []string
	slots   int
	slotMax int
	marks   []int
}

func (g *cdyn) saveState() cstate {
	return cstate{g.out, g.indent, g.scopes, g.fn, g.drops, g.fnBase, g.pending, g.slots, g.slotMax, g.slotMark}
}
func (g *cdyn) restoreState(s cstate) {
	g.out, g.indent, g.scopes, g.fn = s.out, s.indent, s.scopes, s.fn
	g.drops, g.fnBase, g.pending = s.drops, s.fnBase, s.pending
	g.slots, g.slotMax, g.slotMark = s.slots, s.slotMax, s.marks
}

// closure génère une fonction C (lambda ou fonction locale) et renvoie
// l'expression qui crée la valeur fonction avec ses cellules capturées.
func (g *cdyn) closure(name string, ps []*ast.Param, body *ast.BlockStatement) string {
	g.tmp++
	id := g.tmp
	var b strings.Builder
	saved := g.saveState()
	g.out, g.indent = &b, 1
	g.scopes = append(append([]map[string]*cvar{}, g.scopes...), map[string]*cvar{})
	g.drops = make([][]string, len(g.scopes)) // les variables des fonctions englobantes ne sont pas à elle
	g.fnBase, g.pending = len(g.scopes)-1, nil
	g.slots, g.slotMax, g.slotMark = 0, 0, make([]int, len(g.scopes))
	g.fn = &cfn{outer: saved.fn, freeSyms: map[*cvar]*cvar{},
		captured: compiler.CapturedNames(paramNamesOf(ps), body.Statements), volatile: hasTry(body.Statements),
		hints: nativeHints(ps, body.Statements)}
	fn := g.fn
	b.WriteString(frameMarker)
	g.bindParams(ps, func(k int) string { return fmt.Sprintf("a[%d]", k) })
	for _, s := range body.Statements {
		g.stmt(s)
	}
	g.dropFrom(g.fnBase)
	g.leaveFrame()
	g.line("return ZNIL;")
	cbody := g.frameDecl(b.String(), fn.volatile)
	b.Reset()
	b.WriteString(cbody)
	g.restoreState(saved)

	fmt.Fprintf(&g.protos, "static V zl_%d(ZFunc *self, V *a, int64_t n);\n", id)
	fmt.Fprintf(&g.funcs, "static V zl_%d(ZFunc *self, V *a, int64_t n) {\n\t(void)self; (void)a; (void)n;\n%s}\n\n", id, b.String())
	cells := "NULL"
	if len(fn.free) > 0 {
		list := make([]string, len(fn.free))
		for k, parent := range fn.free {
			if p := g.lookupCapturedInCurrent(parent); p != "" {
				list[k] = p
			} else {
				list[k] = cellOf(parent)
			}
		}
		cells = "(ZCell *[]){" + strings.Join(list, ", ") + "}"
	}
	return fmt.Sprintf("zr_func(%s, %d, %s, zl_%d, %d, %s)", cQuote(name), len(ps), g.paramArray(ps), id, len(fn.free), cells)
}

// lookupCapturedInCurrent : la cellule d'un symbole parent, vue depuis la
// fonction courante (locale en cellule ou variable libre de la closure).
func (g *cdyn) lookupCapturedInCurrent(parent *cvar) string {
	if parent.fn == g.fn {
		return cellOf(parent)
	}
	return ""
}

// --- instructions ------------------------------------------------------------

func (g *cdyn) block(stmts []ast.Statement) {
	g.push()
	for _, s := range stmts {
		g.stmt(s)
	}
	g.dropFrom(len(g.drops) - 1)
	g.pop()
}

// popTries : retire les gestionnaires des try ouverts depuis la profondeur depth.
func (g *cdyn) popTries(depth int) {
	if len(g.fn.tries) > depth {
		g.line("zh_top = zh_%d.prev;", g.fn.tries[depth])
	}
}

func (g *cdyn) stmt(s ast.Statement) {
	mark := g.tmark()
	g.flush(g.stmt1(s, mark))
}

// stmt1 génère l'instruction et renvoie le point jusqu'où libérer ses
// temporaires (après une déclaration : la nouvelle variable reste inscrite).
func (g *cdyn) stmt1(s ast.Statement, mark tmark) tmark {
	switch n := s.(type) {
	case *ast.VariableDeclaration:
		g.setLine(n.Line)
		if _, ok := n.Value.(*ast.FunctionLiteral); ok { // lambda récursive : nom visible dans son corps
			g.declare(n.Name, "ZNIL", false)
			mark = g.tmark()
			val := g.own(n.Value)
			g.flush(mark)
			g.store(g.lookup(n.Name), val, n.Name)
			return g.tmark()
		}
		val := g.own(n.Value)
		_, isBorrow := n.Value.(*ast.BorrowExpression)
		g.flush(mark)
		g.declare(n.Name, val, isBorrow)
		return g.tmark()
	case *ast.AssignStatement:
		g.setLine(n.Line)
		// t = push(t, x) : t est remplacé aussitôt, push peut donc prendre le
		// tableau (ajout en place, sans copie) même si t n'est pas déplacé.
		if call, ok := n.Value.(*ast.CallExpression); ok && g.nogc && call.Callee == "push" && len(call.Arguments) == 2 {
			if id, ok := call.Arguments[0].(*ast.Identifier); ok && id.Name == n.Name {
				id.Moved = true
			}
		}
		val := g.own(n.Value)
		v := g.lookup(n.Name)
		if v == nil {
			g.errorf("undefined variable: %s", n.Name)
			return mark
		}
		g.store(v, val, n.Name)
	case *ast.ExpressionStatement:
		g.expr(n.Expression)
	case *ast.ReturnStatement:
		val := "ZNIL"
		if n.Value != nil {
			val = g.own(n.Value)
		}
		g.flush(mark)
		g.dropFrom(g.fnBase)
		if !g.fn.isMain {
			g.leaveFrame()
		}
		g.popTries(0)
		if g.fn.isMain {
			g.line("fflush(stdout); return 0;")
		} else {
			g.line("return %s;", val)
		}
	case *ast.IfStatement:
		c := g.expr(n.Condition)
		if g.nogc { // la condition est libérée avant d'entrer dans une branche
			g.tmp++
			g.line("int zc_%d = zr_truthy(%s);", g.tmp, c)
			c = fmt.Sprintf("zc_%d", g.tmp)
			g.flush(mark)
			g.line("if (%s) {", c)
		} else {
			g.line("if (zr_truthy(%s)) {", c)
		}
		g.indent++
		g.block(n.Consequence.Statements)
		g.indent--
		if n.Alternative != nil {
			g.line("} else {")
			g.indent++
			g.block(n.Alternative.Statements)
			g.indent--
		}
		g.line("}")
	case *ast.WhileStatement:
		if g.nativeLoop(n) { // version native d'abord, générique ensuite
			g.whileStmt(n)
			g.flush(mark)
			g.nativeLoopEnd()
			return mark
		}
		g.whileStmt(n)
	case *ast.ForStatement:
		if g.nativeLoop(n) {
			g.forStmt(n)
			g.flush(mark)
			g.nativeLoopEnd()
			return mark
		}
		g.forStmt(n)
	case *ast.BreakStatement, *ast.ContinueStatement:
		if len(g.fn.loops) == 0 {
			g.errorf("'break' or 'continue' outside a loop")
			return mark
		}
		g.popTries(g.fn.loops[len(g.fn.loops)-1].tryDepth)
		lp := g.fn.loops[len(g.fn.loops)-1]
		g.dropFrom(lp.dropDepth)
		if g.unwind && lp.dropDepth < len(g.slotMark) && g.slots != g.slotMark[lp.dropDepth] {
			g.line("zfr.n = %d;", g.slotMark[lp.dropDepth])
		}
		if _, ok := s.(*ast.BreakStatement); ok {
			g.line("break;")
		} else {
			g.line("continue;")
		}
	case *ast.FunctionDeclaration:
		boxed := g.fn.captured[n.Name]
		if boxed {
			g.declare(n.Name, "ZNIL", false) // cellule d'abord : récursion
			after := g.tmark()
			v := g.scopes[len(g.scopes)-1][n.Name]
			val := g.handOver(g.temp(g.closure(n.Name, n.Parameters, n.Body)))
			g.line("%s = %s;", v.access, val)
			return after
		}
		val := g.handOver(g.temp(g.closure(n.Name, n.Parameters, n.Body)))
		g.flush(mark)
		g.declare(n.Name, val, false)
		return g.tmark()
	case *ast.StructDeclaration, *ast.EnumDeclaration, *ast.ImportStatement:
	case *ast.FieldAssignStatement:
		g.setLine(n.Line)
		t := g.expr(n.Target)
		v := g.own(n.Value)
		g.line("zr_setfield(%s, %s, %s);", t, cQuote(n.Field), v)
	case *ast.IndexAssignStatement:
		g.setLine(n.Line)
		t := g.expr(n.Target)
		i := g.expr(n.Index)
		v := g.own(n.Value)
		g.line("zr_setindex(%s, %s, %s);", t, i, v)
	case *ast.SwitchStatement:
		g.switchStmt(n)
	case *ast.TryStatement:
		g.tryStmt(n)
	default:
		g.errorf("unsupported statement: %T", s)
	}
	return mark
}

func (g *cdyn) whileStmt(n *ast.WhileStatement) {
	g.setLine(n.Line)
	g.line("for (;;) {")
	g.indent++
	g.fn.loops = append(g.fn.loops, cloop{tryDepth: len(g.fn.tries), dropDepth: len(g.drops)})
	cmark := g.tmark()
	c := g.expr(n.Condition)
	if g.nogc {
		g.tmp++
		g.line("int zc_%d = zr_truthy(%s);", g.tmp, c)
		g.flush(cmark)
		g.line("if (!zc_%d) break;", g.tmp)
	} else {
		g.line("if (!zr_truthy(%s)) break;", c)
	}
	g.block(n.Body.Statements)
	g.fn.loops = g.fn.loops[:len(g.fn.loops)-1]
	g.indent--
	g.line("}")
}

func (g *cdyn) forStmt(n *ast.ForStatement) {
	g.setLine(n.Line)
	it := g.expr(n.Iterable)
	iv := ""
	if g.nogc { // tableau parcouru possédé pendant la boucle (+1), libéré après
		iv = g.temp("zr_iter_array(" + it + ")")
	}
	g.tmp++
	id := g.tmp
	g.line("{")
	g.indent++
	if g.nogc {
		g.line("int64_t zn_%d = ZA(%s)->len; V *zit_%d = ZA(%s)->items;", id, iv, id, iv)
	} else {
		g.line("int64_t zn_%d; V *zit_%d = zr_iter(%s, &zn_%d);", id, id, it, id)
	}
	g.line("for (int64_t zi_%d = 0; zi_%d < zn_%d; zi_%d++) {", id, id, id, id)
	g.indent++
	g.push()
	g.fn.loops = append(g.fn.loops, cloop{tryDepth: len(g.fn.tries), dropDepth: len(g.drops) - 1})
	elem := fmt.Sprintf("zit_%d[zi_%d]", id, id)
	if g.nogc && g.fn.captured[n.Var] {
		// capturée par une closure : sa cellule garde une référence (+1)
		g.declare(n.Var, "zr_own("+elem+")", false)
	} else {
		g.noDrop = g.nogc // la variable de boucle emprunte l'élément
		g.declare(n.Var, elem, false)
		g.noDrop = false
	}
	for _, st := range n.Body.Statements {
		g.stmt(st)
	}
	g.dropFrom(len(g.drops) - 1)
	g.pop()
	g.fn.loops = g.fn.loops[:len(g.fn.loops)-1]
	g.indent--
	g.line("}")
	g.indent--
	g.line("}")
}

// switchStmt : le sujet est évalué une fois ; les valeurs des case sont
// comparées dans l'ordre, jusqu'à la première égale ; pas de fallthrough.
func (g *cdyn) switchStmt(n *ast.SwitchStatement) {
	subj := g.expr(n.Subject)
	g.tmp++
	m := fmt.Sprintf("zm_%d", g.tmp)
	g.line("{")
	g.indent++
	g.line("int %s = 0;", m)
	for k, c := range n.Cases {
		for _, v := range c.Values {
			g.line("if (!%s) {", m)
			g.indent++
			vmark := g.tmark()
			val := g.expr(v)
			g.line("if (zr_truthy(zr_eq(%s, %s))) %s = %d;", subj, val, m, k+1)
			g.flush(vmark)
			g.indent--
			g.line("}")
		}
	}
	first := true
	for k, c := range n.Cases {
		if len(c.Values) == 0 {
			continue
		}
		kw := "} else if"
		if first {
			kw, first = "if", false
		}
		g.line("%s (%s == %d) {", kw, m, k+1)
		g.indent++
		g.block(c.Body.Statements)
		g.indent--
	}
	for _, c := range n.Cases {
		if len(c.Values) == 0 {
			if first {
				g.line("{")
				first = false
			} else {
				g.line("} else {")
			}
			g.indent++
			g.block(c.Body.Statements)
			g.indent--
			break
		}
	}
	if !first {
		g.line("}")
	}
	g.indent--
	g.line("}")
}

func (g *cdyn) tryStmt(n *ast.TryStatement) {
	g.tmp++
	id := g.tmp
	g.line("{")
	g.indent++
	g.line("ZHandler zh_%d; zh_%d.prev = zh_top; zh_top = &zh_%d; int zsd_%d = zstk_n;", id, id, id, id)
	if g.unwind {
		g.line("zh_%d.frame = zframe_top; zh_%d.fn = zframe_top ? zframe_top->n : 0;", id, id)
	} else {
		g.line("zh_%d.frame = NULL;", id)
	}
	g.line("if (setjmp(zh_%d.jb) == 0) {", id)
	g.indent++
	g.fn.tries = append(g.fn.tries, id)
	g.block(n.Body.Statements)
	g.fn.tries = g.fn.tries[:len(g.fn.tries)-1]
	g.line("zh_top = zh_%d.prev;", id)
	g.indent--
	g.line("} else {") // le gestionnaire a déjà été retiré par zthrow
	g.indent++
	g.line("zstk_n = zsd_%d;", id)
	g.push()
	if n.ErrVar != "" {
		g.declare(n.ErrVar, "zr_own(zerr_msg)", false)
	}
	for _, st := range n.Handler.Statements {
		g.stmt(st)
	}
	g.dropFrom(len(g.drops) - 1)
	g.pop()
	g.indent--
	g.line("}")
	g.indent--
	g.line("}")
}

// --- expressions (forme normale A) ---------------------------------------------

var infixC = map[string]string{
	"+": "zr_add", "-": "zr_sub", "*": "zr_mul", "/": "zr_div", "%": "zr_mod",
	"==": "zr_eq", "!=": "zr_ne", "<": "zr_lt", "<=": "zr_le", ">": "zr_gt", ">=": "zr_ge",
}

// args évalue une liste d'expressions, dans l'ordre, en temporaires.
func (g *cdyn) args(list []ast.Expression) (string, int) {
	if len(list) == 0 {
		return "NULL", 0
	}
	vals := make([]string, len(list))
	for k, e := range list {
		vals[k] = g.expr(e)
	}
	return "(V[]){" + strings.Join(vals, ", ") + "}", len(list)
}

// scalarOp : opérateurs dont le résultat est un scalaire (jamais à libérer).
var scalarOp = map[string]bool{
	"-": true, "*": true, "/": true, "%": true, "==": true, "!=": true,
	"<": true, "<=": true, ">": true, ">=": true,
}

// argsOwned : comme args, chaque valeur appartenant ensuite à l'appelé.
func (g *cdyn) argsOwned(list []ast.Expression) (string, int) {
	if len(list) == 0 {
		return "NULL", 0
	}
	vals := make([]string, len(list))
	for k, e := range list {
		vals[k] = g.own(e)
	}
	return "(V[]){" + strings.Join(vals, ", ") + "}", len(list)
}

// builtinTakes : arguments qu'un builtin garde (déplacés), comme le mode
// strict de l'ownership.
func builtinTakes(callee string, k int) bool {
	switch callee {
	case "push":
		return k <= 1
	case "put":
		return k == 2
	case "send":
		return k == 1
	case "spawn":
		return k >= 1
	}
	return false
}

// noGCUnsupported : builtins pas encore pris en charge sans GC.
var noGCUnsupported = map[string]bool{}

func cFloat(f float64) string {
	switch {
	case math.IsInf(f, 1):
		return "INFINITY"
	case math.IsInf(f, -1):
		return "-INFINITY"
	case math.IsNaN(f):
		return "NAN"
	}
	return strconv.FormatFloat(f, 'x', -1, 64)
}

// expr calcule e et renvoie une expression C sans effet de bord (temporaire
// ou constante), les calculs ayant été émis avant, dans l'ordre.
func (g *cdyn) expr(e ast.Expression) string {
	switch n := e.(type) {
	case *ast.IntegerLiteral:
		return g.constant(fmt.Sprintf("zr_int(INT64_C(%d))", n.Value))
	case *ast.FloatLiteral:
		return g.constant("zr_float(" + cFloat(n.Value) + ")")
	case *ast.StringLiteral:
		return g.constant(fmt.Sprintf("zr_str_n(%s, %d)", cQuote(n.Value), len(n.Value)))
	case *ast.NullLiteral:
		return "ZNIL"
	case *ast.BooleanLiteral:
		if n.Value {
			return "ZTRUE"
		}
		return "ZFALSE"
	case *ast.Identifier:
		if v := g.lookup(n.Name); v != nil {
			return g.btemp(g.read(v)) // lecture : la variable reste propriétaire
		}
		if interp.IsBuiltin(n.Name) {
			return g.constant(fmt.Sprintf("zbuiltin_value(%s, zbi_%s)", cQuote(n.Name), n.Name))
		}
		g.errorf("undefined variable: %s", n.Name)
		return "ZNIL"
	case *ast.PrefixExpression:
		r := g.expr(n.Right)
		if n.Operator == "-" {
			return g.btemp("zr_neg(" + r + ")") // scalaires : rien à libérer
		}
		return g.btemp("zr_not(" + r + ")")
	case *ast.InfixExpression:
		switch n.Operator {
		case "&&", "||":
			l := g.expr(n.Left)
			g.tmp++
			res := fmt.Sprintf("t%d", g.tmp)
			if n.Operator == "&&" {
				g.line("%s %s = ZFALSE;", g.vtype(), res)
				g.line("if (zr_truthy(%s)) {", l)
			} else {
				g.line("%s %s = ZTRUE;", g.vtype(), res)
				g.line("if (!zr_truthy(%s)) {", l)
			}
			g.indent++
			rmark := g.tmark()
			r := g.expr(n.Right)
			g.line("%s = zr_bool(zr_truthy(%s));", res, r)
			g.flush(rmark)
			g.indent--
			g.line("}")
			return res
		}
		l := g.expr(n.Left)
		r := g.expr(n.Right)
		if scalarOp[n.Operator] { // comparaison ou calcul numérique : rien à libérer
			return g.btemp(fmt.Sprintf("%s(%s, %s)", infixC[n.Operator], l, r))
		}
		return g.temp(fmt.Sprintf("%s(%s, %s)", infixC[n.Operator], l, r))
	case *ast.ArrayLiteral:
		list, cnt := g.argsOwned(n.Elements)
		return g.temp(fmt.Sprintf("zr_array(%d, %s)", cnt, list))
	case *ast.IndexExpression:
		g.setLine(n.Line) // l'interpréteur fixe la ligne AVANT d'évaluer les opérandes
		l := g.expr(n.Left)
		i := g.expr(n.Index)
		if n.Take && g.nogc {
			return g.temp(fmt.Sprintf("zr_index_take(%s, %s)", l, i))
		}
		return g.temp(fmt.Sprintf("zr_index(%s, %s)", l, i))
	case *ast.StructLiteral:
		decl, ok := g.structs[n.Name]
		if !ok {
			g.errorf("unknown struct: %s", n.Name)
			return "ZNIL"
		}
		vals := make([]string, len(n.Fields))
		names := make([]string, len(n.Fields))
		for k, f := range n.Fields {
			vals[k] = g.own(f.Value)
			names[k] = cQuote(f.Name)
		}
		lit := "NULL"
		vlist := "NULL"
		if len(n.Fields) > 0 {
			lit = "(const char *[]){" + strings.Join(names, ", ") + "}"
			vlist = "(V[]){" + strings.Join(vals, ", ") + "}"
		}
		fields := fmt.Sprintf("zsf_%s", n.Name)
		if len(decl.Fields) == 0 {
			fields = "NULL"
		}
		return g.temp(fmt.Sprintf("zr_struct(%s, %d, %s, %d, %s, %s)", cQuote(n.Name), len(decl.Fields), fields, len(n.Fields), lit, vlist))
	case *ast.FieldAccess:
		if id, ok := n.Target.(*ast.Identifier); ok && g.enums[id.Name] && g.lookup(id.Name) == nil {
			return g.constant(fmt.Sprintf("zr_str_n(%s, %d)", cQuote(n.Field), len(n.Field)))
		}
		t := g.expr(n.Target)
		if n.Take && g.nogc { // retirée du champ (remplacée aussitôt) : sans copie
			return g.temp(fmt.Sprintf("zr_field_take(%s, %s)", t, cQuote(n.Field)))
		}
		return g.temp(fmt.Sprintf("zr_field(%s, %s)", t, cQuote(n.Field)))
	case *ast.FunctionLiteral:
		return g.temp(g.closure("", n.Parameters, n.Body))
	case *ast.BorrowExpression:
		v := g.lookup(n.Name)
		if v == nil {
			g.errorf("undefined variable: %s", n.Name)
			return "ZNIL"
		}
		mut := 0
		if n.Mutable {
			mut = 1
		}
		return g.temp(fmt.Sprintf("zr_borrow((V *)&%s, %d)", v.access, mut))
	case *ast.CallExpression:
		return g.call(n)
	}
	g.errorf("unsupported expression: %T", e)
	return "ZNIL"
}

func (g *cdyn) call(n *ast.CallExpression) string {
	g.setLine(n.Line) // l'appel fixe la ligne avant d'évaluer ses arguments
	if n.Callee == "__call" && len(n.Arguments) > 0 {
		// adder(5)(10) : appel d'une valeur calculée
		callee := g.btemp(g.expr(n.Arguments[0]))
		list, cnt := g.argsOwned(n.Arguments[1:])
		return g.temp(fmt.Sprintf("zr_callv(%s, %d, %s)", callee, cnt, list))
	}
	v := g.lookup(n.Callee)
	if fn, ok := g.topFuncs[n.Callee]; ok && v == g.globals[n.Callee] && !g.assigned[n.Callee] {
		if len(n.Arguments) != len(fn.Parameters) {
			return g.temp(fmt.Sprintf("zr_arity_error(%s, %d, %d)", cQuote(n.Callee), len(fn.Parameters), len(n.Arguments)))
		}
		vals := make([]string, len(n.Arguments))
		for k, a := range n.Arguments {
			vals[k] = g.own(a) // l'appelé devient propriétaire de ses arguments
		}
		return g.temp(fmt.Sprintf("zt_%s(%s)", n.Callee, strings.Join(vals, ", ")))
	}
	if v != nil {
		callee := g.btemp(g.read(v))
		list, cnt := g.argsOwned(n.Arguments)
		return g.temp(fmt.Sprintf("zr_call(%s, %s, %d, %s)", cQuote(n.Callee), callee, cnt, list))
	}
	if interp.IsBuiltin(n.Callee) {
		if g.nogc && noGCUnsupported[n.Callee] {
			g.errorf("%s is not supported without GC yet (-nogc)", n.Callee)
		}
		if n.Callee == "clone" && len(n.Arguments) == 1 && g.nogc { // copie en ligne (scalaire : rien)
			return g.temp("zclone_v(" + g.expr(n.Arguments[0]) + ")")
		}
		// Un builtin emprunte ses arguments, sauf ceux qu'il garde (push...).
		vals := make([]string, len(n.Arguments))
		for k, a := range n.Arguments {
			if builtinTakes(n.Callee, k) {
				vals[k] = g.own(a)
			} else {
				vals[k] = g.expr(a)
			}
		}
		list := "NULL"
		if len(vals) > 0 {
			list = "(V[]){" + strings.Join(vals, ", ") + "}"
		}
		return g.temp(fmt.Sprintf("zbi_%s(NULL, %s, %d)", n.Callee, list, len(vals)))
	}
	g.errorf("undefined function: %s", n.Callee)
	return "ZNIL"
}
