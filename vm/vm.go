// Package vm exécute le bytecode produit par le compilateur : une machine
// virtuelle à pile avec frames d'appel (fonctions, variables locales).
package vm

import (
	"fmt"
	"strings"

	"hafizbkrcompiler/code"
	"hafizbkrcompiler/compiler"
	"hafizbkrcompiler/object"
)

const (
	stackSize   = 4096
	globalsSize = 65536
	maxFrames   = 1024
)

var (
	True  = &object.Boolean{Value: true}
	False = &object.Boolean{Value: false}
	Null  = &object.Null{}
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

// frame : un appel de fonction en cours (code, pointeur d'instruction, base de
// pile où commencent ses variables locales).
type frame struct {
	fn          *object.CompiledFunction
	ip          int
	basePointer int
}

func (f *frame) instructions() code.Instructions { return f.fn.Instructions }

// VM est une machine à pile.
type VM struct {
	constants []object.Object
	stack     []object.Object
	sp        int
	globals   []object.Object

	frames      []*frame
	framesIndex int

	out strings.Builder
}

// New crée une VM prête à exécuter le bytecode. Le programme principal est
// enveloppé dans une fonction compilée (frame initial).
func New(bc *compiler.Bytecode) *VM {
	mainFn := &object.CompiledFunction{Instructions: bc.Instructions}
	frames := make([]*frame, maxFrames)
	frames[0] = &frame{fn: mainFn, ip: -1}
	return &VM{
		constants:   bc.Constants,
		stack:       make([]object.Object, stackSize),
		globals:     make([]object.Object, globalsSize),
		frames:      frames,
		framesIndex: 1,
	}
}

// Output renvoie tout ce qui a été imprimé.
func (vm *VM) Output() string { return vm.out.String() }

func (vm *VM) currentFrame() *frame { return vm.frames[vm.framesIndex-1] }

// pushFrame réutilise la structure frame déjà allouée à cet index (recyclage).
func (vm *VM) pushFrame(fn *object.CompiledFunction, basePointer int) {
	f := vm.frames[vm.framesIndex]
	if f == nil {
		f = &frame{}
		vm.frames[vm.framesIndex] = f
	}
	f.fn = fn
	f.ip = -1
	f.basePointer = basePointer
	vm.framesIndex++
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

// Run exécute le bytecode (boucle fetch-decode-execute, pilotée par les frames).
func (vm *VM) Run() error {
	for {
		f := vm.currentFrame()
		ins := f.fn.Instructions
		if f.ip >= len(ins)-1 {
			break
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
			vm.pop()
		case code.OpAdd, code.OpSub, code.OpMul, code.OpDiv, code.OpMod:
			if err := vm.binaryOp(op); err != nil {
				return err
			}
		case code.OpEqual, code.OpNotEqual, code.OpGreater, code.OpGreaterEqual:
			if err := vm.comparison(op); err != nil {
				return err
			}
		case code.OpMinus:
			operand := vm.pop()
			n, ok := operand.(*object.Integer)
			if !ok {
				return fmt.Errorf("invalid operator '-' on %s", operand.Type())
			}
			if err := vm.push(makeInt(-n.Value)); err != nil {
				return err
			}
		case code.OpBang:
			if err := vm.push(boolToObj(!isTruthy(vm.pop()))); err != nil {
				return err
			}
		case code.OpSetGlobal:
			idx := code.ReadUint16(ins, ip+1)
			f.ip += 2
			vm.globals[idx] = vm.pop()
		case code.OpGetGlobal:
			idx := code.ReadUint16(ins, ip+1)
			f.ip += 2
			if err := vm.push(vm.globals[idx]); err != nil {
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
		case code.OpJump:
			f.ip = int(code.ReadUint16(ins, ip+1)) - 1
		case code.OpJumpFalse:
			pos := int(code.ReadUint16(ins, ip+1))
			f.ip += 2
			if !isTruthy(vm.pop()) {
				f.ip = pos - 1
			}
		case code.OpArray:
			n := int(code.ReadUint16(ins, ip+1))
			f.ip += 2
			elems := make([]object.Object, n)
			for k := n - 1; k >= 0; k-- {
				elems[k] = vm.pop()
			}
			if err := vm.push(&object.Array{Elements: elems}); err != nil {
				return err
			}
		case code.OpPrint:
			n := int(code.ReadUint8(ins, ip+1))
			f.ip++
			parts := make([]string, n)
			for k := n - 1; k >= 0; k-- {
				parts[k] = vm.pop().Inspect()
			}
			vm.out.WriteString(strings.Join(parts, " "))
			vm.out.WriteString("\n")
			if err := vm.push(Null); err != nil {
				return err
			}
		case code.OpCall:
			numArgs := int(code.ReadUint8(ins, ip+1))
			f.ip++
			if err := vm.callFunction(numArgs); err != nil {
				return err
			}
		case code.OpReturnValue:
			ret := vm.pop()
			frame := vm.popFrame()
			vm.sp = frame.basePointer - 1
			if err := vm.push(ret); err != nil {
				return err
			}
		case code.OpReturn:
			frame := vm.popFrame()
			vm.sp = frame.basePointer - 1
			if err := vm.push(Null); err != nil {
				return err
			}
		case code.OpLen:
			o := vm.pop()
			var n int
			switch v := o.(type) {
			case *object.Array:
				n = len(v.Elements)
			case *object.String:
				n = len([]rune(v.Value))
			case *object.Map:
				n = len(v.KeyOrder)
			default:
				return fmt.Errorf("len does not accept %s", o.Type())
			}
			if err := vm.push(makeInt(int64(n))); err != nil {
				return err
			}
		case code.OpIndex:
			index := vm.pop()
			left := vm.pop()
			res, err := indexValue(left, index)
			if err != nil {
				return err
			}
			if err := vm.push(res); err != nil {
				return err
			}
		case code.OpPush:
			val := vm.pop()
			arr, ok := vm.pop().(*object.Array)
			if !ok {
				return fmt.Errorf("push expects an array")
			}
			if err := vm.push(arr.Append(val)); err != nil { // O(1) amorti
				return err
			}
		case code.OpSlice:
			end := vm.pop()
			start := vm.pop()
			coll := vm.pop()
			res, err := sliceValue(coll, start, end)
			if err != nil {
				return err
			}
			if err := vm.push(res); err != nil {
				return err
			}
		case code.OpStruct:
			tmplIdx := code.ReadUint16(ins, ip+1)
			f.ip += 2
			tmpl := vm.constants[tmplIdx].(*object.Struct)
			fields := make(map[string]object.Object, len(tmpl.FieldNames))
			for k := len(tmpl.FieldNames) - 1; k >= 0; k-- {
				fields[tmpl.FieldNames[k]] = vm.pop()
			}
			s := &object.Struct{TypeName: tmpl.TypeName, FieldNames: tmpl.FieldNames, Fields: fields}
			if err := vm.push(s); err != nil {
				return err
			}
		case code.OpGetField:
			nameIdx := code.ReadUint16(ins, ip+1)
			f.ip += 2
			name := vm.constants[nameIdx].(*object.String).Value
			s, ok := vm.pop().(*object.Struct)
			if !ok {
				return fmt.Errorf("field access on a non-struct")
			}
			v, ok := s.Fields[name]
			if !ok {
				return fmt.Errorf("unknown field: %s.%s", s.TypeName, name)
			}
			if err := vm.push(v); err != nil {
				return err
			}
		case code.OpSetField:
			nameIdx := code.ReadUint16(ins, ip+1)
			f.ip += 2
			name := vm.constants[nameIdx].(*object.String).Value
			val := vm.pop()
			s, ok := vm.pop().(*object.Struct)
			if !ok {
				return fmt.Errorf("field assignment on a non-struct")
			}
			s.Fields[name] = val
		case code.OpMap:
			if err := vm.push(object.NewMap()); err != nil {
				return err
			}
		case code.OpMapPut:
			val := vm.pop()
			key, err := vm.mapKey(vm.pop())
			if err != nil {
				return err
			}
			m, ok := vm.pop().(*object.Map)
			if !ok {
				return fmt.Errorf("put: not a map")
			}
			m.Put(key, val)
			if err := vm.push(Null); err != nil {
				return err
			}
		case code.OpMapGet:
			key, err := vm.mapKey(vm.pop())
			if err != nil {
				return err
			}
			m, ok := vm.pop().(*object.Map)
			if !ok {
				return fmt.Errorf("get: not a map")
			}
			v, ok := m.Pairs[key]
			if !ok {
				v = Null
			}
			if err := vm.push(v); err != nil {
				return err
			}
		case code.OpMapHas:
			key, err := vm.mapKey(vm.pop())
			if err != nil {
				return err
			}
			m, ok := vm.pop().(*object.Map)
			if !ok {
				return fmt.Errorf("has: not a map")
			}
			_, found := m.Pairs[key]
			if err := vm.push(boolToObj(found)); err != nil {
				return err
			}
		case code.OpMapKeys:
			m, ok := vm.pop().(*object.Map)
			if !ok {
				return fmt.Errorf("keys: not a map")
			}
			elems := make([]object.Object, len(m.KeyOrder))
			for k, key := range m.KeyOrder {
				elems[k] = &object.String{Value: key}
			}
			if err := vm.push(&object.Array{Elements: elems}); err != nil {
				return err
			}
		case code.OpGetLocalPtr:
			idx := code.ReadUint8(ins, ip+1)
			f.ip++
			if err := vm.push(&object.Pointer{Elem: &vm.stack[f.basePointer+int(idx)]}); err != nil {
				return err
			}
		case code.OpGetGlobalPtr:
			idx := code.ReadUint16(ins, ip+1)
			f.ip += 2
			if err := vm.push(&object.Pointer{Elem: &vm.globals[idx]}); err != nil {
				return err
			}
		case code.OpDeref:
			p, ok := vm.pop().(*object.Pointer)
			if !ok {
				return fmt.Errorf("dereference of a non-pointer")
			}
			if err := vm.push(*p.Elem); err != nil {
				return err
			}
		case code.OpSetPtr:
			p, ok := vm.pop().(*object.Pointer)
			if !ok {
				return fmt.Errorf("write through a non-pointer")
			}
			*p.Elem = vm.pop()
		default:
			return fmt.Errorf("unknown opcode: %d", op)
		}
	}
	return nil
}

func (vm *VM) callFunction(numArgs int) error {
	callee := vm.stack[vm.sp-1-numArgs]
	fn, ok := callee.(*object.CompiledFunction)
	if !ok {
		return fmt.Errorf("calling a non-function (%s)", callee.Type())
	}
	if numArgs != fn.NumParams {
		return fmt.Errorf("function expects %d argument(s), got %d", fn.NumParams, numArgs)
	}
	basePointer := vm.sp - numArgs
	vm.pushFrame(fn, basePointer)
	vm.sp = basePointer + fn.NumLocals // réserve l'espace des locales
	return nil
}

func (vm *VM) binaryOp(op code.Opcode) error {
	right := vm.pop()
	left := vm.pop()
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
			return vm.push(makeInt(res))
		}
	}
	if l, ok := left.(*object.String); ok {
		if r, ok := right.(*object.String); ok && op == code.OpAdd {
			return vm.push(&object.String{Value: l.Value + r.Value})
		}
	}
	return fmt.Errorf("invalid operation between %s and %s", left.Type(), right.Type())
}

func (vm *VM) comparison(op code.Opcode) error {
	right := vm.pop()
	left := vm.pop()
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
			}
			return vm.push(boolToObj(res))
		}
	}
	if l, ok := left.(*object.String); ok {
		if r, ok := right.(*object.String); ok {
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
			}
			return vm.push(boolToObj(res))
		}
	}
	switch op {
	case code.OpEqual:
		return vm.push(boolToObj(left == right))
	case code.OpNotEqual:
		return vm.push(boolToObj(left != right))
	}
	return fmt.Errorf("invalid comparison between %s and %s", left.Type(), right.Type())
}

func (vm *VM) mapKey(o object.Object) (string, error) {
	s, ok := o.(*object.String)
	if !ok {
		return "", fmt.Errorf("map key must be a string, got %s", o.Type())
	}
	return s.Value, nil
}

// indexValue accède à un élément de tableau ou à un caractère de chaîne.
func indexValue(left, index object.Object) (object.Object, error) {
	idx, ok := index.(*object.Integer)
	if !ok {
		return nil, fmt.Errorf("index must be an integer, got %s", index.Type())
	}
	switch l := left.(type) {
	case *object.Array:
		if idx.Value < 0 || idx.Value >= int64(len(l.Elements)) {
			return nil, fmt.Errorf("index out of bounds: %d (size %d)", idx.Value, len(l.Elements))
		}
		return l.Elements[idx.Value], nil
	case *object.String:
		r := []rune(l.Value)
		if idx.Value < 0 || idx.Value >= int64(len(r)) {
			return nil, fmt.Errorf("index out of bounds: %d (length %d)", idx.Value, len(r))
		}
		return &object.String{Value: string(r[idx.Value])}, nil
	default:
		return nil, fmt.Errorf("cannot index %s", left.Type())
	}
}

// sliceValue renvoie la sous-partie [start, end[ d'un tableau ou d'une chaîne.
func sliceValue(coll, start, end object.Object) (object.Object, error) {
	s, ok1 := start.(*object.Integer)
	e, ok2 := end.(*object.Integer)
	if !ok1 || !ok2 {
		return nil, fmt.Errorf("slice: start and end must be integers")
	}
	clamp := func(i int64, n int) int {
		if i < 0 {
			return 0
		}
		if i > int64(n) {
			return n
		}
		return int(i)
	}
	switch v := coll.(type) {
	case *object.Array:
		a, b := clamp(s.Value, len(v.Elements)), clamp(e.Value, len(v.Elements))
		if a > b {
			a = b
		}
		out := make([]object.Object, b-a)
		copy(out, v.Elements[a:b])
		return &object.Array{Elements: out}, nil
	case *object.String:
		r := []rune(v.Value)
		a, b := clamp(s.Value, len(r)), clamp(e.Value, len(r))
		if a > b {
			a = b
		}
		return &object.String{Value: string(r[a:b])}, nil
	default:
		return nil, fmt.Errorf("slice does not accept %s", coll.Type())
	}
}

func boolToObj(b bool) *object.Boolean {
	if b {
		return True
	}
	return False
}

func isTruthy(o object.Object) bool {
	switch v := o.(type) {
	case *object.Boolean:
		return v.Value
	case *object.Null:
		return false
	case *object.Integer:
		return v.Value != 0
	default:
		return true
	}
}
