// Package vm exécute le bytecode produit par le compilateur : une machine
// virtuelle à pile avec frames d'appel, closures (cellules partagées),
// emprunts (pointeurs) et gestion d'erreurs (try / catch).
//
// La VM garde ses propres chemins rapides (entiers, tableaux, variables) et
// délègue tout le reste à l'interpréteur (flottants, chaînes, maps, toute la
// bibliothèque standard) : les deux moteurs ont ainsi exactement la même
// sémantique et les mêmes messages d'erreur.
package vm

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"hafizbkrcompiler/code"
	"hafizbkrcompiler/compiler"
	"hafizbkrcompiler/interp"
	"hafizbkrcompiler/object"
)

const (
	stackSize   = 1 << 18 // cases de pile (taille fixe : les emprunts pointent dedans)
	globalsSize = 65536
	maxFrames   = interp.MaxCallDepth
)

// Mêmes singletons que l'interpréteur : true == true quel que soit le moteur
// qui a produit la valeur (un builtin, par exemple).
var (
	True  = interp.TRUE
	False = interp.FALSE
	Null  = interp.NULL
)

// Cache de petits entiers : évite d'allouer un Integer à chaque opération.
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

func makeInt(v int64) *object.Integer {
	if v >= intCacheMin && v <= intCacheMax {
		return intCache[v-intCacheMin]
	}
	return &object.Integer{Value: v}
}

// frame : un appel en cours.
type frame struct {
	fn          *object.CompiledFunction
	free        []*object.Cell
	ip          int
	basePointer int
}

// handler : un try actif (où reprendre, et quel état de pile restaurer).
type handler struct {
	framesIndex int
	sp          int
	catchIP     int
}

// VM est une machine à pile.
type VM struct {
	constants   []object.Object
	globalNames []string
	stack       []object.Object
	sp          int
	globals     []object.Object

	frames      []*frame
	framesIndex int
	handlers    []handler

	host     *interp.Interpreter // fournit la bibliothèque standard
	builtins []*object.Builtin   // cache : indice de constante -> builtin

	out *strings.Builder // partagée avec les VM des tâches (spawn)

	// Args : arguments passés au script (builtin cli_args).
	Args []string
	// ExitFunc (optionnel) remplace la fin du processus par exit() (tests).
	ExitFunc func(code int)
	// BeforeExit (optionnel) est appelé juste avant de terminer (profil CPU).
	BeforeExit func()
}

// New crée une VM prête à exécuter le bytecode. Le programme principal est
// une fonction compilée (frame initial) avec ses propres locales.
func New(bc *compiler.Bytecode) *VM {
	mainFn := &object.CompiledFunction{
		Instructions: bc.Instructions, NumLocals: bc.NumLocals, Name: "main", Lines: bc.Lines,
	}
	frames := make([]*frame, maxFrames)
	frames[0] = &frame{fn: mainFn, ip: -1}
	vm := &VM{
		constants:   bc.Constants,
		globalNames: bc.GlobalNames,
		stack:       make([]object.Object, stackSize),
		sp:          bc.NumLocals,
		globals:     make([]object.Object, globalsSize),
		frames:      frames,
		framesIndex: 1,
		host:        interp.New(),
		builtins:    make([]*object.Builtin, len(bc.Constants)),
		out:         &strings.Builder{},
	}
	vm.host.ExitFunc = vm.exit
	vm.host.Caller = vm.callInTask
	vm.host.ParallelCaller = vm.parallelCaller
	return vm
}

// isolated : une VM pour exécuter des fonctions hors du programme principal
// (tâche de spawn, fil de parallel_map) : pile et frames à elle ; globales,
// builtins et sortie partagés.
func (vm *VM) isolated() *VM {
	return &VM{
		constants: vm.constants, globalNames: vm.globalNames, globals: vm.globals,
		stack: make([]object.Object, stackSize), frames: make([]*frame, maxFrames),
		host: vm.host, builtins: append([]*object.Builtin(nil), vm.builtins...), out: vm.out,
		Args: vm.Args, ExitFunc: vm.ExitFunc, BeforeExit: vm.BeforeExit,
	}
}

// callIn exécute fn(args) dans la VM t (réutilisable) et renvoie le résultat
// (ou une valeur *object.Error).
func (t *VM) callIn(fn object.Object, args []object.Object) object.Object {
	n := len(args)
	starter := &object.CompiledFunction{Instructions: code.Make(code.OpCall, n, code.NoName), Name: "spawn"}
	t.frames[0] = &frame{fn: starter, ip: -1}
	t.framesIndex = 1
	t.handlers = t.handlers[:0]
	t.stack[0] = fn
	copy(t.stack[1:], args)
	t.sp = n + 1
	if err := t.Run(); err != nil {
		return &object.Error{Message: err.Error()}
	}
	if t.sp < 1 {
		return Null
	}
	return t.stack[0]
}

// callInTask exécute fn(args) pour spawn.
func (vm *VM) callInTask(fn object.Object, args []object.Object) object.Object {
	if r := vm.isolated().callIn(fn, args); isErrorObj(r) {
		return r
	}
	return Null
}

// parallelCaller : pour chaque fil de parallel_map, une VM réutilisée.
func (vm *VM) parallelCaller() func(fn object.Object, args []object.Object) object.Object {
	return vm.isolated().callIn
}

func isErrorObj(o object.Object) bool { _, ok := o.(*object.Error); return ok }

// Output renvoie tout ce qui a été imprimé.
func (vm *VM) Output() string { return vm.out.String() }

// TakeOutput renvoie la sortie accumulée et la réinitialise.
func (vm *VM) TakeOutput() string {
	s := vm.out.String()
	vm.out.Reset()
	return s
}

// exit termine le programme (builtin exit) en vidant d'abord la sortie.
func (vm *VM) exit(code int) {
	if vm.ExitFunc != nil {
		vm.ExitFunc(code) // ne revient pas
	}
	os.Stdout.WriteString(vm.out.String())
	vm.out.Reset()
	if vm.BeforeExit != nil {
		vm.BeforeExit()
	}
	os.Exit(code)
}

func (vm *VM) currentFrame() *frame { return vm.frames[vm.framesIndex-1] }

func (vm *VM) pushFrame(fn *object.CompiledFunction, free []*object.Cell, basePointer int) error {
	if vm.framesIndex >= maxFrames {
		return fmt.Errorf("stack overflow (too much recursion)")
	}
	f := vm.frames[vm.framesIndex]
	if f == nil {
		f = &frame{}
		vm.frames[vm.framesIndex] = f
	}
	f.fn, f.free, f.ip, f.basePointer = fn, free, -1, basePointer
	vm.framesIndex++
	return nil
}

func (vm *VM) popFrame() *frame {
	vm.framesIndex--
	return vm.frames[vm.framesIndex]
}

func (vm *VM) push(o object.Object) error {
	if vm.sp >= stackSize {
		return fmt.Errorf("stack overflow")
	}
	vm.stack[vm.sp] = o
	vm.sp++
	return nil
}

func (vm *VM) pop() object.Object {
	o := vm.stack[vm.sp-1]
	vm.sp--
	return o
}

// Run exécute le programme. Une erreur d'exécution est rattrapée par le try
// actif le plus interne (la pile est déroulée jusqu'à lui) ; sinon elle est
// renvoyée, préfixée par la ligne source comme dans l'interpréteur.
func (vm *VM) Run() error {
	interp.ResetLine() // les erreurs des builtins seront situées par la VM
	for {
		err := vm.run()
		if err == nil {
			return nil
		}
		msg := err.Error()
		f := vm.currentFrame()
		if line := f.fn.LineAt(f.ip); line > 0 {
			msg = fmt.Sprintf("line %d: %s", line, msg)
		}
		if len(vm.handlers) == 0 {
			return &RuntimeError{Msg: msg, Trace: vm.trace()}
		}
		h := vm.handlers[len(vm.handlers)-1]
		vm.handlers = vm.handlers[:len(vm.handlers)-1]
		vm.framesIndex = h.framesIndex
		vm.sp = h.sp
		vm.stack[vm.sp] = &object.String{Value: interp.StripLine(msg)}
		vm.sp++
		vm.currentFrame().ip = h.catchIP - 1
	}
}

// RuntimeError : erreur non rattrapée, avec la pile d'appels.
type RuntimeError struct{ Msg, Trace string }

func (e *RuntimeError) Error() string { return e.Msg }

// trace décrit la pile des frames, de la plus profonde au programme principal.
func (vm *VM) trace() string {
	if vm.framesIndex <= 1 {
		return ""
	}
	lines := make([]string, 0, vm.framesIndex)
	for k := vm.framesIndex - 1; k >= 0; k-- {
		f := vm.frames[k]
		name := f.fn.Name
		if name == "" {
			name = "lambda"
		}
		lines = append(lines, fmt.Sprintf("  in %s, line %d\n", name, f.fn.LineAt(f.ip)))
	}
	return interp.ElideTrace(lines)
}

// errOf convertit une erreur de l'interpréteur (valeur *object.Error).
func errOf(o object.Object) error {
	if e, ok := o.(*object.Error); ok {
		return errors.New(e.Message)
	}
	return nil
}

// run : la boucle fetch-decode-execute ; s'arrête à la fin ou à la 1re erreur.
func (vm *VM) run() error {
	for {
		f := vm.frames[vm.framesIndex-1]
		ins := f.fn.Instructions
		if f.ip >= len(ins)-1 {
			return nil
		}
		f.ip++
		ip := f.ip
		op := code.Opcode(ins[ip])

		switch op {
		case code.OpConstant:
			idx := code.ReadUint16(ins, ip+1)
			f.ip += 2
			if err := vm.push(vm.constants[idx]); err != nil {
				return err
			}
		case code.OpTrue:
			if err := vm.push(True); err != nil {
				return err
			}
		case code.OpFalse:
			if err := vm.push(False); err != nil {
				return err
			}
		case code.OpNull:
			if err := vm.push(Null); err != nil {
				return err
			}
		case code.OpPop:
			vm.sp--
		case code.OpAdd, code.OpSub, code.OpMul, code.OpDiv, code.OpMod:
			if err := vm.binaryOp(op); err != nil {
				return err
			}
		case code.OpEqual, code.OpNotEqual, code.OpGreater, code.OpGreaterEqual,
			code.OpLess, code.OpLessEqual:
			if err := vm.comparison(op); err != nil {
				return err
			}
		case code.OpMinus:
			operand := vm.stack[vm.sp-1]
			if n, ok := operand.(*object.Integer); ok {
				vm.stack[vm.sp-1] = makeInt(-n.Value)
			} else {
				res := interp.Prefix("-", operand)
				if err := errOf(res); err != nil {
					return err
				}
				vm.stack[vm.sp-1] = res
			}
		case code.OpBang:
			vm.stack[vm.sp-1] = boolToObj(!interp.IsTruthy(vm.stack[vm.sp-1]))
		case code.OpSetGlobal:
			idx := code.ReadUint16(ins, ip+1)
			f.ip += 2
			vm.globals[idx] = vm.pop()
		case code.OpGetGlobal:
			idx := code.ReadUint16(ins, ip+1)
			f.ip += 2
			v := vm.globals[idx]
			if v == nil {
				return fmt.Errorf("undefined variable: %s", vm.globalNames[idx])
			}
			if err := vm.push(v); err != nil {
				return err
			}
		case code.OpSetLocal:
			idx := code.ReadUint8(ins, ip+1)
			f.ip++
			vm.stack[f.basePointer+int(idx)] = vm.pop()
		case code.OpGetLocal:
			idx := code.ReadUint8(ins, ip+1)
			f.ip++
			if err := vm.push(vm.stack[f.basePointer+int(idx)]); err != nil {
				return err
			}
		case code.OpSetLocalMaybe:
			idx := code.ReadUint8(ins, ip+1)
			name := code.ReadUint16(ins, ip+2)
			f.ip += 3
			slot := &vm.stack[f.basePointer+int(idx)]
			if err := vm.storeMaybe(slot, vm.pop(), name); err != nil {
				return err
			}
		case code.OpJump:
			f.ip = int(code.ReadUint16(ins, ip+1)) - 1
		case code.OpJumpFalse:
			pos := int(code.ReadUint16(ins, ip+1))
			f.ip += 2
			if !interp.IsTruthy(vm.pop()) {
				f.ip = pos - 1
			}
		case code.OpJumpTrue:
			pos := int(code.ReadUint16(ins, ip+1))
			f.ip += 2
			if interp.IsTruthy(vm.pop()) {
				f.ip = pos - 1
			}
		case code.OpArray:
			n := int(code.ReadUint16(ins, ip+1))
			f.ip += 2
			elems := make([]object.Object, n)
			copy(elems, vm.stack[vm.sp-n:vm.sp])
			vm.sp -= n
			if err := vm.push(&object.Array{Elements: elems}); err != nil {
				return err
			}
		case code.OpPrint:
			n := int(code.ReadUint8(ins, ip+1))
			f.ip++
			if interp.InParallel() {
				return fmt.Errorf("print is not allowed in a parallel function")
			}
			for k := vm.sp - n; k < vm.sp; k++ {
				if k > vm.sp-n {
					vm.out.WriteByte(' ')
				}
				vm.out.WriteString(vm.stack[k].Inspect())
			}
			vm.out.WriteByte('\n')
			vm.sp -= n
			if err := vm.push(Null); err != nil {
				return err
			}
		case code.OpCall:
			numArgs := int(code.ReadUint8(ins, ip+1))
			nameIdx := code.ReadUint16(ins, ip+2)
			f.ip += 3
			if err := vm.call(numArgs, nameIdx); err != nil {
				return err
			}
		case code.OpCallBuiltin:
			nameIdx := code.ReadUint16(ins, ip+1)
			argc := int(code.ReadUint8(ins, ip+3))
			f.ip += 3
			b, err := vm.builtin(nameIdx)
			if err != nil {
				return err
			}
			res := b.Fn(vm.stack[vm.sp-argc : vm.sp]...)
			if err := errOf(res); err != nil {
				return err
			}
			vm.sp -= argc
			if err := vm.push(res); err != nil {
				return err
			}
		case code.OpGetBuiltin:
			nameIdx := code.ReadUint16(ins, ip+1)
			f.ip += 2
			b, err := vm.builtin(nameIdx)
			if err != nil {
				return err
			}
			if err := vm.push(b); err != nil {
				return err
			}
		case code.OpReturnValue:
			ret := vm.pop()
			fr := vm.popFrame()
			vm.sp = fr.basePointer - 1
			if err := vm.push(ret); err != nil {
				return err
			}
		case code.OpReturn:
			fr := vm.popFrame()
			vm.sp = fr.basePointer - 1
			if err := vm.push(Null); err != nil {
				return err
			}
		case code.OpClosure:
			fnIdx := code.ReadUint16(ins, ip+1)
			n := int(code.ReadUint8(ins, ip+3))
			f.ip += 3
			free := make([]*object.Cell, n)
			for k := 0; k < n; k++ {
				free[k] = vm.stack[vm.sp-n+k].(*object.Cell)
			}
			vm.sp -= n
			fn := vm.constants[fnIdx].(*object.CompiledFunction)
			if err := vm.push(&object.Closure{Fn: fn, Free: free}); err != nil {
				return err
			}
		case code.OpGetFree:
			idx := code.ReadUint8(ins, ip+1)
			f.ip++
			if err := vm.push(f.free[idx]); err != nil {
				return err
			}
		case code.OpNewCell:
			vm.stack[vm.sp-1] = &object.Cell{Value: vm.stack[vm.sp-1]}
		case code.OpCellGet:
			vm.stack[vm.sp-1] = vm.stack[vm.sp-1].(*object.Cell).Value
		case code.OpCellSet:
			cell := vm.pop().(*object.Cell)
			cell.Value = vm.pop()
		case code.OpCellSetMaybe:
			name := code.ReadUint16(ins, ip+1)
			f.ip += 2
			cell := vm.pop().(*object.Cell)
			if err := vm.storeMaybe(&cell.Value, vm.pop(), name); err != nil {
				return err
			}
		case code.OpCellPtr:
			mut := code.ReadUint8(ins, ip+1) == 1
			f.ip++
			cell := vm.pop().(*object.Cell)
			if err := vm.push(borrow(&cell.Value, mut)); err != nil {
				return err
			}
		case code.OpTry:
			catchIP := int(code.ReadUint16(ins, ip+1))
			f.ip += 2
			vm.handlers = append(vm.handlers, handler{framesIndex: vm.framesIndex, sp: vm.sp, catchIP: catchIP})
		case code.OpEndTry:
			vm.handlers = vm.handlers[:len(vm.handlers)-1]
		case code.OpLen:
			o := vm.stack[vm.sp-1]
			var n int
			switch v := o.(type) {
			case *object.Array:
				n = len(v.Elements)
			case *object.String:
				n = v.Len()
			case *object.Map:
				n = len(v.KeyOrder)
			default:
				return fmt.Errorf("len does not accept %s", o.Type())
			}
			vm.stack[vm.sp-1] = makeInt(int64(n))
		case code.OpIndex:
			index := vm.pop()
			left := vm.stack[vm.sp-1]
			if arr, ok := left.(*object.Array); ok {
				if k, ok := index.(*object.Integer); ok && k.Value >= 0 && k.Value < int64(len(arr.Elements)) {
					vm.stack[vm.sp-1] = arr.Elements[k.Value] // chemin rapide
					continue
				}
			}
			res := interp.Index(left, index)
			if err := errOf(res); err != nil {
				return err
			}
			vm.stack[vm.sp-1] = res
		case code.OpSetIndex:
			val := vm.pop()
			index := vm.pop()
			target := vm.pop()
			if err := errOf(interp.SetIndex(target, index, val)); err != nil {
				return err
			}
		case code.OpPush:
			val := vm.pop()
			arr, ok := vm.stack[vm.sp-1].(*object.Array)
			if !ok {
				return fmt.Errorf("push expects an array as first argument, got %s", vm.stack[vm.sp-1].Type())
			}
			vm.stack[vm.sp-1] = arr.Append(val) // O(1) amorti
		case code.OpStruct:
			tmplIdx := code.ReadUint16(ins, ip+1)
			orderIdx := code.ReadUint16(ins, ip+3)
			f.ip += 4
			tmpl := vm.constants[tmplIdx].(*object.Struct)
			order := vm.constants[orderIdx].(*object.Array).Elements
			fields := make(map[string]object.Object, len(order))
			base := vm.sp - len(order)
			for k, name := range order { // valeurs dans l'ordre du littéral
				fields[name.(*object.String).Value] = vm.stack[base+k]
			}
			vm.sp = base
			s := &object.Struct{TypeName: tmpl.TypeName, FieldNames: tmpl.FieldNames, Fields: fields}
			if err := vm.push(s); err != nil {
				return err
			}
		case code.OpGetField:
			nameIdx := code.ReadUint16(ins, ip+1)
			f.ip += 2
			name := vm.constants[nameIdx].(*object.String).Value
			target := vm.stack[vm.sp-1]
			s, ok := target.(*object.Struct)
			if !ok {
				return fmt.Errorf("field access '.%s' on %s (struct expected)", name, target.Type())
			}
			v, ok := s.Fields[name]
			if !ok {
				return fmt.Errorf("unknown field: %s.%s", s.TypeName, name)
			}
			vm.stack[vm.sp-1] = v
		case code.OpSetField:
			nameIdx := code.ReadUint16(ins, ip+1)
			f.ip += 2
			name := vm.constants[nameIdx].(*object.String).Value
			val := vm.pop()
			target := vm.pop()
			s, ok := target.(*object.Struct)
			if !ok {
				return fmt.Errorf("field assignment '.%s' on %s (struct expected)", name, target.Type())
			}
			if _, ok := s.Fields[name]; !ok {
				return fmt.Errorf("unknown field: %s.%s", s.TypeName, name)
			}
			s.Fields[name] = val
		case code.OpGetLocalPtr:
			idx := code.ReadUint8(ins, ip+1)
			mut := code.ReadUint8(ins, ip+2) == 1
			f.ip += 2
			if err := vm.push(borrow(&vm.stack[f.basePointer+int(idx)], mut)); err != nil {
				return err
			}
		case code.OpGetGlobalPtr:
			idx := code.ReadUint16(ins, ip+1)
			mut := code.ReadUint8(ins, ip+3) == 1
			f.ip += 3
			if err := vm.push(borrow(&vm.globals[idx], mut)); err != nil {
				return err
			}
		case code.OpDeref:
			p, ok := vm.stack[vm.sp-1].(*object.Pointer)
			if !ok {
				return fmt.Errorf("dereference of a non-pointer")
			}
			vm.stack[vm.sp-1] = *p.Elem
		case code.OpDerefIf:
			if p, ok := vm.stack[vm.sp-1].(*object.Pointer); ok {
				vm.stack[vm.sp-1] = *p.Elem
			}
		case code.OpSetPtr:
			name := code.ReadUint16(ins, ip+1)
			f.ip += 2
			p, ok := vm.pop().(*object.Pointer)
			if !ok {
				return fmt.Errorf("write through a non-pointer")
			}
			if !p.Mutable {
				return fmt.Errorf("write through a non-mutable reference: %s", vm.constants[name].Inspect())
			}
			*p.Elem = vm.pop()
		default:
			return fmt.Errorf("unknown opcode: %d", op)
		}
	}
}

// borrow crée un emprunt d'une case ; emprunter une variable qui contient
// déjà un emprunt le transmet tel quel (ré-emprunt).
func borrow(slot *object.Object, mut bool) *object.Pointer {
	if p, ok := (*slot).(*object.Pointer); ok {
		return p
	}
	return &object.Pointer{Elem: slot, Mutable: mut}
}

// storeMaybe écrit v dans slot, à travers l'emprunt si slot en contient un
// (même règle que l'interpréteur pour un paramètre qui a reçu `ref`).
func (vm *VM) storeMaybe(slot *object.Object, v object.Object, nameIdx uint16) error {
	if p, ok := (*slot).(*object.Pointer); ok {
		if !p.Mutable {
			return fmt.Errorf("write through a non-mutable reference: %s", vm.constants[nameIdx].Inspect())
		}
		*p.Elem = v
		return nil
	}
	*slot = v
	return nil
}

// builtin renvoie (et met en cache) le builtin nommé par une constante.
func (vm *VM) builtin(nameIdx uint16) (*object.Builtin, error) {
	if b := vm.builtins[nameIdx]; b != nil {
		return b, nil
	}
	name := vm.constants[nameIdx].(*object.String).Value
	if name == "cli_args" {
		vm.host.Args = vm.Args
	}
	b, ok := vm.host.Builtin(name)
	if !ok {
		return nil, fmt.Errorf("undefined function: %s", name)
	}
	vm.builtins[nameIdx] = b
	return b, nil
}

// call appelle la valeur sous les arguments ; nameIdx : constante du nom
// appelé, pour le message d'erreur (code.NoName : la valeur elle-même).
func (vm *VM) call(numArgs int, nameIdx uint16) error {
	callee := vm.stack[vm.sp-1-numArgs]
	if nameIdx == code.ValueCall { // adder(5)(10) : messages au nom de lambda
		var np int
		switch fn := callee.(type) {
		case *object.CompiledFunction:
			np = fn.NumParams
		case *object.Closure:
			np = fn.Fn.NumParams
		case *object.Builtin:
			np = numArgs
		default:
			return fmt.Errorf("cannot call a value of type %s", callee.Type())
		}
		if np != numArgs {
			return fmt.Errorf("lambda expects %d argument(s), got %d", np, numArgs)
		}
	}
	switch fn := callee.(type) {
	case *object.CompiledFunction:
		return vm.callCompiled(fn, nil, numArgs)
	case *object.Closure:
		return vm.callCompiled(fn.Fn, fn.Free, numArgs)
	case *object.Builtin:
		res := fn.Fn(vm.stack[vm.sp-numArgs : vm.sp]...)
		if err := errOf(res); err != nil {
			return err
		}
		vm.sp -= numArgs + 1
		return vm.push(res)
	}
	if nameIdx != code.NoName {
		return fmt.Errorf("%s is not a function", vm.constants[nameIdx].Inspect())
	}
	return fmt.Errorf("%s is not a function", callee.Inspect())
}

func (vm *VM) callCompiled(fn *object.CompiledFunction, free []*object.Cell, numArgs int) error {
	if numArgs != fn.NumParams {
		return fmt.Errorf("%s expects %d argument(s), got %d", fn.Name, fn.NumParams, numArgs)
	}
	basePointer := vm.sp - numArgs
	if basePointer+fn.NumLocals >= stackSize {
		return fmt.Errorf("stack overflow (too much recursion)")
	}
	if err := vm.pushFrame(fn, free, basePointer); err != nil {
		return err
	}
	vm.sp = basePointer + fn.NumLocals // réserve l'espace des locales
	return nil
}

func (vm *VM) binaryOp(op code.Opcode) error {
	right := vm.stack[vm.sp-1]
	left := vm.stack[vm.sp-2]
	if l, ok := left.(*object.Integer); ok {
		if r, ok := right.(*object.Integer); ok {
			var res int64
			switch op {
			case code.OpAdd:
				res = l.Value + r.Value
			case code.OpSub:
				res = l.Value - r.Value
			case code.OpMul:
				res = l.Value * r.Value
			case code.OpDiv:
				if r.Value == 0 {
					return fmt.Errorf("division by zero")
				}
				res = l.Value / r.Value
			case code.OpMod:
				if r.Value == 0 {
					return fmt.Errorf("modulo by zero")
				}
				res = l.Value % r.Value
			}
			vm.sp--
			vm.stack[vm.sp-1] = makeInt(res)
			return nil
		}
	}
	res := interp.Infix(opSymbol[op], left, right) // flottants, chaînes, ...
	if err := errOf(res); err != nil {
		return err
	}
	vm.sp--
	vm.stack[vm.sp-1] = res
	return nil
}

var opSymbol = map[code.Opcode]string{
	code.OpAdd: "+", code.OpSub: "-", code.OpMul: "*", code.OpDiv: "/", code.OpMod: "%",
	code.OpEqual: "==", code.OpNotEqual: "!=", code.OpGreater: ">", code.OpGreaterEqual: ">=",
	code.OpLess: "<", code.OpLessEqual: "<=",
}

func (vm *VM) comparison(op code.Opcode) error {
	right := vm.stack[vm.sp-1]
	left := vm.stack[vm.sp-2]
	if l, ok := left.(*object.Integer); ok {
		if r, ok := right.(*object.Integer); ok {
			var res bool
			switch op {
			case code.OpEqual:
				res = l.Value == r.Value
			case code.OpNotEqual:
				res = l.Value != r.Value
			case code.OpGreater:
				res = l.Value > r.Value
			case code.OpGreaterEqual:
				res = l.Value >= r.Value
			case code.OpLess:
				res = l.Value < r.Value
			case code.OpLessEqual:
				res = l.Value <= r.Value
			}
			vm.sp--
			vm.stack[vm.sp-1] = boolToObj(res)
			return nil
		}
	}
	res := interp.Infix(opSymbol[op], left, right)
	if err := errOf(res); err != nil {
		return err
	}
	vm.sp--
	vm.stack[vm.sp-1] = res
	return nil
}

func boolToObj(b bool) *object.Boolean {
	if b {
		return True
	}
	return False
}
