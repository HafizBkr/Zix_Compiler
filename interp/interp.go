// Package interp exécute un AST Zix par parcours d'arbre (tree-walking).
//
// C'est le backend d'exécution de référence. Un vrai générateur de code (vers
// du bytecode ou une cible native) pourrait le remplacer : il suffirait de
// consommer le même AST produit par le parser.
package interp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"hafizbkrcompiler/ast"
	"hafizbkrcompiler/object"
	"hafizbkrcompiler/sched"
)

// Singletons : évite d'allouer à chaque littéral booléen / null.
var (
	NULL     = &object.Null{}
	TRUE     = &object.Boolean{Value: true}
	FALSE    = &object.Boolean{Value: false}
	BREAK    = &object.Break{}
	CONTINUE = &object.Continue{}
)

// Cache de petits entiers : évite d'allouer un object.Integer pour chaque
// valeur courante (indices de boucle, petits calculs). Réduit le temps ET la
// pression mémoire (moins de déchets pour le GC).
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

// makeInt renvoie un Integer, depuis le cache si possible.
func makeInt(v int64) *object.Integer {
	if v >= intCacheMin && v <= intCacheMax {
		return intCache[v-intCacheMin]
	}
	return &object.Integer{Value: v}
}

// Interpreter garde l'état global (sortie + builtins).
type Interpreter struct {
	out      *strings.Builder
	builtins map[string]*object.Builtin
	structs  map[string][]string        // nom de structure -> champs déclarés
	enums    map[string]map[string]bool // nom d'énum -> ensemble des membres

	// retVal : un ReturnValue réutilisé. Une valeur de retour est toujours
	// déballée immédiatement par l'appelant, donc un seul exemplaire suffit
	// (évite une allocation par return).
	retVal *object.ReturnValue

	// envPool recycle les Environment des appels « sûrs » (sans closure ni
	// emprunt), évitant une allocation par appel de fonction.
	envPool []*object.Environment

	// TraceDrops affiche la libération (drop) des valeurs possédées en fin de
	// portée, dans l'ordre inverse de leur déclaration.
	TraceDrops bool

	// Args : arguments passés au script (builtin cli_args).
	Args []string
	// BeforeExit (optionnel) est appelé par le builtin exit() juste avant de
	// terminer le processus (ex. pour écrire un profil CPU).
	BeforeExit func()
	// ExitFunc (optionnel) remplace la fin du processus par exit() : elle ne doit
	// pas revenir (les tests l'utilisent pour arrêter proprement le programme,
	// la sortie restant dans le tampon).
	ExitFunc func(code int)
	// Caller (optionnel) appelle une valeur fonction propre au moteur (VM,
	// runtime Go) : utilisé par spawn.
	Caller func(fn object.Object, args []object.Object) object.Object
	// ParallelCaller (optionnel) fournit, pour chaque fil de parallel_map, une
	// fonction d'appel indépendante (VM, runtime Go).
	ParallelCaller func() func(fn object.Object, args []object.Object) object.Object
}

// New crée un interpréteur. La sortie de `print` est capturée dans un buffer
// récupérable via Output(), ce qui rend l'exécution testable.
func New() *Interpreter {
	sched.Reset() // nouveau programme : seule la tâche main existe
	i := &Interpreter{
		out:     &strings.Builder{},
		structs: map[string][]string{},
		enums:   map[string]map[string]bool{},
		retVal:  &object.ReturnValue{},
	}
	i.initBuiltins()
	return i
}

// worker : un interpréteur pour un fil de parallel_map (sortie, valeur de
// retour et recyclage des portées à lui ; structures et réglages partagés).
func (i *Interpreter) worker() *Interpreter {
	w := &Interpreter{
		out: &strings.Builder{}, structs: i.structs, enums: i.enums,
		retVal: &object.ReturnValue{}, Args: i.Args, Caller: i.Caller,
		ParallelCaller: i.ParallelCaller,
	}
	w.initBuiltins()
	return w
}

func (i *Interpreter) initBuiltins() {
	i.builtins = map[string]*object.Builtin{
		"print":     {Name: "print", Fn: i.builtinPrint},
		"len":       {Name: "len", Fn: builtinLen},
		"push":      {Name: "push", Fn: builtinPush},
		"slice":     {Name: "slice", Fn: builtinSlice},
		"map":       {Name: "map", Fn: builtinMap},
		"put":       {Name: "put", Fn: builtinPut},
		"get":       {Name: "get", Fn: builtinGet},
		"has":       {Name: "has", Fn: builtinHas},
		"keys":      {Name: "keys", Fn: builtinKeys},
		"read_file": {Name: "read_file", Fn: builtinReadFile},
		// --- bibliothèque standard de scripting ---
		"str":        {Name: "str", Fn: builtinStr},
		"int":        {Name: "int", Fn: builtinInt},
		"float":      {Name: "float", Fn: builtinFloat},
		"upper":      {Name: "upper", Fn: builtinStrFn("upper", strings.ToUpper)},
		"lower":      {Name: "lower", Fn: builtinStrFn("lower", strings.ToLower)},
		"trim":       {Name: "trim", Fn: builtinStrFn("trim", strings.TrimSpace)},
		"split":      {Name: "split", Fn: builtinSplit},
		"join":       {Name: "join", Fn: builtinJoin},
		"contains":   {Name: "contains", Fn: builtinContains},
		"replace":    {Name: "replace", Fn: builtinReplace},
		"write_file": {Name: "write_file", Fn: builtinWriteFile},
		"read_lines": {Name: "read_lines", Fn: builtinReadLines},
		"input":      {Name: "input", Fn: builtinInput},
		"cli_args":   {Name: "cli_args", Fn: i.builtinCliArgs},
		"abs":        {Name: "abs", Fn: builtinAbs},
		"min":        {Name: "min", Fn: builtinMinMax("min", true)},
		"max":        {Name: "max", Fn: builtinMinMax("max", false)},
		"range":      {Name: "range", Fn: builtinRange},
		"reverse":    {Name: "reverse", Fn: builtinReverse},
		"sort":       {Name: "sort", Fn: builtinSort},
		"repeat":     {Name: "repeat", Fn: builtinRepeat},
		"ord":        {Name: "ord", Fn: builtinOrd},
		"chr":        {Name: "chr", Fn: builtinChr},
		// --- maths ---
		"sqrt":       {Name: "sqrt", Fn: builtinMathFn("sqrt", math.Sqrt)},
		"floor":      {Name: "floor", Fn: builtinFloorCeilRound("floor", math.Floor)},
		"ceil":       {Name: "ceil", Fn: builtinFloorCeilRound("ceil", math.Ceil)},
		"round":      {Name: "round", Fn: builtinFloorCeilRound("round", math.Round)},
		"pow":        {Name: "pow", Fn: builtinPow},
		"random":     {Name: "random", Fn: builtinRandom},
		"random_int": {Name: "random_int", Fn: builtinRandomInt},
		// --- temps, environnement, format ---
		"now":    {Name: "now", Fn: builtinNow},
		"getenv": {Name: "getenv", Fn: builtinGetenv},
		"exit":   {Name: "exit", Fn: i.builtinExit},
		"format": {Name: "format", Fn: builtinFormat},
		"equal":  {Name: "equal", Fn: builtinEqual},
		// __call(f, args...) : appel d'une valeur calculée (traité par
		// evalCall et par chaque moteur ; jamais appelé par cette entrée).
		"__call": {Name: "__call", Fn: func(...object.Object) object.Object { return newError("__call: internal call") }},
		// --- JSON ---
		"json_parse": {Name: "json_parse", Fn: builtinJSONParse},
		"json_str":   {Name: "json_str", Fn: builtinJSONStr},
		// --- système de fichiers ---
		"exists":   {Name: "exists", Fn: builtinExists},
		"list_dir": {Name: "list_dir", Fn: builtinListDir},
		// --- expressions régulières ---
		"match":    {Name: "match", Fn: builtinMatch},
		"find_all": {Name: "find_all", Fn: builtinFindAll},
		// --- réseau ---
		"http_get": {Name: "http_get", Fn: builtinHTTPGet},
		// --- réflexion & erreurs ---
		"type_of": {Name: "type_of", Fn: builtinTypeOf},
		// --- système ---
		"exec":  {Name: "exec", Fn: builtinExec},
		"date":  {Name: "date", Fn: builtinDate},
		"sleep": {Name: "sleep", Fn: builtinSleep},
		"raise": {Name: "raise", Fn: builtinRaise},
		// --- chemins, dossiers, dates formatées, options ---
		"path_join":   {Name: "path_join", Fn: builtinPathJoin},
		"path_base":   {Name: "path_base", Fn: builtinPathFn("path_base", filepath.Base)},
		"path_dir":    {Name: "path_dir", Fn: builtinPathFn("path_dir", filepath.Dir)},
		"path_ext":    {Name: "path_ext", Fn: builtinPathFn("path_ext", filepath.Ext)},
		"mkdir":       {Name: "mkdir", Fn: builtinMkdir},
		"remove":      {Name: "remove", Fn: builtinRemove},
		"date_format": {Name: "date_format", Fn: builtinDateFormat},
		"parse_flags": {Name: "parse_flags", Fn: builtinParseFlags},
		"try_int":     {Name: "try_int", Fn: builtinTry("try_int", builtinInt)},
		"try_float":   {Name: "try_float", Fn: builtinTry("try_float", builtinFloat)},
		"type_name":   {Name: "type_name", Fn: builtinTypeName},
		"spawn":       {Name: "spawn", Fn: i.builtinSpawn},
		"channel":     {Name: "channel", Fn: builtinChannel},
		"send":        {Name: "send", Fn: builtinSend},
		"recv":        {Name: "recv", Fn: builtinRecv},
		"close":       {Name: "close", Fn: builtinClose},
		"yield":       {Name: "yield", Fn: builtinYield},
		"select":      {Name: "select", Fn: builtinSelect},
		"starts_with": {Name: "starts_with", Fn: builtinStartsWith},
		"ends_with":   {Name: "ends_with", Fn: builtinEndsWith},
		"is_dir":      {Name: "is_dir", Fn: builtinIsDir},
		"matches":     {Name: "matches", Fn: builtinMatches},
		"json_pretty": {Name: "json_pretty", Fn: builtinJSONPretty},
	}
	i.builtins["parallel_map"] = &object.Builtin{Name: "parallel_map", Fn: i.builtinParallelMap}
	i.builtins["clone"] = &object.Builtin{Name: "clone", Fn: builtinClone}
}

func (i *Interpreter) builtinCliArgs(args ...object.Object) object.Object {
	elems := make([]object.Object, len(i.Args))
	for k, a := range i.Args {
		elems[k] = &object.String{Value: a}
	}
	return &object.Array{Elements: elems}
}

// Output renvoie tout ce qui a été imprimé depuis la création.
func (i *Interpreter) Output() string { return i.out.String() }

// TakeOutput renvoie la sortie accumulée et la réinitialise (pour le REPL).
func (i *Interpreter) TakeOutput() string {
	s := i.out.String()
	i.out.Reset()
	return s
}

// EvalLine évalue un programme dans un environnement persistant (REPL) et
// renvoie la valeur de la dernière instruction.
func (i *Interpreter) EvalLine(prog *ast.Program, env *object.Environment) object.Object {
	var result object.Object = NULL
	for _, s := range prog.Statements {
		result = i.eval(s, env)
		if _, ok := result.(*object.Error); ok {
			return result
		}
	}
	return result
}

func (i *Interpreter) builtinPrint(args ...object.Object) object.Object {
	if InParallel() {
		return newError("print is not allowed in a parallel function")
	}
	parts := make([]string, len(args))
	for j, a := range args {
		parts[j] = a.Inspect()
	}
	i.out.WriteString(strings.Join(parts, " "))
	i.out.WriteString("\n")
	return NULL
}

// builtinLen renvoie la longueur d'une chaîne (en caractères) ou d'un tableau.
func builtinLen(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("len expects 1 argument, got %d", len(args))
	}
	switch a := args[0].(type) {
	case *object.String:
		return makeInt(int64(a.Len()))
	case *object.Array:
		return makeInt(int64(len(a.Elements)))
	case *object.Map:
		return makeInt(int64(len(a.KeyOrder)))
	default:
		return newError("len does not accept %s", a.Type())
	}
}

// builtinSlice renvoie une sous-partie d'une chaîne ou d'un tableau : [début, fin[.
func builtinSlice(args ...object.Object) object.Object {
	if len(args) != 3 {
		return newError("slice expects 3 arguments (value, start, end), got %d", len(args))
	}
	start, ok1 := args[1].(*object.Integer)
	end, ok2 := args[2].(*object.Integer)
	if !ok1 || !ok2 {
		return newError("slice: start and end must be integers")
	}
	// Bornes vérifiées comme t[i] : 0 <= start <= end <= taille.
	bounds := func(n int) (int, int, object.Object) {
		a, b := start.Value, end.Value
		if a < 0 || b > int64(n) || a > b {
			return 0, 0, newError("slice: bounds [%d:%d] out of range (size %d)", a, b, n)
		}
		return int(a), int(b), nil
	}
	switch v := args[0].(type) {
	case *object.String:
		if v.IsASCII() {
			a, b, err := bounds(len(v.Value))
			if err != nil {
				return err
			}
			return &object.String{Value: v.Value[a:b]}
		}
		r := v.Runes()
		a, b, err := bounds(len(r))
		if err != nil {
			return err
		}
		return &object.String{Value: string(r[a:b])}
	case *object.Array:
		a, b, err := bounds(len(v.Elements))
		if err != nil {
			return err
		}
		out := make([]object.Object, b-a)
		copy(out, v.Elements[a:b])
		return &object.Array{Elements: out}
	default:
		return newError("slice does not accept %s", v.Type())
	}
}

// --- Maps -----------------------------------------------------------------

func builtinMap(args ...object.Object) object.Object {
	if len(args) != 0 {
		return newError("map expects no argument")
	}
	return object.NewMap()
}

func mapKey(o object.Object) (string, *object.Error) {
	s, ok := o.(*object.String)
	if !ok {
		return "", newError("invalid map key: %s (string expected)", o.Type())
	}
	return s.Value, nil
}

func builtinPut(args ...object.Object) object.Object {
	if len(args) != 3 {
		return newError("put expects 3 arguments (map, key, value)")
	}
	m, ok := args[0].(*object.Map)
	if !ok {
		return newError("put: first argument must be a map, got %s", args[0].Type())
	}
	k, err := mapKey(args[1])
	if err != nil {
		return err
	}
	m.Put(k, args[2])
	return NULL
}

func builtinGet(args ...object.Object) object.Object {
	if len(args) != 2 {
		return newError("get expects 2 arguments (map, key)")
	}
	m, ok := args[0].(*object.Map)
	if !ok {
		return newError("get: first argument must be a map, got %s", args[0].Type())
	}
	k, err := mapKey(args[1])
	if err != nil {
		return err
	}
	if v, ok := m.Pairs[k]; ok {
		return v
	}
	return NULL // clé absente
}

func builtinHas(args ...object.Object) object.Object {
	if len(args) != 2 {
		return newError("has expects 2 arguments (map, key)")
	}
	m, ok := args[0].(*object.Map)
	if !ok {
		return newError("has: first argument must be a map, got %s", args[0].Type())
	}
	k, err := mapKey(args[1])
	if err != nil {
		return err
	}
	_, ok = m.Pairs[k]
	return boolToObj(ok)
}

func builtinKeys(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("keys expects 1 argument (map)")
	}
	m, ok := args[0].(*object.Map)
	if !ok {
		return newError("keys: argument must be a map, got %s", args[0].Type())
	}
	elems := make([]object.Object, len(m.KeyOrder))
	for i, k := range m.KeyOrder {
		elems[i] = &object.String{Value: k}
	}
	return &object.Array{Elements: elems}
}

// --- Bibliothèque standard de scripting ----------------------------------

func builtinStr(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("str expects 1 argument, got %d", len(args))
	}
	return &object.String{Value: args[0].Inspect()}
}

// builtinTry : try_int / try_float renvoient [true, valeur] ou [false,
// message] au lieu d'une erreur (base de parse_int / parse_float).
func builtinTry(name string, conv func(...object.Object) object.Object) func(...object.Object) object.Object {
	return func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("%s expects 1 argument(s), got %d", name, len(args))
		}
		r := conv(args...)
		if e, ok := r.(*object.Error); ok {
			return &object.Array{Elements: []object.Object{FALSE, &object.String{Value: StripLine(e.Message)}}}
		}
		return &object.Array{Elements: []object.Object{TRUE, r}}
	}
}

func builtinInt(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("int expects 1 argument, got %d", len(args))
	}
	switch a := args[0].(type) {
	case *object.Integer:
		return a
	case *object.Float:
		if !floatFitsInt(a.Value) { // NaN, infini ou hors de int64 : pas de valeur fausse
			return newError("int: %s is out of range", a.Inspect())
		}
		return makeInt(int64(a.Value)) // troncature
	case *object.String:
		v, err := strconv.ParseInt(strings.TrimSpace(a.Value), 10, 64)
		if err != nil {
			return newError("int: cannot convert %q to an integer", a.Value)
		}
		return makeInt(v)
	default:
		return newError("int: cannot convert %s", a.Type())
	}
}

func builtinFloat(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("float expects 1 argument, got %d", len(args))
	}
	switch a := args[0].(type) {
	case *object.Float:
		return a
	case *object.Integer:
		return &object.Float{Value: float64(a.Value)}
	case *object.String:
		v, err := strconv.ParseFloat(strings.TrimSpace(a.Value), 64)
		if err != nil {
			return newError("float: cannot convert %q to a float", a.Value)
		}
		return &object.Float{Value: v}
	default:
		return newError("float: cannot convert %s", a.Type())
	}
}

func builtinStrFn(name string, fn func(string) string) func(...object.Object) object.Object {
	return func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("%s expects 1 argument, got %d", name, len(args))
		}
		s, ok := args[0].(*object.String)
		if !ok {
			return newError("%s expects a string, got %s", name, args[0].Type())
		}
		return &object.String{Value: fn(s.Value)}
	}
}

func builtinSplit(args ...object.Object) object.Object {
	if len(args) != 2 {
		return newError("split expects 2 arguments (string, separator)")
	}
	s, ok1 := args[0].(*object.String)
	sep, ok2 := args[1].(*object.String)
	if !ok1 || !ok2 {
		return newError("split expects two strings")
	}
	parts := strings.Split(s.Value, sep.Value)
	elems := make([]object.Object, len(parts))
	for i, p := range parts {
		elems[i] = &object.String{Value: p}
	}
	return &object.Array{Elements: elems}
}

func builtinJoin(args ...object.Object) object.Object {
	if len(args) != 2 {
		return newError("join expects 2 arguments (array, separator)")
	}
	arr, ok1 := args[0].(*object.Array)
	sep, ok2 := args[1].(*object.String)
	if !ok1 || !ok2 {
		return newError("join expects an array and a string")
	}
	parts := make([]string, len(arr.Elements))
	for i, e := range arr.Elements {
		parts[i] = e.Inspect()
	}
	return &object.String{Value: strings.Join(parts, sep.Value)}
}

func builtinContains(args ...object.Object) object.Object {
	if len(args) != 2 {
		return newError("contains expects 2 arguments")
	}
	s, ok1 := args[0].(*object.String)
	sub, ok2 := args[1].(*object.String)
	if !ok1 || !ok2 {
		return newError("contains expects two strings")
	}
	return boolToObj(strings.Contains(s.Value, sub.Value))
}

func builtinReplace(args ...object.Object) object.Object {
	if len(args) != 3 {
		return newError("replace expects 3 arguments (string, old, new)")
	}
	s, ok1 := args[0].(*object.String)
	old, ok2 := args[1].(*object.String)
	nw, ok3 := args[2].(*object.String)
	if !ok1 || !ok2 || !ok3 {
		return newError("replace expects three strings")
	}
	return &object.String{Value: strings.ReplaceAll(s.Value, old.Value, nw.Value)}
}

func builtinWriteFile(args ...object.Object) object.Object {
	if len(args) != 2 {
		return newError("write_file expects 2 arguments (path, content)")
	}
	path, ok1 := args[0].(*object.String)
	content, ok2 := args[1].(*object.String)
	if !ok1 || !ok2 {
		return newError("write_file expects two strings")
	}
	if err := os.WriteFile(path.Value, []byte(content.Value), 0o644); err != nil {
		return newError("write_file: %v", err)
	}
	return NULL
}

func builtinReadLines(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("read_lines expects 1 argument (path)")
	}
	path, ok := args[0].(*object.String)
	if !ok {
		return newError("read_lines: path must be a string")
	}
	data, err := os.ReadFile(path.Value)
	if err != nil {
		return newError("read_lines: %v", err)
	}
	text := strings.TrimRight(string(data), "\n")
	var lines []object.Object
	if text != "" {
		for _, l := range strings.Split(text, "\n") {
			lines = append(lines, &object.String{Value: l})
		}
	}
	return &object.Array{Elements: lines}
}

var stdinReader *bufio.Reader

// BeforeInput, s'il est défini, est appelé avant chaque lecture de input() :
// le programme principal y écrit la sortie accumulée par print, pour que la
// question s'affiche avant que le programme attende la réponse.
var BeforeInput func()

func builtinInput(args ...object.Object) object.Object {
	if len(args) != 0 {
		return newError("input expects no argument")
	}
	if BeforeInput != nil {
		BeforeInput()
	}
	if stdinReader == nil {
		stdinReader = bufio.NewReader(os.Stdin)
	}
	line, err := stdinReader.ReadString('\n')
	if err != nil && line == "" {
		return &object.String{Value: ""} // fin d'entrée
	}
	return &object.String{Value: strings.TrimRight(line, "\r\n")}
}

// --- Nombres et collections -----------------------------------------------

func builtinAbs(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("abs expects 1 argument")
	}
	switch n := args[0].(type) {
	case *object.Integer:
		if n.Value < 0 {
			return makeInt(-n.Value)
		}
		return n
	case *object.Float:
		return &object.Float{Value: math.Abs(n.Value)}
	}
	return newError("abs expects a number, got %s", args[0].Type())
}

// builtinMinMax fabrique min/max : variadiques, au moins 1 nombre (int et
// float mêlés) ; renvoie l'argument choisi tel quel (le premier en cas
// d'égalité). NaN compte comme plus grand que tout.
func builtinMinMax(name string, isMin bool) func(...object.Object) object.Object {
	return func(args ...object.Object) object.Object {
		if len(args) == 0 {
			return newError("%s expects at least 1 argument", name)
		}
		for _, a := range args {
			if !isNumeric(a) {
				return newError("%s expects numbers, got %s", name, a.Type())
			}
		}
		best := args[0]
		for _, a := range args[1:] {
			c := numCompare(a, best)
			if (isMin && c < 0) || (!isMin && c > 0) {
				best = a
			}
		}
		return best
	}
}

// numCompare compare deux nombres (int ou float) par valeur : -1, 0 ou 1.
// NaN est plus grand que tout nombre, et égal à NaN.
func numCompare(a, b object.Object) int {
	if x, ok := a.(*object.Integer); ok {
		if y, ok := b.(*object.Integer); ok {
			switch {
			case x.Value < y.Value:
				return -1
			case x.Value > y.Value:
				return 1
			}
			return 0
		}
	}
	fa, fb := toFloat(a), toFloat(b)
	an, bn := math.IsNaN(fa), math.IsNaN(fb)
	switch {
	case an && bn:
		return 0
	case an:
		return 1
	case bn:
		return -1
	case fa < fb:
		return -1
	case fa > fb:
		return 1
	}
	return 0
}

// sortCompare : ordre total des nombres pour sort (identique à zsort_num du
// runtime C) : par valeur, puis, à valeur égale, un int avant un float et
// -0.0 avant 0.0. Le résultat ne dépend donc pas de l'algorithme de tri.
func sortCompare(a, b object.Object) int {
	if c := numCompare(a, b); c != 0 {
		return c
	}
	_, ai := a.(*object.Integer)
	_, bi := b.(*object.Integer)
	switch {
	case ai && !bi:
		return -1
	case !ai && bi:
		return 1
	case ai:
		return 0
	}
	sa, sb := math.Signbit(toFloat(a)), math.Signbit(toFloat(b))
	switch {
	case sa && !sb:
		return -1
	case !sa && sb:
		return 1
	}
	return 0
}

// builtinRange : range(n) -> [0..n-1] ; range(a, b) -> [a..b-1].
func builtinRange(args ...object.Object) object.Object {
	var start, end int64
	switch len(args) {
	case 1:
		n, ok := args[0].(*object.Integer)
		if !ok {
			return newError("range expects integers")
		}
		end = n.Value
	case 2:
		a, ok1 := args[0].(*object.Integer)
		b, ok2 := args[1].(*object.Integer)
		if !ok1 || !ok2 {
			return newError("range expects integers")
		}
		start, end = a.Value, b.Value
	default:
		return newError("range expects 1 or 2 arguments")
	}
	var elems []object.Object
	for k := start; k < end; k++ {
		elems = append(elems, makeInt(k))
	}
	return &object.Array{Elements: elems}
}

func builtinReverse(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("reverse expects 1 argument")
	}
	switch v := args[0].(type) {
	case *object.Array:
		n := len(v.Elements)
		out := make([]object.Object, n)
		for k, e := range v.Elements {
			out[n-1-k] = e
		}
		return &object.Array{Elements: out}
	case *object.String:
		r := []rune(v.Value)
		for a, b := 0, len(r)-1; a < b; a, b = a+1, b-1 {
			r[a], r[b] = r[b], r[a]
		}
		return &object.String{Value: string(r)}
	default:
		return newError("reverse does not accept %s", args[0].Type())
	}
}

// builtinSort trie un tableau de nombres (int et float mêlés) ou de chaînes
// (nouveau tableau).
func builtinSort(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("sort expects 1 argument")
	}
	arr, ok := args[0].(*object.Array)
	if !ok {
		return newError("sort expects an array")
	}
	out := make([]object.Object, len(arr.Elements))
	copy(out, arr.Elements)
	if len(out) == 0 {
		return &object.Array{Elements: out}
	}
	// Que des nombres, ou que des chaînes : un tableau mixte ferait paniquer
	// les assertions de type du comparateur.
	_, strs := out[0].(*object.String)
	for _, el := range out {
		_, s := el.(*object.String)
		if s != strs || (!s && !isNumeric(el)) {
			return newError("sort: array of numbers or strings expected")
		}
	}
	if strs {
		sort.Slice(out, func(a, b int) bool {
			return out[a].(*object.String).Value < out[b].(*object.String).Value
		})
	} else {
		sort.Slice(out, func(a, b int) bool { return sortCompare(out[a], out[b]) < 0 })
	}
	return &object.Array{Elements: out}
}

func builtinRepeat(args ...object.Object) object.Object {
	if len(args) != 2 {
		return newError("repeat expects 2 arguments (string, count)")
	}
	s, ok1 := args[0].(*object.String)
	n, ok2 := args[1].(*object.Integer)
	if !ok1 || !ok2 {
		return newError("repeat expects a string and an integer")
	}
	if n.Value < 0 {
		return newError("repeat: negative count")
	}
	return &object.String{Value: strings.Repeat(s.Value, int(n.Value))}
}

func builtinOrd(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("ord expects 1 argument")
	}
	s, ok := args[0].(*object.String)
	if !ok || len([]rune(s.Value)) == 0 {
		return newError("ord expects a non-empty string")
	}
	return makeInt(int64([]rune(s.Value)[0]))
}

func builtinChr(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("chr expects 1 argument")
	}
	n, ok := args[0].(*object.Integer)
	if !ok {
		return newError("chr expects an integer")
	}
	if n.Value < 0 || n.Value > 0x10FFFF || (n.Value >= 0xD800 && n.Value <= 0xDFFF) {
		return newError("chr: invalid code point %d", n.Value)
	}
	return &object.String{Value: string(rune(n.Value))}
}

// --- Maths -----------------------------------------------------------------

func numArg(name string, args []object.Object) (float64, object.Object) {
	if len(args) != 1 {
		return 0, newError("%s expects 1 argument", name)
	}
	switch a := args[0].(type) {
	case *object.Integer:
		return float64(a.Value), nil
	case *object.Float:
		return a.Value, nil
	default:
		return 0, newError("%s expects a number, got %s", name, args[0].Type())
	}
}

func builtinMathFn(name string, fn func(float64) float64) func(...object.Object) object.Object {
	return func(args ...object.Object) object.Object {
		v, err := numArg(name, args)
		if err != nil {
			return err
		}
		return &object.Float{Value: fn(v)}
	}
}

func builtinFloorCeilRound(name string, fn func(float64) float64) func(...object.Object) object.Object {
	return func(args ...object.Object) object.Object {
		v, err := numArg(name, args)
		if err != nil {
			return err
		}
		return makeInt(int64(fn(v)))
	}
}

func builtinPow(args ...object.Object) object.Object {
	if len(args) != 2 {
		return newError("pow expects 2 arguments")
	}
	a, e1 := numArg("pow", args[:1])
	if e1 != nil {
		return e1
	}
	b, e2 := numArg("pow", args[1:])
	if e2 != nil {
		return e2
	}
	return &object.Float{Value: math.Pow(a, b)}
}

func builtinRandom(args ...object.Object) object.Object {
	if len(args) != 0 {
		return newError("random expects no argument")
	}
	return &object.Float{Value: rand.Float64()}
}

func builtinRandomInt(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("random_int expects 1 argument")
	}
	n, ok := args[0].(*object.Integer)
	if !ok || n.Value <= 0 {
		return newError("random_int expects a positive integer")
	}
	return makeInt(rand.Int63n(n.Value))
}

// --- Temps, environnement, format ------------------------------------------

func builtinNow(args ...object.Object) object.Object {
	if len(args) != 0 {
		return newError("now expects no argument")
	}
	return makeInt(time.Now().Unix())
}

func builtinGetenv(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("getenv expects 1 argument")
	}
	name, ok := args[0].(*object.String)
	if !ok {
		return newError("getenv expects a string")
	}
	return &object.String{Value: os.Getenv(name.Value)}
}

// builtinExit vide d'abord la sortie bufferisée (sinon les derniers print,
// souvent un message d'erreur, seraient perdus), puis termine le processus.
func (i *Interpreter) builtinExit(args ...object.Object) object.Object {
	code := 0
	if len(args) == 1 {
		if n, ok := args[0].(*object.Integer); ok {
			code = int(n.Value)
		}
	}
	if i.ExitFunc != nil {
		i.ExitFunc(code) // ne revient pas
	}
	os.Stdout.WriteString(i.out.String())
	i.out.Reset()
	if i.BeforeExit != nil {
		i.BeforeExit()
	}
	os.Exit(code)
	return NULL
}

// builtinFormat remplace chaque "{}" du modèle par l'argument suivant.
func builtinFormat(args ...object.Object) object.Object {
	if len(args) == 0 {
		return newError("format expects at least a template string")
	}
	tmpl, ok := args[0].(*object.String)
	if !ok {
		return newError("format: first argument must be a string")
	}
	if holes := strings.Count(tmpl.Value, "{}"); holes != len(args)-1 {
		return newError("format: %d placeholder(s) {} but %d argument(s)", holes, len(args)-1)
	}
	var b strings.Builder
	rest := args[1:]
	s := tmpl.Value
	for {
		idx := strings.Index(s, "{}")
		if idx < 0 || len(rest) == 0 {
			b.WriteString(s)
			break
		}
		b.WriteString(s[:idx])
		b.WriteString(rest[0].Inspect())
		rest = rest[1:]
		s = s[idx+2:]
	}
	return &object.String{Value: b.String()}
}

// --- JSON ------------------------------------------------------------------

// floatFitsInt : la troncature de f tient dans un int64 (NaN et infinis exclus).
func floatFitsInt(f float64) bool {
	return f >= -9223372036854775808.0 && f < 9223372036854775808.0 // [-2^63, 2^63)
}

// jsonNumber : un entier JSON est lu exactement s'il tient dans un int64, sinon
// en float (jamais de valeur corrompue) ; un nombre à virgule ou exposant entier
// (2.0, 1e3) devient un int s'il tient, sinon il reste un float.
func jsonNumber(n json.Number) object.Object {
	s := string(n)
	if !strings.ContainsAny(s, ".eE") {
		if v, err := strconv.ParseInt(s, 10, 64); err == nil {
			return makeInt(v)
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil { // au-delà de float64 (1e400)
		return newError("json_parse: number %s is out of range", s)
	}
	if f == math.Trunc(f) && floatFitsInt(f) && strings.ContainsAny(s, ".eE") {
		return makeInt(int64(f))
	}
	return &object.Float{Value: f}
}

func jsonToObject(v any) object.Object {
	switch x := v.(type) {
	case nil:
		return NULL
	case bool:
		return boolToObj(x)
	case json.Number:
		return jsonNumber(x)
	case string:
		return &object.String{Value: x}
	case []any:
		elems := make([]object.Object, len(x))
		for i, e := range x {
			if elems[i] = jsonToObject(e); isError(elems[i]) {
				return elems[i]
			}
		}
		return &object.Array{Elements: elems}
	case map[string]any:
		m := object.NewMap()
		keys := make([]string, 0, len(x))
		for k := range x {
			keys = append(keys, k)
		}
		sort.Strings(keys) // ordre déterministe
		for _, k := range keys {
			v := jsonToObject(x[k])
			if isError(v) {
				return v
			}
			m.Put(k, v)
		}
		return m
	default:
		return NULL
	}
}

func builtinJSONParse(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("json_parse expects 1 argument")
	}
	s, ok := args[0].(*object.String)
	if !ok {
		return newError("json_parse expects a string")
	}
	// Validation (mêmes messages d'erreur qu'Unmarshal), puis lecture des
	// nombres en texte (json.Number) : pas d'arrondi par float64.
	if err := json.Unmarshal([]byte(s.Value), new(json.RawMessage)); err != nil {
		return newError("json_parse: %v", err)
	}
	dec := json.NewDecoder(strings.NewReader(s.Value))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		return newError("json_parse: %v", err)
	}
	return jsonToObject(v)
}

func objectToJSON(o object.Object) (any, error) {
	switch x := o.(type) {
	case *object.Integer:
		return x.Value, nil
	case *object.Float:
		return x.Value, nil
	case *object.String:
		return x.Value, nil
	case *object.Boolean:
		return x.Value, nil
	case *object.Null:
		return nil, nil
	case *object.Array:
		out := make([]any, len(x.Elements))
		for i, e := range x.Elements {
			v, err := objectToJSON(e)
			if err != nil {
				return nil, err
			}
			out[i] = v
		}
		return out, nil
	case *object.Map:
		out := map[string]any{}
		for _, k := range x.KeyOrder {
			v, err := objectToJSON(x.Pairs[k])
			if err != nil {
				return nil, err
			}
			out[k] = v
		}
		return out, nil
	case *object.Struct:
		out := map[string]any{}
		for _, f := range x.FieldNames {
			v, err := objectToJSON(x.Fields[f])
			if err != nil {
				return nil, err
			}
			out[f] = v
		}
		return out, nil
	default:
		return nil, fmt.Errorf("json_str: cannot serialize %s", o.Type())
	}
}

func builtinJSONStr(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("json_str expects 1 argument")
	}
	v, err := objectToJSON(args[0])
	if err != nil {
		return newError("%v", err)
	}
	data, err := json.Marshal(v)
	if err != nil {
		return newError("json_str: %v", err)
	}
	return &object.String{Value: string(data)}
}

// builtinJSONPretty : comme json_str, indenté de 2 espaces.
func builtinJSONPretty(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("json_pretty expects 1 argument")
	}
	v, err := objectToJSON(args[0])
	if err != nil {
		return newError("%v", err)
	}
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return newError("json_pretty: %v", err)
	}
	return &object.String{Value: string(data)}
}

func twoStrings(name, what string, args []object.Object) (string, string, *object.Error) {
	if len(args) != 2 {
		return "", "", newError("%s expects 2 arguments (%s)", name, what)
	}
	a, ok1 := args[0].(*object.String)
	b, ok2 := args[1].(*object.String)
	if !ok1 || !ok2 {
		return "", "", newError("%s expects two strings", name)
	}
	return a.Value, b.Value, nil
}

func builtinStartsWith(args ...object.Object) object.Object {
	s, p, e := twoStrings("starts_with", "string, prefix", args)
	if e != nil {
		return e
	}
	return boolToObj(strings.HasPrefix(s, p))
}

func builtinEndsWith(args ...object.Object) object.Object {
	s, p, e := twoStrings("ends_with", "string, suffix", args)
	if e != nil {
		return e
	}
	return boolToObj(strings.HasSuffix(s, p))
}

// builtinMatches : comme match, mais la chaîne d'abord (s.matches(motif)).
func builtinMatches(args ...object.Object) object.Object {
	s, pat, e := twoStrings("matches", "string, pattern", args)
	if e != nil {
		return e
	}
	re, err := regexp.Compile(pat)
	if err != nil {
		return newError("matches: invalid pattern: %v", err)
	}
	return boolToObj(re.MatchString(s))
}

func builtinIsDir(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("is_dir expects 1 argument")
	}
	path, ok := args[0].(*object.String)
	if !ok {
		return newError("is_dir expects a string")
	}
	st, err := os.Stat(path.Value)
	return boolToObj(err == nil && st.IsDir())
}

// --- Réflexion & erreurs ----------------------------------------------------

// builtinTypeOf renvoie le nom du type dynamique d'une valeur :
// int, float, string, bool, array, map, struct, func, null.
func builtinTypeOf(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("type_of expects 1 argument")
	}
	v := args[0]
	if r, ok := v.(*object.Reference); ok {
		v = r.Deref()
	}
	name := "null"
	switch v.(type) {
	case *object.Integer:
		name = "int"
	case *object.Float:
		name = "float"
	case *object.String:
		name = "string"
	case *object.Boolean:
		name = "bool"
	case *object.Array:
		name = "array"
	case *object.Map:
		name = "map"
	case *object.Struct:
		name = "struct"
	case *object.Function, *object.Builtin, *object.CompiledFunction, *object.Closure,
		*object.NativeFunction:
		name = "func"
	case *sched.Chan:
		name = "chan"
	}
	return &object.String{Value: name}
}

// StripLine retire le préfixe « line N: » d'un message d'erreur : la variable
// d'un catch reçoit le message seul (le préfixe sert à l'erreur non rattrapée).
func StripLine(msg string) string {
	if !strings.HasPrefix(msg, "line ") {
		return msg
	}
	k := 5
	for k < len(msg) && msg[k] >= '0' && msg[k] <= '9' {
		k++
	}
	if k > 5 && strings.HasPrefix(msg[k:], ": ") {
		return msg[k+2:]
	}
	return msg
}

// --- concurrence (voir le paquet sched) ---------------------------------------

func init() {
	// Ligne courante et pile d'appels sont propres à chaque tâche.
	sched.Register(sched.Hook{
		Save: func() any { return [2]any{curLine, callStack} },
		Restore: func(v any) {
			st := v.([2]any)
			curLine, callStack = st[0].(int), st[1].([]callFrame)
		},
		Init: func() { callStack = nil },
	})
}

// schedErr convertit une erreur de l'ordonnanceur en erreur Zix.
func schedErr(err error) object.Object { return newError("%s", err.Error()) }

// CallValue appelle une valeur fonction (spawn) ; Caller (VM, runtime Go)
// prend en charge les fonctions que l'interpréteur ne connaît pas.
func (i *Interpreter) CallValue(fn object.Object, args []object.Object) object.Object {
	if f, ok := fn.(*object.Function); ok {
		if len(args) != len(f.Parameters) {
			return newError("spawn: function expects %d argument(s), got %d", len(f.Parameters), len(args))
		}
		local := object.NewEnclosed(f.Env)
		for k, p := range f.Parameters {
			local.Set(p, args[k])
		}
		res := i.execScope(f.Body.Statements, local)
		if rv, ok := res.(*object.ReturnValue); ok {
			return rv.Value
		}
		return res
	}
	if b, ok := fn.(*object.Builtin); ok {
		return b.Fn(args...)
	}
	if i.Caller != nil {
		return i.Caller(fn, args)
	}
	return newError("spawn expects a function")
}

// spawn(f, args...) : lance f(args...) dans une nouvelle tâche.
func (i *Interpreter) builtinSpawn(args ...object.Object) object.Object {
	if InParallel() {
		return newError("spawn is not allowed in a parallel function")
	}
	if len(args) < 1 {
		return newError("spawn expects a function")
	}
	fn, rest := args[0], append([]object.Object(nil), args[1:]...)
	want := -1
	switch f := fn.(type) {
	case *object.Function:
		want = len(f.Parameters)
	case *object.Closure:
		want = f.Fn.NumParams
	case *object.CompiledFunction:
		want = f.NumParams
	case *object.NativeFunction:
		want = len(f.Params)
	default:
		return newError("spawn expects a function")
	}
	if want != len(rest) {
		return newError("spawn: function expects %d argument(s), got %d", want, len(rest))
	}
	sched.Spawn(func() error {
		if e, ok := i.CallValue(fn, rest).(*object.Error); ok {
			return sched.Failure{Msg: StripLine(e.Message)}
		}
		return nil
	})
	return NULL
}

// select(canaux) : [indice, valeur] du premier canal qui donne une valeur.
func builtinSelect(args ...object.Object) object.Object {
	if InParallel() {
		return newError("select is not allowed in a parallel function")
	}
	if len(args) != 1 {
		return newError("select expects 1 argument(s), got %d", len(args))
	}
	arr, ok := args[0].(*object.Array)
	if !ok {
		return newError("select expects an array of channels")
	}
	chans := make([]*sched.Chan, len(arr.Elements))
	for k, e := range arr.Elements {
		c, ok := e.(*sched.Chan)
		if !ok {
			return newError("select expects an array of channels")
		}
		chans[k] = c
	}
	idx, v, err := sched.Select(chans)
	if err != nil {
		return schedErr(err)
	}
	if v == nil {
		v = NULL
	}
	return &object.Array{Elements: []object.Object{makeInt(int64(idx)), v}}
}

// channel([capacité [, type]]) ; channel[T](n) s'écrit channel(n, "T").
func builtinChannel(args ...object.Object) object.Object {
	if len(args) > 2 {
		return newError("channel expects 0 to 2 arguments (capacity, type)")
	}
	elem := ""
	if len(args) == 2 {
		t, ok := args[1].(*object.String)
		if !ok {
			return newError("channel type must be a string")
		}
		elem = t.Value
		args = args[:1]
	}
	capacity := 0
	if len(args) == 1 {
		n, ok := args[0].(*object.Integer)
		if !ok || n.Value < 0 {
			return newError("channel capacity must be a non-negative integer")
		}
		capacity = int(n.Value)
	}
	c := sched.NewChan(capacity)
	c.Elem = elem
	return c
}

func chanArg(name string, args []object.Object, n int) (*sched.Chan, object.Object) {
	if len(args) != n {
		return nil, newError("%s expects %d argument(s), got %d", name, n, len(args))
	}
	c, ok := args[0].(*sched.Chan)
	if !ok {
		return nil, newError("%s expects a channel", name)
	}
	return c, nil
}

func builtinSend(args ...object.Object) object.Object {
	if InParallel() {
		return newError("send is not allowed in a parallel function")
	}
	c, err := chanArg("send", args, 2)
	if err != nil {
		return err
	}
	if c.Elem != "" {
		want := c.Elem
		if strings.HasPrefix(want, "chan[") {
			want = "chan"
		}
		if t := builtinTypeName(args[1]).(*object.String).Value; t != want {
			return newError("send: channel of %s, got %s", c.Elem, t)
		}
	}
	if e := sched.Send(c, args[1]); e != nil {
		return schedErr(e)
	}
	return NULL
}

func builtinRecv(args ...object.Object) object.Object {
	if InParallel() {
		return newError("recv is not allowed in a parallel function")
	}
	c, err := chanArg("recv", args, 1)
	if err != nil {
		return err
	}
	v, e := sched.Recv(c)
	if e != nil {
		return schedErr(e)
	}
	if v == nil {
		return NULL
	}
	return v
}

func builtinClose(args ...object.Object) object.Object {
	if InParallel() {
		return newError("close is not allowed in a parallel function")
	}
	c, err := chanArg("close", args, 1)
	if err != nil {
		return err
	}
	if e := sched.Close(c); e != nil {
		return schedErr(e)
	}
	return NULL
}

func builtinYield(args ...object.Object) object.Object {
	if InParallel() {
		return newError("yield is not allowed in a parallel function")
	}
	if len(args) != 0 {
		return newError("yield expects 0 argument(s), got %d", len(args))
	}
	if e := sched.Yield(); e != nil {
		return schedErr(e)
	}
	return NULL
}

// --- parallélisme -----------------------------------------------------------

// parallelDepth > 0 : des fonctions s'exécutent dans parallel_map. print,
// spawn et les canaux y sont interdits, la pile d'appels n'y est pas suivie.
var parallelDepth atomic.Int32

// InParallel : sommes-nous dans une fonction de parallel_map ?
func InParallel() bool { return parallelDepth.Load() > 0 }

// paramCount : nombre de paramètres d'une valeur fonction (-1 : builtin,
// -2 : pas une fonction).
func paramCount(fn object.Object) int {
	switch f := fn.(type) {
	case *object.Function:
		return len(f.Parameters)
	case *object.Closure:
		return f.Fn.NumParams
	case *object.CompiledFunction:
		return f.NumParams
	case *object.NativeFunction:
		return len(f.Params)
	case *object.Builtin:
		return -1
	}
	return -2
}

// IsData : la valeur peut sortir d'une fonction parallèle (ni fonction ni canal).
func IsData(o object.Object) bool {
	switch v := o.(type) {
	case *object.Array:
		for _, e := range v.Elements {
			if !IsData(e) {
				return false
			}
		}
	case *object.Map:
		for _, k := range v.KeyOrder {
			if !IsData(v.Pairs[k]) {
				return false
			}
		}
	case *object.Struct:
		for _, f := range v.FieldNames {
			if !IsData(v.Fields[f]) {
				return false
			}
		}
	case *object.Function, *object.Closure, *object.CompiledFunction, *object.NativeFunction,
		*object.Builtin, *sched.Chan:
		return false
	}
	return true
}

// parallel_map(tableau, f) : [f(x) pour x dans tableau], calculé sur plusieurs
// cœurs. f doit être pure (ni print, ni spawn, ni canaux) ; résultat dans
// l'ordre ; en cas d'erreurs, celle du plus petit indice.
func (i *Interpreter) builtinParallelMap(args ...object.Object) object.Object {
	if len(args) != 2 {
		return newError("parallel_map expects 2 argument(s), got %d", len(args))
	}
	arr, ok := args[0].(*object.Array)
	if !ok {
		return newError("parallel_map expects an array")
	}
	fn := args[1]
	if pc := paramCount(fn); pc != 1 && pc != -1 {
		return newError("parallel_map expects a function with 1 parameter")
	}
	items := append([]object.Object(nil), arr.Elements...)
	n := len(items)
	results := make([]object.Object, n)
	errs := make([]string, n)
	failed := make([]bool, n)
	run := func(call func(object.Object, []object.Object) object.Object, k int) {
		r := call(fn, []object.Object{items[k]})
		if e, ok := r.(*object.Error); ok {
			failed[k], errs[k] = true, StripLine(e.Message)
		} else if !IsData(r) {
			failed[k], errs[k] = true, "a parallel function must return data"
		} else {
			results[k] = r
		}
	}
	savedLine := 0
	if !InParallel() {
		savedLine = curLine
	}
	workers := runtime.NumCPU()
	if workers > n {
		workers = n
	}
	nested := InParallel()
	parallelDepth.Add(1)
	object.Parallel.Add(1)
	if workers <= 1 || nested { // en séquence (même résultat)
		call := i.CallValue
		if i.ParallelCaller != nil {
			call = i.ParallelCaller()
		}
		for k := 0; k < n; k++ {
			if run(call, k); failed[k] {
				break
			}
		}
	} else {
		var next atomic.Int64
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			var call func(object.Object, []object.Object) object.Object
			if i.ParallelCaller != nil {
				call = i.ParallelCaller()
			} else {
				call = i.worker().CallValue
			}
			wg.Add(1)
			go func() {
				defer wg.Done()
				for {
					k := int(next.Add(1) - 1)
					if k >= n {
						return
					}
					run(call, k)
				}
			}()
		}
		wg.Wait()
	}
	object.Parallel.Add(-1)
	parallelDepth.Add(-1)
	if !nested {
		curLine = savedLine
	}
	for k := 0; k < n; k++ {
		if failed[k] {
			return newError("parallel_map: %s", errs[k])
		}
	}
	return &object.Array{Elements: results}
}

// clone(v) : copie profonde (tableaux, maps, structs) ; les chaînes sont
// immuables, les fonctions et canaux sont partagés.
func builtinClone(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("clone expects 1 argument(s), got %d", len(args))
	}
	return CloneValue(args[0])
}

// CloneValue copie profondément v.
func CloneValue(v object.Object) object.Object {
	switch x := v.(type) {
	case *object.Reference:
		return CloneValue(x.Deref())
	case *object.Pointer:
		return CloneValue(*x.Elem)
	case *object.Array:
		out := make([]object.Object, len(x.Elements))
		for k, e := range x.Elements {
			out[k] = CloneValue(e)
		}
		return &object.Array{Elements: out}
	case *object.Map:
		m := &object.Map{KeyOrder: append([]string(nil), x.KeyOrder...), Pairs: make(map[string]object.Object, len(x.Pairs))}
		for k, e := range x.Pairs {
			m.Pairs[k] = CloneValue(e)
		}
		return m
	case *object.Struct:
		s := &object.Struct{TypeName: x.TypeName, FieldNames: x.FieldNames, Fields: make(map[string]object.Object, len(x.Fields))}
		for k, e := range x.Fields {
			s.Fields[k] = CloneValue(e)
		}
		return s
	}
	return v
}

// builtinTypeName : nom du struct d'une valeur structure, sinon comme type_of
// (sert à choisir la méthode d'un type).
func builtinTypeName(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("type_name expects 1 argument")
	}
	v := args[0]
	if r, ok := v.(*object.Reference); ok {
		v = r.Deref()
	}
	if s, ok := v.(*object.Struct); ok {
		return &object.String{Value: s.TypeName}
	}
	return builtinTypeOf(v)
}

// builtinRaise lève une erreur d'exécution (rattrapable par try/catch).
func builtinRaise(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("raise expects 1 argument (message)")
	}
	return newError("%s", args[0].Inspect())
}

// --- Commandes, dates ---------------------------------------------------------

// builtinExec lance une commande shell et renvoie sa sortie standard.
func builtinExec(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("exec expects 1 argument (command)")
	}
	cmd, ok := args[0].(*object.String)
	if !ok {
		return newError("exec expects a string")
	}
	out, err := exec.Command("sh", "-c", cmd.Value).Output()
	if err != nil {
		return newError("exec: %v", err)
	}
	return &object.String{Value: string(out)}
}

// builtinDate formate un horodatage Unix : "AAAA-MM-JJ HH:MM:SS" (UTC).
func builtinDate(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("date expects 1 argument (timestamp)")
	}
	ts, ok := args[0].(*object.Integer)
	if !ok {
		return newError("date expects an integer")
	}
	return &object.String{Value: time.Unix(ts.Value, 0).UTC().Format("2006-01-02 15:04:05")}
}

func builtinSleep(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("sleep expects 1 argument (milliseconds)")
	}
	ms, ok := args[0].(*object.Integer)
	if !ok {
		return newError("sleep expects an integer")
	}
	time.Sleep(time.Duration(ms.Value) * time.Millisecond)
	return NULL
}

// builtinDateFormat formate un horodatage Unix (UTC) avec un sous-ensemble de
// strftime : %Y %m %d %H %M %S %% ; tout autre caractère est recopié tel quel.
func builtinDateFormat(args ...object.Object) object.Object {
	if len(args) != 2 {
		return newError("date_format expects 2 arguments (timestamp, format)")
	}
	ts, ok1 := args[0].(*object.Integer)
	f, ok2 := args[1].(*object.String)
	if !ok1 || !ok2 {
		return newError("date_format expects an integer and a string")
	}
	t := time.Unix(ts.Value, 0).UTC()
	var b strings.Builder
	s := f.Value
	for k := 0; k < len(s); k++ {
		if s[k] != '%' || k+1 >= len(s) {
			b.WriteByte(s[k])
			continue
		}
		k++
		switch s[k] {
		case 'Y':
			fmt.Fprintf(&b, "%04d", t.Year())
		case 'm':
			fmt.Fprintf(&b, "%02d", int(t.Month()))
		case 'd':
			fmt.Fprintf(&b, "%02d", t.Day())
		case 'H':
			fmt.Fprintf(&b, "%02d", t.Hour())
		case 'M':
			fmt.Fprintf(&b, "%02d", t.Minute())
		case 'S':
			fmt.Fprintf(&b, "%02d", t.Second())
		case '%':
			b.WriteByte('%')
		default: // directive inconnue : recopiée telle quelle
			b.WriteByte('%')
			b.WriteByte(s[k])
		}
	}
	return &object.String{Value: b.String()}
}

// builtinParseFlags analyse des options de ligne de commande :
// --nom=valeur -> "nom": "valeur", --nom -> "nom": true, le reste dans "_".
func builtinParseFlags(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("parse_flags expects 1 argument (array)")
	}
	arr, ok := args[0].(*object.Array)
	if !ok {
		return newError("parse_flags expects an array of strings")
	}
	m := object.NewMap()
	m.Put("_", NULL) // "_" en premier
	var rest []object.Object
	for _, e := range arr.Elements {
		s, ok := e.(*object.String)
		if !ok {
			return newError("parse_flags expects an array of strings")
		}
		if len(s.Value) > 2 && strings.HasPrefix(s.Value, "--") {
			if name, val, found := strings.Cut(s.Value[2:], "="); found {
				m.Put(name, &object.String{Value: val})
			} else {
				m.Put(name, TRUE)
			}
			continue
		}
		rest = append(rest, s)
	}
	m.Put("_", &object.Array{Elements: rest})
	return m
}

// --- Chemins ------------------------------------------------------------------

func builtinPathJoin(args ...object.Object) object.Object {
	if len(args) != 2 {
		return newError("path_join expects 2 arguments")
	}
	a, ok1 := args[0].(*object.String)
	b, ok2 := args[1].(*object.String)
	if !ok1 || !ok2 {
		return newError("path_join expects two strings")
	}
	return &object.String{Value: filepath.Join(a.Value, b.Value)}
}

func builtinPathFn(name string, fn func(string) string) func(...object.Object) object.Object {
	return func(args ...object.Object) object.Object {
		if len(args) != 1 {
			return newError("%s expects 1 argument", name)
		}
		p, ok := args[0].(*object.String)
		if !ok {
			return newError("%s expects a string", name)
		}
		return &object.String{Value: fn(p.Value)}
	}
}

// --- Système de fichiers ----------------------------------------------------

func builtinMkdir(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("mkdir expects 1 argument (path)")
	}
	path, ok := args[0].(*object.String)
	if !ok {
		return newError("mkdir expects a string")
	}
	if err := os.MkdirAll(path.Value, 0o755); err != nil {
		return newError("mkdir: %v", err)
	}
	return NULL
}

func builtinRemove(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("remove expects 1 argument (path)")
	}
	path, ok := args[0].(*object.String)
	if !ok {
		return newError("remove expects a string")
	}
	if err := os.RemoveAll(path.Value); err != nil {
		return newError("remove: %v", err)
	}
	return NULL
}

func builtinExists(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("exists expects 1 argument")
	}
	path, ok := args[0].(*object.String)
	if !ok {
		return newError("exists expects a string")
	}
	_, err := os.Stat(path.Value)
	return boolToObj(err == nil)
}

func builtinListDir(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("list_dir expects 1 argument")
	}
	path, ok := args[0].(*object.String)
	if !ok {
		return newError("list_dir expects a string")
	}
	entries, err := os.ReadDir(path.Value)
	if err != nil {
		return newError("list_dir: %v", err)
	}
	elems := make([]object.Object, len(entries))
	for i, e := range entries {
		elems[i] = &object.String{Value: e.Name()}
	}
	return &object.Array{Elements: elems}
}

// --- Expressions régulières -------------------------------------------------

func builtinMatch(args ...object.Object) object.Object {
	if len(args) != 2 {
		return newError("match expects 2 arguments (pattern, string)")
	}
	pat, ok1 := args[0].(*object.String)
	s, ok2 := args[1].(*object.String)
	if !ok1 || !ok2 {
		return newError("match expects two strings")
	}
	re, err := regexp.Compile(pat.Value)
	if err != nil {
		return newError("match: invalid pattern: %v", err)
	}
	return boolToObj(re.MatchString(s.Value))
}

func builtinFindAll(args ...object.Object) object.Object {
	if len(args) != 2 {
		return newError("find_all expects 2 arguments (pattern, string)")
	}
	pat, ok1 := args[0].(*object.String)
	s, ok2 := args[1].(*object.String)
	if !ok1 || !ok2 {
		return newError("find_all expects two strings")
	}
	re, err := regexp.Compile(pat.Value)
	if err != nil {
		return newError("find_all: invalid pattern: %v", err)
	}
	found := re.FindAllString(s.Value, -1)
	elems := make([]object.Object, len(found))
	for i, m := range found {
		elems[i] = &object.String{Value: m}
	}
	return &object.Array{Elements: elems}
}

// --- Réseau -----------------------------------------------------------------

func builtinHTTPGet(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("http_get expects 1 argument (url)")
	}
	url, ok := args[0].(*object.String)
	if !ok {
		return newError("http_get expects a string")
	}
	client := &http.Client{Timeout: 30 * time.Second}
	resp, err := client.Get(url.Value)
	if err != nil {
		return newError("http_get: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return newError("http_get: %v", err)
	}
	return &object.String{Value: string(body)}
}

// --- Fichiers -------------------------------------------------------------

func builtinReadFile(args ...object.Object) object.Object {
	if len(args) != 1 {
		return newError("read_file expects 1 argument (path)")
	}
	path, ok := args[0].(*object.String)
	if !ok {
		return newError("read_file: path must be a string, got %s", args[0].Type())
	}
	data, err := os.ReadFile(path.Value)
	if err != nil {
		return newError("read_file: %v", err)
	}
	return &object.String{Value: string(data)}
}

// builtinPush renvoie un NOUVEAU tableau avec l'élément ajouté à la fin
// (le tableau d'origine n'est pas modifié).
func builtinPush(args ...object.Object) object.Object {
	if len(args) != 2 {
		return newError("push expects 2 arguments, got %d", len(args))
	}
	arr, ok := args[0].(*object.Array)
	if !ok {
		return newError("push expects an array as first argument, got %s", args[0].Type())
	}
	return arr.Append(args[1])
}

// Run évalue un programme complet dans un environnement neuf.
func (i *Interpreter) Run(prog *ast.Program) object.Object {
	object.TrackDrops = i.TraceDrops // n'active le suivi d'ordre que si nécessaire
	env := object.NewEnvironment()
	result := i.execScope(prog.Statements, env)
	if err, ok := result.(*object.Error); ok {
		return err
	}
	return result
}

// execScope exécute une suite d'instructions dans env, puis libère (drop) les
// valeurs encore possédées à la sortie de la portée. Les drops ont lieu aussi
// sur un return anticipé, comme en Rust.
func (i *Interpreter) execScope(stmts []ast.Statement, env *object.Environment) object.Object {
	var result object.Object = NULL
	for _, s := range stmts {
		result = i.eval(s, env)
		switch result.(type) {
		case *object.Error:
			return result // on abandonne sans drops (programme en erreur)
		case *object.ReturnValue, *object.Break, *object.Continue:
			i.dropScope(env)
			return result // remonte vers la fonction / la boucle englobante
		}
	}
	i.dropScope(env)
	return result
}

// acquireEnv fournit un Environment recyclé (ou neuf) pour un appel sûr.
func (i *Interpreter) acquireEnv(outer *object.Environment) *object.Environment {
	if n := len(i.envPool); n > 0 {
		e := i.envPool[n-1]
		i.envPool = i.envPool[:n-1]
		e.Reset(outer)
		return e
	}
	return object.NewEnclosed(outer)
}

// releaseEnv rend un Environment au pool après l'appel.
func (i *Interpreter) releaseEnv(e *object.Environment) {
	i.envPool = append(i.envPool, e)
}

// canPool détermine si la portée d'appel d'une fonction peut être recyclée : il
// ne doit exister ni closure (fonction imbriquée) ni emprunt (ref) qui
// capturerait l'environnement.
func canPool(stmts []ast.Statement) bool {
	ok := true
	var we func(ast.Expression)
	var ws func([]ast.Statement)
	we = func(e ast.Expression) {
		if !ok || e == nil {
			return
		}
		switch n := e.(type) {
		case *ast.BorrowExpression, *ast.FunctionLiteral:
			ok = false // emprunt ou closure : la portée peut s'échapper
		case *ast.InfixExpression:
			we(n.Left)
			we(n.Right)
		case *ast.PrefixExpression:
			we(n.Right)
		case *ast.IndexExpression:
			we(n.Left)
			we(n.Index)
		case *ast.FieldAccess:
			we(n.Target)
		case *ast.ArrayLiteral:
			for _, el := range n.Elements {
				we(el)
			}
		case *ast.StructLiteral:
			for _, f := range n.Fields {
				we(f.Value)
			}
		case *ast.CallExpression:
			for _, a := range n.Arguments {
				we(a)
			}
		}
	}
	ws = func(list []ast.Statement) {
		for _, s := range list {
			if !ok {
				return
			}
			switch n := s.(type) {
			case *ast.FunctionDeclaration:
				ok = false
			case *ast.VariableDeclaration:
				we(n.Value)
			case *ast.AssignStatement:
				we(n.Value)
			case *ast.FieldAssignStatement:
				we(n.Target)
				we(n.Value)
			case *ast.IndexAssignStatement:
				we(n.Target)
				we(n.Index)
				we(n.Value)
			case *ast.ReturnStatement:
				we(n.Value)
			case *ast.ExpressionStatement:
				we(n.Expression)
			case *ast.IfStatement:
				we(n.Condition)
				ws(n.Consequence.Statements)
				if n.Alternative != nil {
					ws(n.Alternative.Statements)
				}
			case *ast.WhileStatement:
				we(n.Condition)
				ws(n.Body.Statements)
			case *ast.ForStatement:
				we(n.Iterable)
				ws(n.Body.Statements)
			case *ast.SwitchStatement:
				we(n.Subject)
				for _, c := range n.Cases {
					for _, v := range c.Values {
						we(v)
					}
					ws(c.Body.Statements)
				}
			case *ast.TryStatement:
				ws(n.Body.Statements)
				ws(n.Handler.Statements)
			case *ast.BreakStatement, *ast.ContinueStatement, *ast.StructDeclaration,
				*ast.EnumDeclaration, *ast.ImportStatement:
				// sans effet sur la capture de portée
			default:
				ok = false // instruction inconnue : on ne prend pas de risque
			}
		}
	}
	ws(stmts)
	return ok
}

// declaresVars indique si un bloc déclare des variables à son niveau. Si non, on
// peut l'exécuter dans la portée parente sans allouer de portée fille (chemin
// chaud des `if`/`while` qui ne déclarent rien).
func declaresVars(stmts []ast.Statement) bool {
	for _, s := range stmts {
		switch s.(type) {
		case *ast.VariableDeclaration, *ast.StructDeclaration,
			*ast.EnumDeclaration, *ast.FunctionDeclaration:
			return true
		}
	}
	return false
}

// runBody exécute le corps d'un if/while : portée fille seulement si le bloc
// déclare des variables ; sinon exécution directe (zéro allocation).
// blockDeclares : declaresVars mémoïsé sur le bloc.
func blockDeclares(b *ast.BlockStatement) bool {
	if b.Decl == 0 {
		if object.Parallel.Load() > 0 { // pas de mémo partagé entre fils
			return declaresVars(b.Statements)
		}
		b.Decl = 2
		if declaresVars(b.Statements) {
			b.Decl = 1
		}
	}
	return b.Decl == 1
}

func (i *Interpreter) runBody(block *ast.BlockStatement, env *object.Environment) object.Object {
	stmts := block.Statements
	if blockDeclares(block) {
		return i.execScope(stmts, object.NewEnclosed(env))
	}
	var result object.Object = NULL
	for _, s := range stmts {
		result = i.eval(s, env)
		switch result.(type) {
		case *object.ReturnValue, *object.Error, *object.Break, *object.Continue:
			return result
		}
	}
	return result
}

// dropScope libère les valeurs possédées de env, en ordre inverse de déclaration.
// Une variable déplacée (son propriétaire est ailleurs) n'est pas libérée ici.
func (i *Interpreter) dropScope(env *object.Environment) {
	if !i.TraceDrops {
		return
	}
	order := env.DeclOrder()
	for k := len(order) - 1; k >= 0; k-- {
		name := order[k]
		if env.IsMoved(name) {
			continue
		}
		v, ok := env.LocalGet(name)
		if !ok || !isDroppable(v) {
			continue
		}
		i.out.WriteString(fmt.Sprintf("[drop] %s = %s\n", name, v.Inspect()))
	}
}

// isDroppable : seules les valeurs possédant une ressource (types Move) sont
// libérées. Les int/bool (Copy), fonctions et références ne le sont pas.
func isDroppable(o object.Object) bool {
	switch o.(type) {
	case *object.String, *object.Array:
		return true
	}
	return false
}

// markMovedIfIdent marque la variable source comme déplacée lorsqu'une valeur
// Move lui est prise (liaison, affectation, retour, élément de tableau, argument
// d'une fonction utilisateur). Cela évite de la libérer deux fois.
func (i *Interpreter) markMovedIfIdent(e ast.Expression, env *object.Environment) {
	if !object.TrackDrops {
		return // le suivi des déplacements ne sert qu'au traçage des drops
	}
	id, ok := e.(*ast.Identifier)
	if !ok {
		return
	}
	if v, ok := env.Get(id.Name); ok && isDroppable(v) {
		env.MarkMoved(id.Name)
	}
}

func (i *Interpreter) eval(node ast.Node, env *object.Environment) object.Object {
	// La ligne courante (curLine, pour situer les erreurs) est notée dans les
	// seuls cas qui portent une ligne : pas de coût sur les autres nœuds.
	switch n := node.(type) {

	// Instructions
	case *ast.VariableDeclaration:
		setLine(n.Line)
		val := i.eval(n.Value, env)
		if isError(val) {
			return val
		}
		env.Set(n.Name, val)
		i.markMovedIfIdent(n.Value, env) // la source perd la propriété si Move
		return NULL
	case *ast.AssignStatement:
		setLine(n.Line)
		val := i.eval(n.Value, env)
		if isError(val) {
			return val
		}
		i.markMovedIfIdent(n.Value, env)
		if !i.TraceDrops { // chemin rapide : une seule recherche (avec cache)
			slot := env.SlotCached(n.Name, &n.Cache)
			if slot == nil {
				return newError("undefined variable: %s", n.Name)
			}
			if ref, ok := (*slot).(*object.Reference); ok {
				if !ref.Mutable {
					return newError("write through a non-mutable reference: %s", n.Name)
				}
				ref.Store(val)
				return NULL
			}
			*slot = val
			return NULL
		}
		// Si la cible est une référence, on écrit À TRAVERS elle (write-through).
		if raw, ok := env.Get(n.Name); ok {
			if ref, ok := raw.(*object.Reference); ok {
				if !ref.Mutable {
					return newError("write through a non-mutable reference: %s", n.Name)
				}
				ref.Store(val)
				return NULL
			}
		}
		if !env.Assign(n.Name, val) {
			return newError("undefined variable: %s", n.Name)
		}
		return NULL
	case *ast.ReturnStatement:
		if n.Value == nil {
			i.retVal.Value = NULL
			return i.retVal
		}
		val := i.eval(n.Value, env)
		if isError(val) {
			return val
		}
		i.markMovedIfIdent(n.Value, env) // la valeur quitte la fonction (move)
		i.retVal.Value = val
		return i.retVal
	case *ast.ExpressionStatement:
		return i.eval(n.Expression, env)
	case *ast.BreakStatement:
		return BREAK
	case *ast.ContinueStatement:
		return CONTINUE
	case *ast.BlockStatement:
		return i.evalBlock(n, env)
	case *ast.FunctionDeclaration:
		names := make([]string, len(n.Parameters))
		for i, p := range n.Parameters {
			names[i] = p.Name
		}
		env.Set(n.Name, &object.Function{
			Parameters: names, Body: n.Body, Env: env,
			Poolable: canPool(n.Body.Statements),
		})
		return NULL
	case *ast.IfStatement:
		return i.evalIf(n, env)
	case *ast.WhileStatement:
		setLine(n.Line)
		return i.evalWhile(n, env)
	case *ast.ForStatement:
		setLine(n.Line)
		return i.evalFor(n, env)
	case *ast.TryStatement:
		res := i.execScope(n.Body.Statements, object.NewEnclosed(env))
		if err, ok := res.(*object.Error); ok {
			child := object.NewEnclosed(env)
			if n.ErrVar != "" {
				child.Set(n.ErrVar, &object.String{Value: StripLine(err.Message)})
			}
			return i.execScope(n.Handler.Statements, child)
		}
		return res // propage return/break/continue éventuels
	case *ast.SwitchStatement:
		return i.evalSwitch(n, env)
	case *ast.ImportStatement:
		return NULL // résolu au chargement (loader)
	case *ast.StructDeclaration:
		i.structs[n.Name] = n.Fields
		return NULL
	case *ast.EnumDeclaration:
		members := map[string]bool{}
		for _, m := range n.Members {
			members[m] = true
		}
		i.enums[n.Name] = members
		return NULL
	case *ast.FieldAssignStatement:
		setLine(n.Line)
		return i.evalFieldAssign(n, env)
	case *ast.IndexAssignStatement:
		setLine(n.Line)
		return i.evalIndexAssign(n, env)

	// Expressions
	case *ast.IntegerLiteral:
		if n.Cached != nil {
			return n.Cached.(object.Object)
		}
		v := makeInt(n.Value)
		if object.Parallel.Load() > 0 {
			return v
		}
		n.Cached = v // un littéral est constant : on le boxe une seule fois
		return v
	case *ast.FloatLiteral:
		if n.Cached != nil {
			return n.Cached.(object.Object)
		}
		v := &object.Float{Value: n.Value}
		if object.Parallel.Load() == 0 { // pas de cache partagé entre fils
			n.Cached = v
		}
		return v
	case *ast.StringLiteral:
		if n.Cached != nil {
			return n.Cached.(object.Object)
		}
		v := &object.String{Value: n.Value}
		if object.Parallel.Load() == 0 { // pas de cache partagé entre fils
			n.Cached = v
		}
		return v
	case *ast.BooleanLiteral:
		return boolToObj(n.Value)
	case *ast.NullLiteral:
		return NULL
	case *ast.Identifier:
		return i.evalIdentifier(n, env)
	case *ast.FunctionLiteral:
		names := make([]string, len(n.Parameters))
		for k, p := range n.Parameters {
			names[k] = p.Name
		}
		return &object.Function{
			Parameters: names, Body: n.Body, Env: env,
			Poolable: canPool(n.Body.Statements),
		}
	case *ast.BorrowExpression:
		v, ok := env.Get(n.Name)
		if !ok {
			return newError("emprunt d'une undefined variable: %s", n.Name)
		}
		// Ré-emprunt : la variable contient déjà un emprunt (paramètre ref
		// transmis plus loin) -> on transmet cet emprunt, comme la VM.
		if r, ok := v.(*object.Reference); ok {
			return r
		}
		return &object.Reference{Env: env, Name: n.Name, Mutable: n.Mutable}
	case *ast.ArrayLiteral:
		elems, err := i.evalExpressions(n.Elements, env)
		if err != nil {
			return err
		}
		for _, el := range n.Elements {
			i.markMovedIfIdent(el, env) // chaque élément est déplacé dans le tableau
		}
		return &object.Array{Elements: elems}
	case *ast.PrefixExpression:
		right := i.eval(n.Right, env)
		if isError(right) {
			return right
		}
		return i.evalPrefix(n.Operator, right)
	case *ast.InfixExpression:
		if n.Operator == "&&" || n.Operator == "||" {
			return i.evalLogical(n, env) // court-circuit
		}
		left := i.eval(n.Left, env)
		if isError(left) {
			return left
		}
		right := i.eval(n.Right, env)
		if isError(right) {
			return right
		}
		return i.evalInfix(n.Operator, left, right)
	case *ast.IndexExpression:
		setLine(n.Line)
		left := i.eval(n.Left, env)
		if isError(left) {
			return left
		}
		index := i.eval(n.Index, env)
		if isError(index) {
			return index
		}
		return evalIndex(left, index)
	case *ast.StructLiteral:
		return i.evalStructLiteral(n, env)
	case *ast.FieldAccess:
		// Cas énum : `Nom.MEMBRE` → la chaîne "MEMBRE".
		if id, ok := n.Target.(*ast.Identifier); ok {
			if members, ok := i.enums[id.Name]; ok {
				if !members[n.Field] {
					return newError("unknown member: %s.%s", id.Name, n.Field)
				}
				return &object.String{Value: n.Field}
			}
		}
		target := i.eval(n.Target, env)
		if isError(target) {
			return target
		}
		s, ok := target.(*object.Struct)
		if !ok {
			return newError("field access '.%s' on %s (struct expected)", n.Field, target.Type())
		}
		v, ok := s.Fields[n.Field]
		if !ok {
			return newError("unknown field: %s.%s", s.TypeName, n.Field)
		}
		return v
	case *ast.CallExpression:
		setLine(n.Line)
		return i.evalCall(n, env)
	}

	return newError("unsupported node: %T", node)
}

func (i *Interpreter) evalBlock(block *ast.BlockStatement, env *object.Environment) object.Object {
	var result object.Object = NULL
	for _, stmt := range block.Statements {
		result = i.eval(stmt, env)
		switch result.(type) {
		case *object.ReturnValue, *object.Error:
			return result // remonte sans exécuter la suite
		}
	}
	return result
}

// evalLogical évalue && et || avec court-circuit (l'opérande droite n'est
// évaluée que si nécessaire).
func (i *Interpreter) evalLogical(n *ast.InfixExpression, env *object.Environment) object.Object {
	left := i.eval(n.Left, env)
	if isError(left) {
		return left
	}
	if n.Operator == "&&" {
		if !isTruthy(left) {
			return FALSE
		}
	} else { // ||
		if isTruthy(left) {
			return TRUE
		}
	}
	right := i.eval(n.Right, env)
	if isError(right) {
		return right
	}
	return boolToObj(isTruthy(right))
}

func (i *Interpreter) evalIf(n *ast.IfStatement, env *object.Environment) object.Object {
	cond := i.eval(n.Condition, env)
	if isError(cond) {
		return cond
	}
	// Chaque branche a sa propre portée uniquement si elle déclare des variables.
	if isTruthy(cond) {
		return i.runBody(n.Consequence, env)
	}
	if n.Alternative != nil {
		return i.runBody(n.Alternative, env)
	}
	return NULL
}

// evalSwitch évalue le sujet une fois, puis exécute le corps du premier `case`
// dont une valeur est égale au sujet (via ==), sinon le `default`. Pas de
// fallthrough : une branche exécutée termine le switch (sémantique à la Go).
func (i *Interpreter) evalSwitch(n *ast.SwitchStatement, env *object.Environment) object.Object {
	subject := i.eval(n.Subject, env)
	if isError(subject) {
		return subject
	}
	if n.JumpState == 0 {
		buildJumpTable(n)
	}
	if n.JumpState == 1 {
		// Chemin rapide : sujet entier ou chaîne, cases littéraux -> O(1).
		idx, hit := -1, false
		switch s := subject.(type) {
		case *object.Integer:
			if n.JumpDense != nil {
				idx = -1
				if s.Value >= 0 && s.Value < int64(len(n.JumpDense)) {
					idx = n.JumpDense[s.Value]
				}
			} else if idx, hit = n.JumpInt[s.Value]; !hit {
				idx = -1
			}
			hit = true
		case *object.String:
			idx, hit = n.JumpStr[s.Value]
			if !hit {
				idx = -1
			}
			hit = true
		}
		if hit {
			if idx < 0 {
				idx = n.Default
			}
			if idx < 0 {
				return NULL
			}
			return i.runBody(n.Cases[idx].Body, env)
		}
	}
	// Chemin général : comparaison par == dans l'ordre des cases.
	var deflt *ast.SwitchCase
	for _, c := range n.Cases {
		if len(c.Values) == 0 {
			deflt = c
			continue
		}
		for _, ve := range c.Values {
			v := i.eval(ve, env)
			if isError(v) {
				return v
			}
			res := i.evalInfix("==", subject, v)
			if isError(res) {
				return res
			}
			if isTruthy(res) {
				return i.runBody(c.Body, env)
			}
		}
	}
	if deflt != nil {
		return i.runBody(deflt.Body, env)
	}
	return NULL
}

// buildJumpTable prépare la table de sauts d'un switch si toutes ses valeurs
// de case sont des littéraux int/string (le premier case qui matche gagne).
func buildJumpTable(n *ast.SwitchStatement) {
	n.JumpState = 2
	n.Default = -1
	ints := map[int64]int{}
	strs := map[string]int{}
	for idx, c := range n.Cases {
		if len(c.Values) == 0 {
			if n.Default < 0 {
				n.Default = idx
			}
			continue
		}
		for _, v := range c.Values {
			switch lit := v.(type) {
			case *ast.IntegerLiteral:
				if _, dup := ints[lit.Value]; !dup {
					ints[lit.Value] = idx
				}
			case *ast.StringLiteral:
				if _, dup := strs[lit.Value]; !dup {
					strs[lit.Value] = idx
				}
			default:
				return // valeur non littérale : pas de table
			}
		}
	}
	n.JumpInt, n.JumpStr, n.JumpState = ints, strs, 1
	// Petites clés entières positives : tableau dense (pas de hachage).
	maxKey := int64(-1)
	for k := range ints {
		if k < 0 || k >= 1024 {
			return
		}
		if k > maxKey {
			maxKey = k
		}
	}
	if maxKey >= 0 {
		n.JumpDense = make([]int, maxKey+1)
		for k := range n.JumpDense {
			n.JumpDense[k] = -1
		}
		for k, idx := range ints {
			n.JumpDense[k] = idx
		}
	}
}

func (i *Interpreter) evalWhile(n *ast.WhileStatement, env *object.Environment) object.Object {
	needsScope := blockDeclares(n.Body)
	for {
		cond := i.eval(n.Condition, env)
		if isError(cond) {
			return cond
		}
		if !isTruthy(cond) {
			break
		}
		var res object.Object
		if needsScope {
			// Portée fille par tour seulement si le corps déclare des variables.
			res = i.execScope(n.Body.Statements, object.NewEnclosed(env))
		} else {
			res = i.runBody(n.Body, env)
		}
		switch res.(type) {
		case *object.ReturnValue, *object.Error:
			return res // propage return/erreur hors de la boucle
		case *object.Break:
			return NULL // sort de la boucle
		case *object.Continue:
			// passe à l'itération suivante
		}
	}
	return NULL
}

func (i *Interpreter) evalStructLiteral(n *ast.StructLiteral, env *object.Environment) object.Object {
	fields, ok := i.structs[n.Name]
	if !ok {
		return newError("unknown struct: %s", n.Name)
	}
	obj := &object.Struct{TypeName: n.Name, FieldNames: fields, Fields: map[string]object.Object{}}
	declared := map[string]bool{}
	for _, f := range fields {
		declared[f] = true
	}
	for _, f := range n.Fields {
		if !declared[f.Name] {
			return newError("unknown field '%s' for struct %s", f.Name, n.Name)
		}
		val := i.eval(f.Value, env)
		if isError(val) {
			return val
		}
		obj.Fields[f.Name] = val
	}
	for _, f := range fields {
		if _, ok := obj.Fields[f]; !ok {
			return newError("missing field '%s' for struct %s", f, n.Name)
		}
	}
	return obj
}

func (i *Interpreter) evalFieldAssign(n *ast.FieldAssignStatement, env *object.Environment) object.Object {
	target := i.eval(n.Target, env)
	if isError(target) {
		return target
	}
	s, ok := target.(*object.Struct)
	if !ok {
		return newError("field assignment '.%s' on %s (struct expected)", n.Field, target.Type())
	}
	if _, ok := s.Fields[n.Field]; !ok {
		return newError("unknown field: %s.%s", s.TypeName, n.Field)
	}
	val := i.eval(n.Value, env)
	if isError(val) {
		return val
	}
	s.Fields[n.Field] = val // la structure est partagée (pointeur) : mutation visible
	return NULL
}

// evalIndexAssign exécute `a[i] = v` (tableau : indice entier borné ; map : clé
// chaîne). Le conteneur est partagé par pointeur : la mutation est visible.
func (i *Interpreter) evalIndexAssign(n *ast.IndexAssignStatement, env *object.Environment) object.Object {
	target := i.eval(n.Target, env)
	if isError(target) {
		return target
	}
	idx := i.eval(n.Index, env)
	if isError(idx) {
		return idx
	}
	val := i.eval(n.Value, env)
	if isError(val) {
		return val
	}
	return SetIndex(target, idx, val)
}

// SetIndex exécute `target[idx] = val` (tableau ou map) ; renvoie NULL ou une
// erreur. Partagé avec la VM (même sémantique, mêmes messages).
func SetIndex(target, idx, val object.Object) object.Object {
	switch t := target.(type) {
	case *object.Array:
		k, ok := idx.(*object.Integer)
		if !ok {
			return newError("array index must be an integer, got %s", idx.Type())
		}
		if k.Value < 0 || k.Value >= int64(len(t.Elements)) {
			return newError("index out of bounds: %d (size %d)", k.Value, len(t.Elements))
		}
		t.DetachFor(int(k.Value))
		t.Elements[k.Value] = val
	case *object.Map:
		k, ok := idx.(*object.String)
		if !ok {
			return newError("map key must be a string, got %s", idx.Type())
		}
		t.Put(k.Value, val)
	default:
		return newError("index assignment on %s (array or map expected)", target.Type())
	}
	return NULL
}

// evalFor parcourt un tableau (élément par élément) ou une chaîne (caractère par
// caractère), en liant la variable de boucle à chaque valeur.
func (i *Interpreter) evalFor(n *ast.ForStatement, env *object.Environment) object.Object {
	iter := i.eval(n.Iterable, env)
	if isError(iter) {
		return iter
	}

	step := func(val object.Object) object.Object {
		child := object.NewEnclosed(env)
		child.Set(n.Var, val)
		child.MarkMoved(n.Var) // la variable de boucle emprunte l'élément : pas de drop
		return i.execScope(n.Body.Statements, child)
	}

	switch it := iter.(type) {
	case *object.Array:
		for _, el := range it.Elements {
			if stop, ret := loopSignal(step(el)); stop {
				if ret != nil {
					return ret
				}
				break
			}
		}
	case *object.String:
		for _, r := range []rune(it.Value) {
			if stop, ret := loopSignal(step(&object.String{Value: string(r)})); stop {
				if ret != nil {
					return ret
				}
				break
			}
		}
	default:
		return newError("for: %s is not iterable (array or string expected)", iter.Type())
	}
	return NULL
}

// loopSignal interprète le résultat d'un corps de boucle : stop indique s'il
// faut arrêter d'itérer ; ret (si non nil) est la valeur à propager
// (return/erreur). Un Break arrête sans valeur ; Continue/valeur normale = pas d'arrêt.
func loopSignal(o object.Object) (stop bool, ret object.Object) {
	switch o.(type) {
	case *object.ReturnValue, *object.Error:
		return true, o
	case *object.Break:
		return true, nil
	}
	return false, nil
}

// evalIndex accède à un élément de tableau ou à un caractère de chaîne.
func evalIndex(left, index object.Object) object.Object {
	if m, ok := left.(*object.Map); ok {
		k, ok := index.(*object.String)
		if !ok {
			return newError("map key must be a string, got %s", index.Type())
		}
		v, found := m.Pairs[k.Value]
		if !found {
			return newError("key not found: %q", k.Value)
		}
		return v
	}
	idx, ok := index.(*object.Integer)
	if !ok {
		return newError("index must be an integer, got %s", index.Type())
	}
	switch l := left.(type) {
	case *object.Array:
		if idx.Value < 0 || idx.Value >= int64(len(l.Elements)) {
			return newError("index out of bounds: %d (size %d)", idx.Value, len(l.Elements))
		}
		return l.Elements[idx.Value]
	case *object.String:
		n := l.Len()
		if idx.Value < 0 || idx.Value >= int64(n) {
			return newError("index out of bounds: %d (length %d)", idx.Value, n)
		}
		return l.CharAt(int(idx.Value))
	default:
		return newError("cannot index %s", left.Type())
	}
}

func (i *Interpreter) evalIdentifier(n *ast.Identifier, env *object.Environment) object.Object {
	if slot := env.SlotCached(n.Name, &n.Cache); slot != nil {
		v := *slot
		// Auto-déréférencement : lire un paramètre référence donne la valeur pointée.
		if ref, ok := v.(*object.Reference); ok {
			return ref.Deref()
		}
		return v
	}
	if b, ok := i.builtins[n.Name]; ok {
		return b
	}
	return newError("undefined identifier: %s", n.Name)
}

func (i *Interpreter) evalExpressions(exprs []ast.Expression, env *object.Environment) ([]object.Object, *object.Error) {
	out := make([]object.Object, 0, len(exprs))
	for _, e := range exprs {
		v := i.eval(e, env)
		if err, ok := v.(*object.Error); ok {
			return nil, err
		}
		out = append(out, v)
	}
	return out, nil
}

func (i *Interpreter) evalCall(n *ast.CallExpression, env *object.Environment) object.Object {
	// Fonction utilisateur d'abord (cas le plus fréquent) : évite le hash de la
	// table des builtins, et on évalue les arguments DIRECTEMENT dans la portée
	// de l'appelé (pas de slice intermédiaire).
	if slot := env.SlotCached(n.Callee, &n.Cache); slot != nil {
		val := *slot
		fn, ok := val.(*object.Function)
		if !ok {
			return newError("%s is not a function", n.Callee)
		}
		if len(n.Arguments) != len(fn.Parameters) {
			return newError("%s expects %d argument(s), got %d", n.Callee, len(fn.Parameters), len(n.Arguments))
		}
		// Récursion trop profonde : erreur rattrapable, avant que la pile Go
		// (1 Go) ne déborde en erreur fatale. Même limite que la VM, qui
		// compte le programme principal comme un appel (d'où le +1).
		if len(callStack)+1 >= MaxCallDepth && parallelDepth.Load() == 0 {
			return newError("stack overflow (too much recursion)")
		}
		var local *object.Environment
		if fn.Poolable {
			local = i.acquireEnv(fn.Env) // portée recyclée
		} else {
			local = object.NewEnclosed(fn.Env)
		}
		for idx, p := range fn.Parameters {
			v := i.eval(n.Arguments[idx], env) // évalué dans la portée appelante
			if isError(v) {
				if fn.Poolable {
					i.releaseEnv(local)
				}
				return v
			}
			i.markMovedIfIdent(n.Arguments[idx], env) // move (no-op hors -drops)
			local.Set(p, v)
		}
		tracked := parallelDepth.Load() == 0 // pile non suivie dans parallel_map
		if tracked {
			callStack = append(callStack, callFrame{name: n.Callee, line: n.Line})
		}
		result := i.execScope(fn.Body.Statements, local)
		if tracked {
			callStack = callStack[:len(callStack)-1]
		}
		out := result
		if rv, ok := result.(*object.ReturnValue); ok {
			out = rv.Value // déballe la valeur de retour
		}
		if fn.Poolable {
			i.releaseEnv(local)
		}
		return out
	}

	if n.Callee == "__call" { // appel d'une valeur calculée : adder(5)(10)
		return i.evalValueCall(n, env)
	}
	// Sinon : builtin (print, len, push, map, …).
	if b, ok := i.builtins[n.Callee]; ok {
		args, err := i.evalExpressions(n.Arguments, env)
		if err != nil {
			return err
		}
		return b.Fn(args...)
	}

	return newError("undefined function: %s", n.Callee)
}

// evalValueCall : __call(f, args...) appelle la valeur f (une fonction
// renvoyée, un élément de tableau...) ; dans la pile, l'appel s'appelle lambda.
func (i *Interpreter) evalValueCall(n *ast.CallExpression, env *object.Environment) object.Object {
	args, err := i.evalExpressions(n.Arguments, env)
	if err != nil {
		return err
	}
	if len(args) == 0 {
		return newError("__call expects a function")
	}
	switch fn := args[0].(type) {
	case *object.Builtin:
		return fn.Fn(args[1:]...)
	case *object.Function:
		if len(args)-1 != len(fn.Parameters) {
			return newError("lambda expects %d argument(s), got %d", len(fn.Parameters), len(args)-1)
		}
		if len(callStack)+1 >= MaxCallDepth && parallelDepth.Load() == 0 {
			return newError("stack overflow (too much recursion)")
		}
		local := object.NewEnclosed(fn.Env)
		for k, p := range fn.Parameters {
			local.Set(p, args[k+1])
		}
		tracked := parallelDepth.Load() == 0
		if tracked {
			callStack = append(callStack, callFrame{name: "lambda", line: n.Line})
		}
		result := i.execScope(fn.Body.Statements, local)
		if tracked {
			callStack = callStack[:len(callStack)-1]
		}
		if rv, ok := result.(*object.ReturnValue); ok {
			return rv.Value
		}
		return result
	}
	return newError("cannot call a value of type %s", args[0].Type())
}

func (i *Interpreter) evalPrefix(op string, right object.Object) object.Object {
	switch op {
	case "-":
		switch n := right.(type) {
		case *object.Integer:
			return makeInt(-n.Value)
		case *object.Float:
			return &object.Float{Value: -n.Value}
		}
		return newError("invalid unary operator '-' on %s", right.Type())
	case "!":
		return boolToObj(!isTruthy(right))
	default:
		return newError("unknown unary operator: %s", op)
	}
}

func isNumeric(o object.Object) bool {
	return o.Type() == object.IntegerType || o.Type() == object.FloatType
}

func toFloat(o object.Object) float64 {
	if f, ok := o.(*object.Float); ok {
		return f.Value
	}
	return float64(o.(*object.Integer).Value)
}

// evalFloatInfix applique un opérateur sur deux flottants.
func evalFloatInfix(op string, l, r float64) object.Object {
	switch op {
	case "+":
		return &object.Float{Value: l + r}
	case "-":
		return &object.Float{Value: l - r}
	case "*":
		return &object.Float{Value: l * r}
	case "/":
		if r == 0 {
			return newError("division by zero")
		}
		return &object.Float{Value: l / r}
	case "<":
		return boolToObj(l < r)
	case ">":
		return boolToObj(l > r)
	case "<=":
		return boolToObj(l <= r)
	case ">=":
		return boolToObj(l >= r)
	case "==":
		return boolToObj(l == r)
	case "!=":
		return boolToObj(l != r)
	default:
		return newError("invalid operator '%s' between floats", op)
	}
}

// builtinEqual : égalité de contenu (tableaux, maps et structs comparés
// élément par élément), alors que == compare l'identité de ces valeurs.
func builtinEqual(args ...object.Object) object.Object {
	if len(args) != 2 {
		return newError("equal expects 2 arguments, got %d", len(args))
	}
	return boolToObj(deepEqual(args[0], args[1]))
}

func deepEqual(a, b object.Object) bool {
	if r, ok := a.(*object.Reference); ok {
		a = r.Deref()
	}
	if r, ok := b.(*object.Reference); ok {
		b = r.Deref()
	}
	switch x := a.(type) {
	case *object.Array:
		y, ok := b.(*object.Array)
		if !ok || len(x.Elements) != len(y.Elements) {
			return false
		}
		for k := range x.Elements {
			if !deepEqual(x.Elements[k], y.Elements[k]) {
				return false
			}
		}
		return true
	case *object.Map:
		y, ok := b.(*object.Map)
		if !ok || len(x.Pairs) != len(y.Pairs) {
			return false
		}
		for k := range x.Pairs {
			yv, ok := y.Pairs[k]
			if !ok || !deepEqual(x.Pairs[k], yv) {
				return false
			}
		}
		return true
	case *object.Struct:
		y, ok := b.(*object.Struct)
		if !ok || x.TypeName != y.TypeName || len(x.FieldNames) != len(y.FieldNames) {
			return false
		}
		for _, f := range x.FieldNames {
			if !deepEqual(x.Fields[f], y.Fields[f]) {
				return false
			}
		}
		return true
	}
	switch b.(type) {
	case *object.Array, *object.Map, *object.Struct:
		return false
	}
	if isNumeric(a) && isNumeric(b) {
		return numCompare(a, b) == 0 && !math.IsNaN(toFloat(a))
	}
	if x, ok := a.(*object.String); ok {
		y, ok := b.(*object.String)
		return ok && x.Value == y.Value
	}
	return a == b
}

func (i *Interpreter) evalInfix(op string, left, right object.Object) object.Object {
	switch {
	case op == "+" && left.Type() == object.ArrayType && right.Type() == object.ArrayType:
		// Concaténation : un nouveau tableau (les opérandes ne changent pas).
		l, r := left.(*object.Array).Elements, right.(*object.Array).Elements
		out := make([]object.Object, 0, len(l)+len(r))
		return &object.Array{Elements: append(append(out, l...), r...)}
	case left.Type() == object.IntegerType && right.Type() == object.IntegerType:
		return evalIntegerInfix(op, left.(*object.Integer), right.(*object.Integer))
	case isNumeric(left) && isNumeric(right):
		// Au moins un flottant : on promeut en float64.
		return evalFloatInfix(op, toFloat(left), toFloat(right))
	case left.Type() == object.StringType && right.Type() == object.StringType:
		l, r := left.(*object.String).Value, right.(*object.String).Value
		switch op {
		case "+":
			return &object.String{Value: l + r}
		case "==":
			return boolToObj(l == r)
		case "!=":
			return boolToObj(l != r)
		case "<":
			return boolToObj(l < r)
		case ">":
			return boolToObj(l > r)
		case "<=":
			return boolToObj(l <= r)
		case ">=":
			return boolToObj(l >= r)
		default:
			return newError("invalid operator '%s' between strings", op)
		}
	case op == "==":
		return boolToObj(left == right)
	case op == "!=":
		return boolToObj(left != right)
	default:
		return newError("invalid operator '%s' between %s and %s", op, left.Type(), right.Type())
	}
}

func evalIntegerInfix(op string, l, r *object.Integer) object.Object {
	switch op {
	case "+":
		return makeInt(l.Value + r.Value)
	case "-":
		return makeInt(l.Value - r.Value)
	case "*":
		return makeInt(l.Value * r.Value)
	case "/":
		if r.Value == 0 {
			return newError("division by zero")
		}
		return makeInt(l.Value / r.Value)
	case "%":
		if r.Value == 0 {
			return newError("modulo by zero")
		}
		return makeInt(l.Value % r.Value)
	case "<":
		return boolToObj(l.Value < r.Value)
	case ">":
		return boolToObj(l.Value > r.Value)
	case "<=":
		return boolToObj(l.Value <= r.Value)
	case ">=":
		return boolToObj(l.Value >= r.Value)
	case "==":
		return boolToObj(l.Value == r.Value)
	case "!=":
		return boolToObj(l.Value != r.Value)
	default:
		return newError("unknown integer operator: %s", op)
	}
}

// ---------------------------------------------------------------------------
// Helpers
// ---------------------------------------------------------------------------

func boolToObj(b bool) *object.Boolean {
	if b {
		return TRUE
	}
	return FALSE
}

func isTruthy(o object.Object) bool {
	switch v := o.(type) {
	case *object.Null:
		return false
	case *object.Boolean:
		return v.Value
	case *object.Integer:
		return v.Value != 0
	default:
		return true
	}
}

func isError(o object.Object) bool {
	_, ok := o.(*object.Error)
	return ok
}

// callStack : fonctions en cours d'exécution (nom, ligne de l'appel), pour la
// pile affichée avec une erreur non rattrapée.
type callFrame struct {
	name string
	line int
}

var callStack []callFrame

// MaxCallDepth : nombre maximal d'appels imbriqués de fonctions Zix, commun à
// l'interpréteur, à la VM et au binaire Go (au-delà : « stack overflow »).
const MaxCallDepth = 1 << 14

// stackTrace décrit la pile, de l'appel le plus profond au programme principal.
func stackTrace() string {
	if len(callStack) == 0 {
		return ""
	}
	lines := make([]string, 0, len(callStack)+1)
	line := curLine
	for k := len(callStack) - 1; k >= 0; k-- {
		lines = append(lines, fmt.Sprintf("  in %s, line %d\n", callStack[k].name, line))
		line = callStack[k].line
	}
	lines = append(lines, fmt.Sprintf("  in main, line %d\n", line))
	return ElideTrace(lines)
}

// Au-delà de TraceMax lignes, une pile n'en montre que les TraceKeep plus
// profondes et les TraceKeep plus externes (récursion profonde : 16 384
// lignes sinon). Règle commune à tous les moteurs.
const (
	TraceMax  = 20
	TraceKeep = 10
)

// ElideTrace assemble les lignes d'une pile (la plus profonde d'abord, chacune
// terminée par \n) en abrégeant le milieu au-delà de TraceMax lignes.
func ElideTrace(lines []string) string {
	if len(lines) > TraceMax {
		hidden := len(lines) - 2*TraceKeep
		mid := fmt.Sprintf("  ... (%d more calls)\n", hidden)
		lines = append(append(append([]string{}, lines[:TraceKeep]...), mid), lines[len(lines)-TraceKeep:]...)
	}
	return strings.Join(lines, "")
}

// curLine : ligne de l'instruction/expression en cours d'évaluation, utilisée
// pour situer les erreurs d'exécution (single-thread, donc une globale suffit).
var curLine int

func newError(format string, args ...any) *object.Error {
	msg := fmt.Sprintf(format, args...)
	if curLine > 0 {
		msg = fmt.Sprintf("line %d: %s", curLine, msg)
	}
	return &object.Error{Message: msg, Trace: stackTrace()}
}

// ---------------------------------------------------------------------------
// Sémantique partagée avec la VM
// ---------------------------------------------------------------------------
//
// La VM bytecode garde ses propres chemins rapides (entiers, tableaux) et
// délègue tout le reste ici : un seul endroit définit ce que font les
// opérateurs et la bibliothèque standard, quel que soit le moteur d'exécution.

// Infix applique un opérateur binaire (+ - * / % == != < > <= >=).
func Infix(op string, left, right object.Object) object.Object {
	var i *Interpreter // evalInfix n'utilise aucun état de l'interpréteur
	return i.evalInfix(op, left, right)
}

// Prefix applique un opérateur unaire (- ou !).
func Prefix(op string, right object.Object) object.Object {
	var i *Interpreter
	return i.evalPrefix(op, right)
}

// Index lit target[idx] (tableau, chaîne, map).
func Index(target, idx object.Object) object.Object { return evalIndex(target, idx) }

// IsTruthy : vérité d'une valeur dans une condition.
func IsTruthy(o object.Object) bool { return isTruthy(o) }

// ResetLine efface la ligne courante : les erreurs créées ensuite (par les
// builtins appelés depuis la VM) ne portent pas de préfixe « line N: », que
// la VM ajoute elle-même à partir de sa table des lignes.
func ResetLine() { setLine(0) }

// setLine : ligne courante, non suivie pendant parallel_map (tous les cœurs
// écriraient la même variable : chaque écriture invaliderait leurs caches).
func setLine(l int) {
	if parallelDepth.Load() == 0 {
		curLine = l
	}
}

// Builtin renvoie la fonction native de ce nom.
func (i *Interpreter) Builtin(name string) (*object.Builtin, bool) {
	b, ok := i.builtins[name]
	return b, ok
}

// IsBuiltin indique si name est une fonction de la bibliothèque standard.
func IsBuiltin(name string) bool {
	_, ok := builtinNames[name]
	return ok
}

var builtinNames = func() map[string]bool {
	m := map[string]bool{}
	for name := range New().builtins {
		m[name] = true
	}
	return m
}()
