// Package zrt est le runtime des programmes Zix compilés en Go (backend -go,
// mode dynamique). Le code généré manipule des valeurs Zix (object.Object) et
// appelle ces fonctions ; elles délèguent à l'interpréteur tout ce qui n'est
// pas un chemin rapide, si bien qu'un programme compilé a exactement la
// sémantique, l'affichage et les messages d'erreur de l'interpréteur.
package zrt

import (
	"bufio"
	"fmt"
	"os"

	"hafizbkrcompiler/interp"
	"hafizbkrcompiler/object"
	"hafizbkrcompiler/sched"
)

// Line est la ligne source en cours d'exécution (même rôle que la ligne
// courante de l'interpréteur) : elle préfixe les messages d'erreur.
var Line int

// L fixe la ligne courante (non suivie pendant parallel_map : voir interp).
func L(n int) {
	if !interp.InParallel() {
		Line = n
	}
}

// Valeurs partagées avec l'interpréteur (true == true quel que soit l'auteur).
var (
	NULL  = interp.NULL
	TRUE  = interp.TRUE
	FALSE = interp.FALSE
)

// ZError est une erreur d'exécution Zix (rattrapable par try / catch).
type ZError struct{ Msg string }

// Fail lève une erreur d'exécution, préfixée par la ligne courante.
func Fail(format string, args ...any) {
	msg := fmt.Sprintf(format, args...)
	if Line > 0 {
		msg = fmt.Sprintf("line %d: %s", Line, msg)
	}
	if !interp.InParallel() {
		failDepth, failLine = depth, Line
	}
	panic(ZError{Msg: msg})
}

// check lève l'erreur si o en est une (résultat d'une opération déléguée).
func check(o object.Object) object.Object {
	if e, ok := o.(*object.Error); ok {
		Fail("%s", e.Message)
	}
	return o
}

// --- valeurs ----------------------------------------------------------------

const (
	intCacheMin = -256
	intCacheMax = 4096
)

var intCache [intCacheMax - intCacheMin + 1]*object.Integer

func init() {
	for i := range intCache {
		intCache[i] = &object.Integer{Value: int64(intCacheMin + i)}
	}
}

// Int renvoie l'entier v (sans allocation pour les petites valeurs).
func Int(v int64) object.Object {
	if v >= intCacheMin && v <= intCacheMax {
		return intCache[v-intCacheMin]
	}
	return &object.Integer{Value: v}
}

func Bool(b bool) object.Object {
	if b {
		return TRUE
	}
	return FALSE
}

func Str(s string) object.Object             { return &object.String{Value: s} }
func Float(f float64) object.Object          { return &object.Float{Value: f} }
func Array(v ...object.Object) object.Object { return &object.Array{Elements: v} }
func Truthy(o object.Object) bool            { return interp.IsTruthy(o) }

// --- opérateurs -------------------------------------------------------------

func ints(a, b object.Object) (int64, int64, bool) {
	x, ok1 := a.(*object.Integer)
	y, ok2 := b.(*object.Integer)
	if ok1 && ok2 {
		return x.Value, y.Value, true
	}
	return 0, 0, false
}

func infix(op string, a, b object.Object) object.Object { return check(interp.Infix(op, a, b)) }

func Add(a, b object.Object) object.Object {
	if x, y, ok := ints(a, b); ok {
		return Int(x + y)
	}
	return infix("+", a, b)
}
func Sub(a, b object.Object) object.Object {
	if x, y, ok := ints(a, b); ok {
		return Int(x - y)
	}
	return infix("-", a, b)
}
func Mul(a, b object.Object) object.Object {
	if x, y, ok := ints(a, b); ok {
		return Int(x * y)
	}
	return infix("*", a, b)
}
func Div(a, b object.Object) object.Object { return infix("/", a, b) }
func Mod(a, b object.Object) object.Object { return infix("%", a, b) }
func Eq(a, b object.Object) object.Object  { return eqne("==", a, b) }
func Ne(a, b object.Object) object.Object  { return eqne("!=", a, b) }
func Lt(a, b object.Object) object.Object  { return cmp("<", a, b) }
func Le(a, b object.Object) object.Object  { return cmp("<=", a, b) }
func Gt(a, b object.Object) object.Object  { return cmp(">", a, b) }
func Ge(a, b object.Object) object.Object  { return cmp(">=", a, b) }
func Neg(a object.Object) object.Object    { return check(interp.Prefix("-", a)) }
func Not(a object.Object) object.Object    { return Bool(!interp.IsTruthy(a)) }

func eqne(op string, a, b object.Object) object.Object {
	if x, y, ok := ints(a, b); ok {
		return Bool((x == y) == (op == "=="))
	}
	return infix(op, a, b)
}

func cmp(op string, a, b object.Object) object.Object {
	if x, y, ok := ints(a, b); ok {
		switch op {
		case "<":
			return Bool(x < y)
		case "<=":
			return Bool(x <= y)
		case ">":
			return Bool(x > y)
		default:
			return Bool(x >= y)
		}
	}
	return infix(op, a, b)
}

// --- collections ------------------------------------------------------------

// Index lit a[i] (la ligne est celle de l'expression d'indexation).
func Index(line int, a, i object.Object) object.Object {
	L(line)
	if arr, ok := a.(*object.Array); ok {
		if k, ok := i.(*object.Integer); ok && k.Value >= 0 && k.Value < int64(len(arr.Elements)) {
			return arr.Elements[k.Value]
		}
	}
	return check(interp.Index(a, i))
}

// SetIndex exécute a[i] = v.
func SetIndex(a, i, v object.Object) { check(interp.SetIndex(a, i, v)) }

// Iter renvoie les éléments parcourus par `for x in o` (tableau ou chaîne).
func Iter(o object.Object) []object.Object {
	switch v := o.(type) {
	case *object.Array:
		return v.Elements
	case *object.String:
		n := v.Len()
		out := make([]object.Object, n)
		for k := 0; k < n; k++ {
			out[k] = v.CharAt(k)
		}
		return out
	}
	Fail("for: %s is not iterable (array or string expected)", o.Type())
	return nil
}

// NewStruct crée une instance ; vals suit l'ordre des champs du littéral.
func NewStruct(name string, declared, names []string, vals ...object.Object) object.Object {
	fields := make(map[string]object.Object, len(names))
	for k, n := range names {
		fields[n] = vals[k]
	}
	return &object.Struct{TypeName: name, FieldNames: declared, Fields: fields}
}

// Field lit o.name.
func Field(o object.Object, name string) object.Object {
	s, ok := o.(*object.Struct)
	if !ok {
		Fail("field access '.%s' on %s (struct expected)", name, o.Type())
	}
	v, ok := s.Fields[name]
	if !ok {
		Fail("unknown field: %s.%s", s.TypeName, name)
	}
	return v
}

// SetField exécute o.name = v.
func SetField(o object.Object, name string, v object.Object) {
	s, ok := o.(*object.Struct)
	if !ok {
		Fail("field assignment '.%s' on %s (struct expected)", name, o.Type())
	}
	if _, ok := s.Fields[name]; !ok {
		Fail("unknown field: %s.%s", s.TypeName, name)
	}
	s.Fields[name] = v
}

// --- fonctions --------------------------------------------------------------

// Func crée une valeur fonction (lambda, fonction locale ou de premier niveau).
func Func(name string, params []string, fn func(args []object.Object) object.Object) *object.NativeFunction {
	return &object.NativeFunction{Name: name, Params: params, Fn: fn}
}

// ArityError signale un appel avec un mauvais nombre d'arguments.
func ArityError(line int, name string, want, got int) object.Object {
	L(line)
	Fail("%s expects %d argument(s), got %d", name, want, got)
	return NULL
}

// Call appelle une valeur fonction (fonction Zix ou builtin).
func Call(line int, name string, fn object.Object, args ...object.Object) object.Object {
	L(line)
	switch f := fn.(type) {
	case *object.NativeFunction:
		if len(args) != len(f.Params) {
			Fail("%s expects %d argument(s), got %d", name, len(f.Params), len(args))
		}
		if !interp.InParallel() {
			callName = name // la pile Zix nomme l'appel, pas la fonction
		}
		return f.Fn(args)
	case *object.Builtin:
		return check(f.Fn(args...))
	}
	Fail("%s is not a function", name)
	return NULL
}

// CallV : appel d'une valeur calculée (adder(5)(10)), nommé lambda.
func CallV(line int, fn object.Object, args ...object.Object) object.Object {
	switch fn.(type) {
	case *object.NativeFunction, *object.Builtin:
		return Call(line, "lambda", fn, args...)
	}
	L(line)
	Fail("cannot call a value of type %s", fn.Type())
	return NULL
}

// --- bibliothèque standard ---------------------------------------------------

var (
	out  = bufio.NewWriterSize(os.Stdout, 1<<16)
	host = interp.New()
)

// B renvoie le builtin de ce nom (print écrit dans la sortie du programme).
func B(name string) *object.Builtin {
	if name == "print" {
		return &object.Builtin{Name: "print", Fn: func(args ...object.Object) object.Object {
			Print(args...)
			return NULL
		}}
	}
	b, ok := host.Builtin(name)
	if !ok {
		panic("zrt: unknown builtin " + name)
	}
	return b
}

// CallB appelle un builtin (la ligne est celle de l'appel).
func CallB(line int, b *object.Builtin, args ...object.Object) object.Object {
	L(line)
	return check(b.Fn(args...))
}

// Print affiche ses arguments séparés par des espaces (comme l'interpréteur).
func Print(args ...object.Object) {
	if interp.InParallel() {
		Fail("print is not allowed in a parallel function")
	}
	for k, a := range args {
		if k > 0 {
			out.WriteByte(' ')
		}
		out.WriteString(a.Inspect())
	}
	out.WriteByte('\n')
}

// --- emprunts ---------------------------------------------------------------

// Borrow emprunte une variable ; emprunter un emprunt le transmet tel quel.
func Borrow(slot *object.Object, mut bool) object.Object {
	if p, ok := (*slot).(*object.Pointer); ok {
		return p
	}
	return &object.Pointer{Elem: slot, Mutable: mut}
}

// Deref lit à travers un emprunt (paramètre `ref`).
func Deref(o object.Object) object.Object {
	if p, ok := o.(*object.Pointer); ok {
		return *p.Elem
	}
	return o
}

// Store affecte une variable, à travers l'emprunt si elle en contient un.
func Store(slot *object.Object, v object.Object, name string) {
	if p, ok := (*slot).(*object.Pointer); ok {
		if !p.Mutable {
			Fail("write through a non-mutable reference: %s", name)
		}
		*p.Elem = v
		return
	}
	*slot = v
}

// --- erreurs et programme ----------------------------------------------------

// Try exécute body ; une erreur Zix est rattrapée et son message renvoyé.
// ctl / rv transmettent un return, break ou continue sorti du corps.
func Try(body func() (int, object.Object)) (ctl int, rv object.Object, msg string, failed bool) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(ZError)
			if !ok {
				panic(r)
			}
			msg, failed = interp.StripLine(e.Msg), true
		}
	}()
	ctl, rv = body()
	return
}

// depth : appels de fonctions Zix en cours (programme principal compris,
// comme la VM). Propre à chaque tâche ; non suivi pendant parallel_map.
var depth = 1

// frame : un appel en cours, pour la trace d'une erreur non rattrapée.
type frame struct {
	name string // nom de l'appel (celui de la variable pour une valeur fonction)
	line int    // ligne de l'appel dans la fonction appelante
}

var (
	stack     []frame // stack[:depth-1] : appels en cours, du plus externe au plus profond
	callName  string  // nom donné par Call à l'appel qui commence
	failDepth int     // profondeur et ligne de la dernière erreur levée
	failLine  int
)

// Enter ouvre l'appel d'une fonction Zix générée (suivi de « defer Leave() ») :
// il l'inscrit dans la pile Zix (nom, ligne de l'appel) et, au-delà de
// interp.MaxCallDepth, lève une erreur rattrapable plutôt que le débordement
// fatal de la pile Go.
func Enter(name string) {
	if depth >= interp.MaxCallDepth || interp.InParallel() {
		enterSlow()
		return
	}
	if callName != "" {
		name, callName = callName, ""
	}
	if k := depth - 1; k < len(stack) {
		stack[k] = frame{name, Line}
	} else {
		stack = append(stack, frame{name, Line})
	}
	depth++
}

func enterSlow() {
	if interp.InParallel() {
		return
	}
	Fail("stack overflow (too much recursion)")
}

// Leave ferme l'appel ouvert par Enter (aussi quand une erreur le traverse :
// la pile garde alors ses entrées, lues par zixTrace).
func Leave() {
	if !interp.InParallel() {
		depth--
	}
}

// Exit termine le programme (builtin exit) après avoir vidé la sortie.
func Exit(code int) {
	out.Flush()
	os.Exit(code)
}

// zixTrace décrit la pile au moment de la dernière erreur levée, de l'appel
// le plus profond au programme principal, comme l'interpréteur.
func zixTrace() string {
	n := failDepth - 1
	if n <= 0 || n > len(stack) {
		return ""
	}
	lines := make([]string, 0, n+1)
	line := failLine
	for k := n - 1; k >= 0; k-- {
		lines = append(lines, fmt.Sprintf("  in %s, line %d\n", stack[k].name, line))
		line = stack[k].line
	}
	lines = append(lines, fmt.Sprintf("  in main, line %d\n", line))
	return interp.ElideTrace(lines)
}

// Run exécute le programme principal : une erreur non rattrapée est affichée
// comme le fait l'interpréteur, avec le code de sortie 1.
// callInTask exécute fn(args) pour spawn ; une erreur Zix devient une valeur
// erreur (transmise à main par l'ordonnanceur).
func callInTask(fn object.Object, args []object.Object) (res object.Object) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(ZError)
			if !ok {
				panic(r)
			}
			res = &object.Error{Message: e.Msg}
		}
	}()
	Call(Line, "spawn", fn, args...)
	return NULL
}

// callParallel exécute fn(args) dans un fil de parallel_map (résultat ou
// valeur erreur).
func callParallel(fn object.Object, args []object.Object) (res object.Object) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(ZError)
			if !ok {
				panic(r)
			}
			res = &object.Error{Message: e.Msg}
		}
	}()
	return Call(Line, "parallel_map", fn, args...)
}

// taskState : état d'exécution propre à chaque tâche.
type taskState struct {
	line, depth int
	stack       []frame
	callName    string
}

func init() {
	// La ligne courante et la profondeur d'appel sont propres à chaque tâche.
	sched.Register(sched.Hook{
		Save: func() any { return taskState{Line, depth, stack, callName} },
		Restore: func(v any) {
			st := v.(taskState)
			Line, depth, stack, callName = st.line, st.depth, st.stack, st.callName
		},
		Init: func() { Line, depth, stack, callName = 0, 1, nil, "" },
	})
}

func Run(main func()) {
	host.Args = os.Args[1:]
	host.ExitFunc = Exit
	host.Caller = callInTask
	host.ParallelCaller = func() func(object.Object, []object.Object) object.Object { return callParallel }
	interp.BeforeInput = func() { out.Flush() } // question affichée avant la lecture
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(ZError)
			if !ok {
				out.Flush()
				panic(r)
			}
			out.Flush()
			fmt.Fprintln(os.Stderr, e.Msg)
			fmt.Fprint(os.Stderr, zixTrace())
			os.Exit(1)
		}
		out.Flush()
	}()
	main()
}
