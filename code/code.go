// Package code définit le jeu d'instructions (bytecode) de la VM Zix :
// les opcodes, leur encodage binaire, et un désassembleur lisible.
package code

import (
	"bytes"
	"encoding/binary"
	"fmt"
)

// Instructions est un flux d'octets : des opcodes suivis de leurs opérandes.
type Instructions []byte

// Opcode est le code d'une opération (1 octet).
type Opcode byte

const (
	OpConstant     Opcode = iota // pousse constants[operande] sur la pile
	OpTrue                       // pousse true
	OpFalse                      // pousse false
	OpNull                       // pousse null
	OpAdd                        // a + b
	OpSub                        // a - b
	OpMul                        // a * b
	OpDiv                        // a / b
	OpMod                        // a % b
	OpEqual                      // a == b
	OpNotEqual                   // a != b
	OpGreater                    // a > b
	OpGreaterEqual               // a >= b
	OpMinus                      // -a
	OpBang                       // !a
	OpPop                        // dépile et jette (fin d'une instruction-expression)
	OpSetGlobal                  // globals[operande] = sommet dépilé
	OpGetGlobal                  // pousse globals[operande]
	OpJump                       // saut inconditionnel vers operande
	OpJumpFalse                  // dépile ; si faux, saute vers operande
	OpArray                      // construit un tableau des N valeurs du sommet
	OpPrint                      // affiche les N valeurs du sommet, pousse null
	OpGetLocal                   // pousse la variable locale d'index donné
	OpSetLocal                   // variable locale[operande] = sommet dépilé
	OpCall                       // appelle une fonction avec N arguments
	OpReturnValue                // retourne la valeur au sommet
	OpReturn                     // retourne sans valeur (null)
	OpIndex                      // pop index, pop collection, pousse l'élément
	OpLen                        // pop collection, pousse sa longueur
	OpPush                       // pop valeur, pop tableau, pousse un nouveau tableau
	OpSlice                      // pop fin, début, collection, pousse la sous-partie
	OpStruct                     // construit une structure (modèle = constante[operande])
	OpGetField                   // pop structure, pousse le champ (nom = constante[operande])
	OpSetField                   // pop valeur, pop structure, écrit le champ
	OpMap                        // pousse une map vide
	OpMapPut                     // pop valeur, clé, map ; écrit ; pousse null
	OpMapGet                     // pop clé, map ; pousse la valeur (ou null)
	OpMapHas                     // pop clé, map ; pousse un booléen
	OpMapKeys                    // pop map ; pousse le tableau des clés
	OpGetLocalPtr                // pousse un pointeur vers la variable locale[operande]
	OpGetGlobalPtr               // pousse un pointeur vers la globale[operande]
	OpDeref                      // pop pointeur, pousse la valeur pointée
	OpSetPtr                     // pop pointeur, pop valeur, écrit dans la case pointée

	OpLess          // a < b  (a évalué avant b, comme l'interpréteur)
	OpLessEqual     // a <= b
	OpSetIndex      // pop valeur, index, conteneur : conteneur[index] = valeur
	OpCallBuiltin   // appelle le builtin nommé constante[op1] avec op2 arguments
	OpGetBuiltin    // pousse le builtin nommé constante[op] (builtin utilisé comme valeur)
	OpClosure       // crée une closure : fonction constante[op1] + op2 cellules du sommet
	OpGetFree       // pousse la cellule capturée n° op de la closure courante
	OpNewCell       // pop v, pousse une cellule contenant v
	OpCellGet       // pop cellule, pousse son contenu
	OpCellSet       // pop cellule, pop valeur, écrit dans la cellule
	OpCellSetMaybe  // idem, mais écrit À TRAVERS si la cellule contient un emprunt
	OpCellPtr       // pop cellule, pousse un emprunt de son contenu (op = mutable)
	OpTry           // installe un gestionnaire d'erreurs (catch en position op)
	OpEndTry        // retire le gestionnaire courant
	OpJumpTrue      // dépile ; si vrai, saute vers op
	OpDerefIf       // pop v ; si v est un emprunt, pousse la valeur pointée, sinon v
	OpSetLocalMaybe // locale[op1] = sommet ; à travers l'emprunt si elle en contient un
)

// Definition décrit un opcode : son nom et la largeur (en octets) de chaque opérande.
type Definition struct {
	Name          string
	OperandWidths []int
}

var definitions = map[Opcode]*Definition{
	OpConstant:     {"OpConstant", []int{2}},
	OpTrue:         {"OpTrue", []int{}},
	OpFalse:        {"OpFalse", []int{}},
	OpNull:         {"OpNull", []int{}},
	OpAdd:          {"OpAdd", []int{}},
	OpSub:          {"OpSub", []int{}},
	OpMul:          {"OpMul", []int{}},
	OpDiv:          {"OpDiv", []int{}},
	OpMod:          {"OpMod", []int{}},
	OpEqual:        {"OpEqual", []int{}},
	OpNotEqual:     {"OpNotEqual", []int{}},
	OpGreater:      {"OpGreater", []int{}},
	OpGreaterEqual: {"OpGreaterEqual", []int{}},
	OpMinus:        {"OpMinus", []int{}},
	OpBang:         {"OpBang", []int{}},
	OpPop:          {"OpPop", []int{}},
	OpSetGlobal:    {"OpSetGlobal", []int{2}},
	OpGetGlobal:    {"OpGetGlobal", []int{2}},
	OpJump:         {"OpJump", []int{2}},
	OpJumpFalse:    {"OpJumpFalse", []int{2}},
	OpArray:        {"OpArray", []int{2}},
	OpPrint:        {"OpPrint", []int{1}},
	OpGetLocal:     {"OpGetLocal", []int{1}},
	OpSetLocal:     {"OpSetLocal", []int{1}},
	OpCall:         {"OpCall", []int{1, 2}}, // nombre d'arguments, nom appelé (constante ; NoName : aucun)
	OpReturnValue:  {"OpReturnValue", []int{}},
	OpReturn:       {"OpReturn", []int{}},
	OpIndex:        {"OpIndex", []int{}},
	OpLen:          {"OpLen", []int{}},
	OpPush:         {"OpPush", []int{}},
	OpSlice:        {"OpSlice", []int{}},
	OpStruct:       {"OpStruct", []int{2, 2}}, // modèle, ordre des champs du littéral
	OpGetField:     {"OpGetField", []int{2}},
	OpSetField:     {"OpSetField", []int{2}},
	OpMap:          {"OpMap", []int{}},
	OpMapPut:       {"OpMapPut", []int{}},
	OpMapGet:       {"OpMapGet", []int{}},
	OpMapHas:       {"OpMapHas", []int{}},
	OpMapKeys:      {"OpMapKeys", []int{}},
	OpGetLocalPtr:  {"OpGetLocalPtr", []int{1, 1}},  // index, mutable
	OpGetGlobalPtr: {"OpGetGlobalPtr", []int{2, 1}}, // index, mutable
	OpDeref:        {"OpDeref", []int{}},
	OpSetPtr:       {"OpSetPtr", []int{2}}, // nom (message d'erreur)

	OpLess:          {"OpLess", []int{}},
	OpLessEqual:     {"OpLessEqual", []int{}},
	OpSetIndex:      {"OpSetIndex", []int{}},
	OpCallBuiltin:   {"OpCallBuiltin", []int{2, 1}},
	OpGetBuiltin:    {"OpGetBuiltin", []int{2}},
	OpClosure:       {"OpClosure", []int{2, 1}},
	OpGetFree:       {"OpGetFree", []int{1}},
	OpNewCell:       {"OpNewCell", []int{}},
	OpCellGet:       {"OpCellGet", []int{}},
	OpCellSet:       {"OpCellSet", []int{}},
	OpCellSetMaybe:  {"OpCellSetMaybe", []int{2}},
	OpCellPtr:       {"OpCellPtr", []int{1}},
	OpTry:           {"OpTry", []int{2}},
	OpEndTry:        {"OpEndTry", []int{}},
	OpJumpTrue:      {"OpJumpTrue", []int{2}},
	OpDerefIf:       {"OpDerefIf", []int{}},
	OpSetLocalMaybe: {"OpSetLocalMaybe", []int{1, 2}},
}

// Lookup retrouve la définition d'un opcode.
func Lookup(op byte) (*Definition, error) {
	def, ok := definitions[Opcode(op)]
	if !ok {
		return nil, fmt.Errorf("undefined opcode %d", op)
	}
	return def, nil
}

// Make encode un opcode et ses opérandes en octets.
func Make(op Opcode, operands ...int) []byte {
	def, ok := definitions[op]
	if !ok {
		return []byte{}
	}
	length := 1
	for _, w := range def.OperandWidths {
		length += w
	}
	ins := make([]byte, length)
	ins[0] = byte(op)
	offset := 1
	for i, o := range operands {
		switch def.OperandWidths[i] {
		case 2:
			binary.BigEndian.PutUint16(ins[offset:], uint16(o))
		case 1:
			ins[offset] = byte(o)
		}
		offset += def.OperandWidths[i]
	}
	return ins
}

// ReadUint16 lit une opérande de 2 octets.
func ReadUint16(ins Instructions, pos int) uint16 { return binary.BigEndian.Uint16(ins[pos:]) }

// ReadUint8 lit une opérande de 1 octet.
func ReadUint8(ins Instructions, pos int) uint8 { return ins[pos] }

// PutUint16 réécrit une opérande de 2 octets (utilisé pour corriger les sauts).
func PutUint16(ins Instructions, pos int, v uint16) { binary.BigEndian.PutUint16(ins[pos:], v) }

// ReadOperands décode les opérandes d'une instruction ; renvoie aussi le nombre
// d'octets lus.
func ReadOperands(def *Definition, ins Instructions) ([]int, int) {
	operands := make([]int, len(def.OperandWidths))
	offset := 0
	for i, width := range def.OperandWidths {
		switch width {
		case 2:
			operands[i] = int(ReadUint16(ins, offset))
		case 1:
			operands[i] = int(ReadUint8(ins, offset))
		}
		offset += width
	}
	return operands, offset
}

// String désassemble le flux en texte lisible (une instruction par ligne).
func (ins Instructions) String() string {
	var out bytes.Buffer
	i := 0
	for i < len(ins) {
		def, err := Lookup(ins[i])
		if err != nil {
			fmt.Fprintf(&out, "%04d ERROR: %s\n", i, err)
			i++
			continue
		}
		operands, read := ReadOperands(def, ins[i+1:])
		fmt.Fprintf(&out, "%04d %s", i, def.Name)
		for _, o := range operands {
			fmt.Fprintf(&out, " %d", o)
		}
		fmt.Fprintln(&out)
		i += 1 + read
	}
	return out.String()
}

// NoName : opérande « nom » d'OpCall quand l'appelé n'a pas de nom (appel du
// résultat d'une expression, tâche de spawn).
const NoName = 0xFFFF

// ValueCall : nom d'OpCall pour l'appel d'une valeur calculée (adder(5)(10)).
const ValueCall = 0xFFFE
