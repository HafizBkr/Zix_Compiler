package transpile

// Mode DYNAMIQUE du transpileur Go : il couvre TOUT le langage.
//
// Le Go généré manipule des valeurs Zix (object.Object) et s'appuie sur le
// runtime zrt, qui délègue à l'interpréteur : sémantique, affichage et
// messages d'erreur sont donc identiques à ceux des autres backends. Ce que
// Go fait déjà nativement est réutilisé tel quel :
//   - portées de bloc Zix -> blocs Go ;
//   - closures Zix -> closures Go (capture par référence ; la variable d'une
//     boucle for est déclarée dans le corps, donc fraîche à chaque tour) ;
//   - try / catch -> fonction protégée par recover (zrt.Try) ; un return,
//     break ou continue qui en sort passe par un code de contrôle ;
//   - la ligne courante (messages d'erreur) est notée aux mêmes nœuds que
//     dans l'interpréteur.

import (
	"fmt"
	"strconv"
	"strings"

	"hafizbkrcompiler/ast"
	"hafizbkrcompiler/interp"
)

type dvar struct {
	goName string
	ref    bool // contient (peut contenir) un emprunt : lecture/écriture à travers
}

// loopInfo : une boucle Zix (toujours une boucle Go : switch est compilé en
// chaîne de if, donc un break Go vise bien la boucle Zix la plus proche).
type loopInfo struct {
	tryDepth int // profondeur de try à la création de la boucle
}

type tryInfo struct{ ret, brk, cont bool }

type fnCtx struct {
	isMain bool
	tries  []*tryInfo
	loops  []*loopInfo
}

type dyn struct {
	buf      *strings.Builder
	indent   int
	consts   strings.Builder
	constIdx map[string]string
	builtins map[string]bool
	topFuncs map[string]*ast.FunctionDeclaration
	assigned map[string]bool
	structs  map[string]*ast.StructDeclaration
	enums    map[string]bool
	scopes   []map[string]*dvar
	ctx      *fnCtx
	tmp      int
	errs     []string
}

// generateDynamic produit un programme Go complet (mode dynamique).
func generateDynamic(prog *ast.Program) (string, []string) {
	d := &dyn{
		constIdx: map[string]string{},
		builtins: map[string]bool{},
		topFuncs: map[string]*ast.FunctionDeclaration{},
		assigned: map[string]bool{},
		structs:  map[string]*ast.StructDeclaration{},
		enums:    map[string]bool{},
	}
	d.scan(prog.Statements)
	globals := map[string]*dvar{}
	d.scopes = []map[string]*dvar{globals}

	// Variables et fonctions de premier niveau : variables Go du paquet.
	var globalNames []string
	for _, s := range prog.Statements {
		switch n := s.(type) {
		case *ast.VariableDeclaration:
			if globals[n.Name] == nil {
				globals[n.Name] = &dvar{goName: "v_" + n.Name}
				globalNames = append(globalNames, n.Name)
			}
		case *ast.FunctionDeclaration:
			if globals[n.Name] == nil {
				globalNames = append(globalNames, n.Name)
			}
			globals[n.Name] = &dvar{goName: "v_" + n.Name}
			d.topFuncs[n.Name] = n
		}
	}

	// Fonctions de premier niveau : de vraies fonctions Go.
	var funcs strings.Builder
	for _, s := range prog.Statements {
		if fn, ok := s.(*ast.FunctionDeclaration); ok {
			d.buf, d.indent = &funcs, 0
			d.topFunction(fn)
		}
	}
	// Programme principal.
	var main strings.Builder
	d.buf, d.indent = &main, 1
	d.ctx = &fnCtx{isMain: true}
	d.line("zrt.Run(func() {")
	d.indent++
	for _, s := range prog.Statements {
		if _, ok := s.(*ast.FunctionDeclaration); !ok {
			d.stmt(s)
		}
	}
	d.indent--
	d.line("})")

	var out strings.Builder
	out.WriteString("// Code généré par zix -go (mode dynamique). Ne pas modifier.\n")
	out.WriteString("package main\n\nimport (\n\t\"hafizbkrcompiler/object\"\n\t\"hafizbkrcompiler/zrt\"\n)\n\n")
	out.WriteString("var _ object.Object\n\n")
	out.WriteString(d.consts.String())
	for _, name := range sortedKeys(d.builtins) {
		fmt.Fprintf(&out, "var b_%s = zrt.B(%q)\n", name, name)
	}
	for _, name := range globalNames {
		fmt.Fprintf(&out, "var v_%s object.Object\n", name)
	}
	out.WriteString("\nfunc init() {\n")
	for _, s := range prog.Statements {
		if fn, ok := s.(*ast.FunctionDeclaration); ok {
			args := make([]string, len(fn.Parameters))
			for k := range fn.Parameters {
				args[k] = fmt.Sprintf("a[%d]", k)
			}
			fmt.Fprintf(&out, "\tv_%s = zrt.Func(%q, %s, func(a []object.Object) object.Object { return z_%s(%s) })\n",
				fn.Name, fn.Name, goStrings(paramNames(fn.Parameters)), fn.Name, strings.Join(args, ", "))
		}
	}
	out.WriteString("}\n\n")
	out.WriteString(funcs.String())
	out.WriteString("func main() {\n")
	out.WriteString(main.String())
	out.WriteString("}\n")
	return out.String(), d.errs
}

// scan relève structs, énums et noms réaffectés (qui interdisent l'appel direct).
func (d *dyn) scan(stmts []ast.Statement) {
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
				d.structs[n.Name] = n
			case *ast.EnumDeclaration:
				d.enums[n.Name] = true
			case *ast.AssignStatement:
				d.assigned[n.Name] = true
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

func (d *dyn) line(format string, args ...any) {
	d.buf.WriteString(strings.Repeat("\t", d.indent))
	fmt.Fprintf(d.buf, format, args...)
	d.buf.WriteByte('\n')
}

func (d *dyn) errorf(format string, args ...any) {
	d.errs = append(d.errs, fmt.Sprintf("Go transpiler: "+format, args...))
}

// constant hisse une valeur constante en variable Go du paquet (une seule
// allocation, partagée).
func (d *dyn) constant(goExpr string) string {
	if name, ok := d.constIdx[goExpr]; ok {
		return name
	}
	name := fmt.Sprintf("k%d", len(d.constIdx))
	d.constIdx[goExpr] = name
	fmt.Fprintf(&d.consts, "var %s = %s\n", name, goExpr)
	return name
}

func (d *dyn) builtin(name string) string {
	d.builtins[name] = true
	return "b_" + name
}

func (d *dyn) push() { d.scopes = append(d.scopes, map[string]*dvar{}) }
func (d *dyn) pop()  { d.scopes = d.scopes[:len(d.scopes)-1] }

func (d *dyn) lookup(name string) *dvar {
	for k := len(d.scopes) - 1; k >= 0; k-- {
		if v, ok := d.scopes[k][name]; ok {
			return v
		}
	}
	return nil
}

// declare déclare name dans la portée courante (affectation si déjà déclaré
// dans CETTE portée : Zix réécrit alors la même variable).
func (d *dyn) declare(name, value string, ref bool) {
	scope := d.scopes[len(d.scopes)-1]
	if v, ok := scope[name]; ok {
		v.ref = v.ref || ref
		d.line("%s = %s", v.goName, value)
		return
	}
	v := &dvar{goName: "v_" + name, ref: ref}
	scope[name] = v
	if len(d.scopes) == 1 { // premier niveau : variable du paquet
		d.line("%s = %s", v.goName, value)
		return
	}
	d.line("var %s object.Object = %s", v.goName, value)
	d.line("_ = %s", v.goName)
}

func (d *dyn) read(v *dvar) string {
	if v.ref {
		return "zrt.Deref(" + v.goName + ")"
	}
	return v.goName
}

// trackedLine : ligne du premier nœud qui fixe la ligne courante dans
// l'interpréteur (appel, indexation), dans l'ordre d'évaluation.
func trackedLine(e ast.Expression) int {
	switch n := e.(type) {
	case *ast.CallExpression:
		return n.Line
	case *ast.IndexExpression:
		return n.Line // l'indexation fixe la ligne avant d'évaluer ses opérandes
	case *ast.InfixExpression:
		if l := trackedLine(n.Left); l != 0 {
			return l
		}
		return trackedLine(n.Right)
	case *ast.PrefixExpression:
		return trackedLine(n.Right)
	case *ast.FieldAccess:
		return trackedLine(n.Target)
	case *ast.ArrayLiteral:
		for _, el := range n.Elements {
			if l := trackedLine(el); l != 0 {
				return l
			}
		}
	case *ast.StructLiteral:
		for _, f := range n.Fields {
			if l := trackedLine(f.Value); l != 0 {
				return l
			}
		}
	}
	return 0
}

func (d *dyn) setLine(line int) {
	if line > 0 {
		d.line("zrt.L(%d)", line)
	}
}

// --- fonctions ----------------------------------------------------------------

func paramNames(ps []*ast.Param) []string {
	out := make([]string, len(ps))
	for k, p := range ps {
		out[k] = p.Name
	}
	return out
}

func goStrings(list []string) string {
	q := make([]string, len(list))
	for k, s := range list {
		q[k] = strconv.Quote(s)
	}
	return "[]string{" + strings.Join(q, ", ") + "}"
}

// bindParams déclare les paramètres dans la portée courante.
func (d *dyn) bindParams(ps []*ast.Param) {
	scope := d.scopes[len(d.scopes)-1]
	for _, p := range ps {
		// non typé ou `ref` : peut recevoir un emprunt (lecture à travers)
		scope[p.Name] = &dvar{goName: "v_" + p.Name, ref: p.Ref || p.Type == ""}
	}
}

func (d *dyn) body(stmts []ast.Statement) {
	for _, s := range stmts {
		d.stmt(s)
	}
	d.line("return zrt.NULL")
}

func (d *dyn) topFunction(fn *ast.FunctionDeclaration) {
	params := make([]string, len(fn.Parameters))
	for k, p := range fn.Parameters {
		params[k] = "v_" + p.Name
	}
	sig := ""
	if len(params) > 0 {
		sig = strings.Join(params, ", ") + " object.Object"
	}
	savedScopes, savedCtx := d.scopes, d.ctx
	d.scopes = []map[string]*dvar{d.scopes[0], {}} // seules les globales sont visibles
	d.ctx = &fnCtx{}
	d.line("func z_%s(%s) object.Object {", fn.Name, sig)
	d.indent++
	d.line("zrt.Enter(%q)", fn.Name)
	d.line("defer zrt.Leave()")
	d.bindParams(fn.Parameters)
	d.body(fn.Body.Statements)
	d.indent--
	d.line("}")
	d.line("")
	d.scopes, d.ctx = savedScopes, savedCtx
}

// funcValue génère une valeur fonction (lambda ou fonction locale).
func (d *dyn) funcValue(name string, ps []*ast.Param, body *ast.BlockStatement) string {
	var b strings.Builder
	savedBuf, savedIndent, savedCtx := d.buf, d.indent, d.ctx
	d.buf, d.indent, d.ctx = &b, savedIndent+1, &fnCtx{}
	d.push()
	frameName := name
	if frameName == "" {
		frameName = "lambda"
	}
	d.line("zrt.Enter(%q)", frameName)
	d.line("defer zrt.Leave()")
	d.bindParams(ps)
	for k, p := range ps {
		d.line("v_%s := zargs[%d]", p.Name, k)
		d.line("_ = v_%s", p.Name)
	}
	d.body(body.Statements)
	d.pop()
	d.buf, d.indent, d.ctx = savedBuf, savedIndent, savedCtx
	return fmt.Sprintf("zrt.Func(%q, %s, func(zargs []object.Object) object.Object {\n%s%s})",
		name, goStrings(paramNames(ps)), b.String(), strings.Repeat("\t", d.indent))
}

// --- instructions ------------------------------------------------------------

func (d *dyn) block(stmts []ast.Statement) {
	d.push()
	for _, s := range stmts {
		d.stmt(s)
	}
	d.pop()
}

func (d *dyn) stmt(s ast.Statement) {
	switch n := s.(type) {
	case *ast.VariableDeclaration:
		d.setLine(n.Line)
		_, isBorrow := n.Value.(*ast.BorrowExpression)
		if _, ok := n.Value.(*ast.FunctionLiteral); ok { // lambda récursive : nom visible dans son corps
			d.declare(n.Name, "zrt.NULL", false)
			d.line("%s = %s", d.lookup(n.Name).goName, d.expr(n.Value))
			return
		}
		d.declare(n.Name, d.expr(n.Value), isBorrow)
	case *ast.AssignStatement:
		d.setLine(n.Line)
		val := d.expr(n.Value)
		v := d.lookup(n.Name)
		if v == nil {
			d.errorf("undefined variable: %s", n.Name)
			return
		}
		if v.ref {
			d.line("zrt.Store(&%s, %s, %q)", v.goName, val, n.Name)
		} else {
			d.line("%s = %s", v.goName, val)
		}
	case *ast.ExpressionStatement:
		d.setLine(trackedLine(n.Expression))
		d.line("_ = %s", d.expr(n.Expression))
	case *ast.ReturnStatement:
		val := "zrt.NULL"
		if n.Value != nil {
			d.setLine(trackedLine(n.Value))
			val = d.expr(n.Value)
		}
		d.emitReturn(val)
	case *ast.IfStatement:
		d.setLine(trackedLine(n.Condition))
		d.line("if zrt.Truthy(%s) {", d.expr(n.Condition))
		d.indent++
		d.block(n.Consequence.Statements)
		d.indent--
		if n.Alternative != nil {
			d.line("} else {")
			d.indent++
			d.block(n.Alternative.Statements)
			d.indent--
		}
		d.line("}")
	case *ast.WhileStatement:
		d.setLine(n.Line)
		d.loop(func() {
			d.setLine(trackedLine(n.Condition))
			d.line("if !zrt.Truthy(%s) {", d.expr(n.Condition))
			d.line("\tbreak")
			d.line("}")
			d.block(n.Body.Statements)
		}, "for {")
	case *ast.ForStatement:
		d.setLine(n.Line)
		d.tmp++
		item := fmt.Sprintf("zi%d", d.tmp)
		header := fmt.Sprintf("for _, %s := range zrt.Iter(%s) {", item, d.expr(n.Iterable))
		d.loop(func() {
			d.push()
			d.declare(n.Var, item, false)
			for _, st := range n.Body.Statements {
				d.stmt(st)
			}
			d.pop()
		}, header)
	case *ast.BreakStatement:
		d.emitJump("break", 2)
	case *ast.ContinueStatement:
		d.emitJump("continue", 3)
	case *ast.FunctionDeclaration:
		d.declare(n.Name, "nil", false)
		v := d.lookup(n.Name)
		d.line("%s = %s", v.goName, d.funcValue(n.Name, n.Parameters, n.Body))
	case *ast.StructDeclaration, *ast.EnumDeclaration, *ast.ImportStatement:
		// connus à la compilation ; imports résolus au chargement
	case *ast.FieldAssignStatement:
		d.setLine(n.Line)
		d.line("zrt.SetField(%s, %q, %s)", d.expr(n.Target), n.Field, d.expr(n.Value))
	case *ast.IndexAssignStatement:
		d.setLine(n.Line)
		d.line("zrt.SetIndex(%s, %s, %s)", d.expr(n.Target), d.expr(n.Index), d.expr(n.Value))
	case *ast.SwitchStatement:
		d.switchStmt(n)
	case *ast.TryStatement:
		d.tryStmt(n)
	default:
		d.errorf("unsupported statement: %T", s)
	}
}

// loop émet une boucle Go.
func (d *dyn) loop(body func(), header string) {
	d.ctx.loops = append(d.ctx.loops, &loopInfo{tryDepth: len(d.ctx.tries)})
	d.line("%s", header)
	d.indent++
	body()
	d.indent--
	d.line("}")
	d.ctx.loops = d.ctx.loops[:len(d.ctx.loops)-1]
}

// emitReturn : return direct, ou code de contrôle si on est dans le corps
// d'un try (une fonction protégée).
func (d *dyn) emitReturn(val string) {
	if n := len(d.ctx.tries); n > 0 {
		d.ctx.tries[n-1].ret = true
		d.line("return 1, %s", val)
		return
	}
	if d.ctx.isMain {
		d.line("return")
		return
	}
	d.line("return %s", val)
}

func (d *dyn) emitJump(kind string, code int) {
	loops := d.ctx.loops
	if len(loops) == 0 {
		d.errorf("'%s' outside a loop", kind)
		return
	}
	li := loops[len(loops)-1]
	if len(d.ctx.tries) > li.tryDepth { // la boucle est hors du try courant
		t := d.ctx.tries[len(d.ctx.tries)-1]
		if code == 2 {
			t.brk = true
		} else {
			t.cont = true
		}
		d.line("return %d, nil", code)
		return
	}
	d.line("%s", kind)
}

func (d *dyn) switchStmt(n *ast.SwitchStatement) {
	d.tmp++
	subj := fmt.Sprintf("zs%d", d.tmp)
	d.setLine(trackedLine(n.Subject))
	d.line("{")
	d.indent++
	d.line("%s := %s", subj, d.expr(n.Subject))
	d.line("_ = %s", subj)
	var deflt *ast.SwitchCase
	first := true
	for _, c := range n.Cases {
		if len(c.Values) == 0 {
			deflt = c
			continue
		}
		conds := make([]string, len(c.Values))
		for k, v := range c.Values {
			conds[k] = fmt.Sprintf("zrt.Truthy(zrt.Eq(%s, %s))", subj, d.expr(v))
		}
		kw := "} else if"
		if first {
			kw = "if"
			first = false
		}
		d.line("%s %s {", kw, strings.Join(conds, " || "))
		d.indent++
		d.block(c.Body.Statements)
		d.indent--
	}
	if deflt != nil {
		if first {
			d.line("{")
		} else {
			d.line("} else {")
		}
		d.indent++
		d.block(deflt.Body.Statements)
		d.indent--
		d.line("}")
	} else if !first {
		d.line("}")
	}
	d.indent--
	d.line("}")
}

func (d *dyn) tryStmt(n *ast.TryStatement) {
	d.tmp++
	id := d.tmp
	ti := &tryInfo{}
	d.ctx.tries = append(d.ctx.tries, ti)
	var b strings.Builder
	saved, savedIndent := d.buf, d.indent
	d.buf, d.indent = &b, savedIndent+1
	d.block(n.Body.Statements)
	d.line("return 0, nil")
	d.buf, d.indent = saved, savedIndent
	d.ctx.tries = d.ctx.tries[:len(d.ctx.tries)-1]

	d.line("{")
	d.indent++
	d.line("zctl%d, zrv%d, zmsg%d, zerr%d := zrt.Try(func() (int, object.Object) {", id, id, id, id)
	d.buf.WriteString(b.String())
	d.line("})")
	d.line("_, _ = zctl%d, zrv%d", id, id)
	d.line("if zerr%d {", id)
	d.indent++
	d.push()
	if n.ErrVar != "" {
		d.declare(n.ErrVar, fmt.Sprintf("zrt.Str(zmsg%d)", id), false)
	} else {
		d.line("_ = zmsg%d", id)
	}
	for _, st := range n.Handler.Statements {
		d.stmt(st)
	}
	d.pop()
	d.indent--
	if ti.ret {
		d.line("} else if zctl%d == 1 {", id)
		d.indent++
		d.emitReturn(fmt.Sprintf("zrv%d", id))
		d.indent--
	}
	if ti.brk {
		d.line("} else if zctl%d == 2 {", id)
		d.indent++
		d.emitJump("break", 2)
		d.indent--
	}
	if ti.cont {
		d.line("} else if zctl%d == 3 {", id)
		d.indent++
		d.emitJump("continue", 3)
		d.indent--
	}
	d.line("}")
	d.indent--
	d.line("}")
}

// --- expressions -------------------------------------------------------------

var infixFuncs = map[string]string{
	"+": "Add", "-": "Sub", "*": "Mul", "/": "Div", "%": "Mod",
	"==": "Eq", "!=": "Ne", "<": "Lt", "<=": "Le", ">": "Gt", ">=": "Ge",
}

func (d *dyn) exprs(list []ast.Expression) []string {
	out := make([]string, len(list))
	for k, e := range list {
		out[k] = d.expr(e)
	}
	return out
}

func (d *dyn) expr(e ast.Expression) string {
	switch n := e.(type) {
	case *ast.IntegerLiteral:
		return d.constant(fmt.Sprintf("zrt.Int(%d)", n.Value))
	case *ast.FloatLiteral:
		return d.constant(fmt.Sprintf("zrt.Float(%s)", strconv.FormatFloat(n.Value, 'g', -1, 64)))
	case *ast.StringLiteral:
		return d.constant(fmt.Sprintf("zrt.Str(%s)", strconv.Quote(n.Value)))
	case *ast.NullLiteral:
		return "zrt.NULL"
	case *ast.BooleanLiteral:
		if n.Value {
			return "zrt.TRUE"
		}
		return "zrt.FALSE"
	case *ast.Identifier:
		if v := d.lookup(n.Name); v != nil {
			return d.read(v)
		}
		if interp.IsBuiltin(n.Name) {
			return d.builtin(n.Name)
		}
		d.errorf("undefined variable: %s", n.Name)
		return "zrt.NULL"
	case *ast.PrefixExpression:
		if n.Operator == "-" {
			return "zrt.Neg(" + d.expr(n.Right) + ")"
		}
		return "zrt.Not(" + d.expr(n.Right) + ")"
	case *ast.InfixExpression:
		l, r := d.expr(n.Left), d.expr(n.Right)
		switch n.Operator {
		case "&&":
			return fmt.Sprintf("zrt.Bool(zrt.Truthy(%s) && zrt.Truthy(%s))", l, r)
		case "||":
			return fmt.Sprintf("zrt.Bool(zrt.Truthy(%s) || zrt.Truthy(%s))", l, r)
		}
		return fmt.Sprintf("zrt.%s(%s, %s)", infixFuncs[n.Operator], l, r)
	case *ast.ArrayLiteral:
		return "zrt.Array(" + strings.Join(d.exprs(n.Elements), ", ") + ")"
	case *ast.IndexExpression:
		return fmt.Sprintf("zrt.Index(%d, %s, %s)", n.Line, d.expr(n.Left), d.expr(n.Index))
	case *ast.StructLiteral:
		decl, ok := d.structs[n.Name]
		if !ok {
			d.errorf("unknown struct: %s", n.Name)
			return "zrt.NULL"
		}
		names := make([]string, len(n.Fields))
		vals := make([]string, len(n.Fields))
		for k, f := range n.Fields {
			names[k] = f.Name
			vals[k] = d.expr(f.Value)
		}
		args := append([]string{strconv.Quote(n.Name), d.constant(goStrings(decl.Fields)), d.constant(goStrings(names))}, vals...)
		return "zrt.NewStruct(" + strings.Join(args, ", ") + ")"
	case *ast.FieldAccess:
		if id, ok := n.Target.(*ast.Identifier); ok && d.enums[id.Name] && d.lookup(id.Name) == nil {
			return d.constant(fmt.Sprintf("zrt.Str(%q)", n.Field))
		}
		return fmt.Sprintf("zrt.Field(%s, %q)", d.expr(n.Target), n.Field)
	case *ast.FunctionLiteral:
		return d.funcValue("", n.Parameters, n.Body)
	case *ast.BorrowExpression:
		v := d.lookup(n.Name)
		if v == nil {
			d.errorf("undefined variable: %s", n.Name)
			return "zrt.NULL"
		}
		return fmt.Sprintf("zrt.Borrow(&%s, %v)", v.goName, n.Mutable)
	case *ast.CallExpression:
		return d.call(n)
	}
	d.errorf("unsupported expression: %T", e)
	return "zrt.NULL"
}

func (d *dyn) call(n *ast.CallExpression) string {
	args := d.exprs(n.Arguments)
	if n.Callee == "__call" { // adder(5)(10) : appel d'une valeur calculée
		return fmt.Sprintf("zrt.CallV(%d, %s)", n.Line, strings.Join(args, ", "))
	}
	v := d.lookup(n.Callee)
	// Appel direct d'une fonction de premier niveau jamais réaffectée.
	if fn, ok := d.topFuncs[n.Callee]; ok && v == d.scopes[0][n.Callee] && !d.assigned[n.Callee] {
		if len(args) != len(fn.Parameters) {
			return fmt.Sprintf("zrt.ArityError(%d, %q, %d, %d)", n.Line, n.Callee, len(fn.Parameters), len(args))
		}
		return fmt.Sprintf("z_%s(%s)", n.Callee, strings.Join(args, ", "))
	}
	if v != nil { // valeur fonction (variable, paramètre, lambda)
		all := append([]string{strconv.Itoa(n.Line), strconv.Quote(n.Callee), d.read(v)}, args...)
		return "zrt.Call(" + strings.Join(all, ", ") + ")"
	}
	if interp.IsBuiltin(n.Callee) {
		all := append([]string{strconv.Itoa(n.Line), d.builtin(n.Callee)}, args...)
		return "zrt.CallB(" + strings.Join(all, ", ") + ")"
	}
	d.errorf("undefined function: %s", n.Callee)
	return "zrt.NULL"
}

func sortedKeys(m map[string]bool) []string {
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
