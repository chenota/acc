package ssa

import (
	"fmt"

	"github.com/chenota/acc/internal/target"
)

type Op int

const (
	OpUnknown Op = iota

	// high-level and target-agnostic ops

	OpLiteral
	OpConstBool
	OpLoad
	OpStaticLoad
	OpStore
	OpStaticStore
	OpAdd
	OpSubtract
	OpMultiply
	OpDivide
	OpBitAnd
	OpBitOr
	OpBitXor
	OpShl // the count wraps to the width of what's shifted
	OpShr // same count as OpShl, and fills with the sign bit when v is signed
	OpEqual
	OpNotEqual
	OpLess
	OpLessEqual
	OpGreater
	OpGreaterEqual
	OpNegate
	OpNot
	OpBitNot
	OpConvert
	OpCopy
	OpStaticCall
	OpParam      // incoming function argument - more of a placeholder for a location than an actual value in its own right
	OpResult     // outgoing function result - the mirror of OpParam
	OpCallResult // incoming call result
	OpLocalAddr
	OpFieldAddr
	OpClosurePtr // incoming environment pointer the caller left in the context register
	OpClosureCall
	OpUnit
	OpLabelAddr
	OpPhi
	OpTerminate // immediately terminates the program

	// x64 ops

	OpX64ADD
	OpX64SUB
	OpX64IMUL
	OpX64IDIV // signed divide
	OpX64DIV  // unsigned divide
	OpX64AND
	OpX64OR
	OpX64XOR
	OpX64ANDconst
	OpX64SHL
	OpX64SAR // arithmetic right shift
	OpX64SHR // logical right shift
	OpX64SHLconst
	OpX64SARconst
	OpX64SHRconst
	OpX64NEG
	OpX64NOT     // flips every bit
	OpX64MOVSX   // sign-extends its operand to v's width
	OpX64MOVZX   // zero-extends its operand to v's width
	OpX64MOVLQZX // zero-extends a long to a quad
	OpX64XORconst
	OpX64CMP   // compares its operands, leaving the outcome in the flags
	OpX64SETcc // true when the flags it reads satisfy Cond
	OpX64TEST  // ands its operand with itself, leaving whether it's zero in the flags
	OpX64MOVconst
	OpX64MOVload
	OpX64MOVstore
	OpX64LEAQslot
	OpX64LEAQ
	OpX64LEAQrip
	OpX64CALLstatic
	OpX64CALLclosure
	OpX64UD2

	// arm64 ops

	OpARM64ADD
	OpARM64SUB
	OpARM64MUL
	OpARM64SDIV // signed divide
	OpARM64UDIV // unsigned divide
	OpARM64AND
	OpARM64ORR
	OpARM64EOR
	OpARM64ANDconst
	OpARM64LSL
	OpARM64ASR // arithmetic right shift
	OpARM64LSR // logical right shift
	OpARM64LSLconst
	OpARM64ASRconst
	OpARM64LSRconst
	OpARM64NEG
	OpARM64MVN  // flips every bit
	OpARM64SXTB // sign-extends a byte to v's width
	OpARM64SXTH // sign-extends a halfword to v's width
	OpARM64UXTB // zero-extends a byte to v's width
	OpARM64UXTH // zero-extends a halfword to v's width
	OpARM64SXTW // sign-extends a word to a doubleword
	OpARM64UXTW // zero-extends a word to a doubleword
	OpARM64EORconst
	OpARM64CMP  // compares its operands, leaving the outcome in the flags
	OpARM64CSET // true when the flags it reads satisfy Cond
	OpARM64MOVconst
	OpARM64LDR
	OpARM64STR
	OpARM64ADDslot
	OpARM64ADDconst
	OpARM64ADRP // Func's address, as an adrp of its page plus an add of the rest
	OpARM64BL
	OpARM64BLR
	OpARM64BRK
)

type auxKind int

const (
	auxNone         auxKind = iota
	auxConst                // auxInt is a constant
	auxBool                 // auxInt is a bool, 0 or 1
	auxIndex                // auxInt is a parameter or result index
	auxOffset               // auxInt is a byte offset from the pointer operand
	auxSlotOffset           // aux is a frame slot and auxInt is a byte offset into it
	auxOptionalSlot         // aux is the slot the value waits in, if it has one
	auxFunc                 // aux is a function
	auxCond                 // auxInt is a Cond
)

func (k auxKind) String() string {
	switch k {
	case auxNone:
		return "none"
	case auxConst:
		return "const"
	case auxBool:
		return "bool"
	case auxIndex:
		return "index"
	case auxOffset:
		return "offset"
	case auxSlotOffset:
		return "slot+offset"
	case auxOptionalSlot:
		return "optional slot"
	case auxFunc:
		return "func"
	case auxCond:
		return "cond"
	}
	return fmt.Sprintf("auxKind(%d)", int(k))
}

const variadic = -1

// opInfo is a collection of properties of an operation
type opInfo struct {
	name string
	reg  regInfo

	args int     // how many operands it takes, or variadic
	aux  auxKind // what it keeps in a value's aux fields

	call             bool
	closureCall      bool // code pointer and environment come before its arguments
	rematerializable bool // can be recomputed rather than being spilled
	noResult         bool
	clobberFlags     bool
	store            bool // writes Stored, its first operand, to memory

	constant    bool
	associative bool

	cond Cond
}

var (
	rax = target.NewMask(target.RegA)
	rcx = target.NewMask(target.RegC)
	rdx = target.NewMask(target.RegD)

	// x64 divides take the dividend in rdx:rax and leave the quotient in rax and the remainder in rdx
	x64DivideRegs = regInfo{
		inputs:   []target.Mask{rax, anyReg.Without(rax.Union(rdx))},
		output:   rax,
		clobbers: rdx,
	}

	// x64 shifts by a register only take their count in cl
	x64ShiftRegs = regInfo{
		inputs:     []target.Mask{anyReg, rcx},
		twoAddress: true,
	}
)

var opcodeTable = [...]opInfo{
	OpUnknown: {name: "Unknown"},

	OpLiteral:      {name: "Literal", aux: auxConst, rematerializable: true, constant: true},
	OpConstBool:    {name: "ConstBool", aux: auxBool, rematerializable: true, constant: true},
	OpLoad:         {name: "Load", args: 1, aux: auxOffset},
	OpStaticLoad:   {name: "StaticLoad", aux: auxSlotOffset},
	OpStore:        {name: "Store", args: 2, aux: auxOffset, noResult: true, store: true},
	OpStaticStore:  {name: "StaticStore", args: 1, aux: auxSlotOffset, noResult: true, store: true},
	OpAdd:          {name: "Add", args: 2, associative: true},
	OpSubtract:     {name: "Subtract", args: 2},
	OpMultiply:     {name: "Multiply", args: 2, associative: true},
	OpDivide:       {name: "Divide", args: 2},
	OpBitAnd:       {name: "BitAnd", args: 2, associative: true},
	OpBitOr:        {name: "BitOr", args: 2, associative: true},
	OpBitXor:       {name: "BitXor", args: 2, associative: true},
	OpShl:          {name: "Shl", args: 2},
	OpShr:          {name: "Shr", args: 2},
	OpEqual:        {name: "Equal", args: 2, cond: CondEQ},
	OpNotEqual:     {name: "NotEqual", args: 2, cond: CondNE},
	OpLess:         {name: "Less", args: 2, cond: CondLT},
	OpLessEqual:    {name: "LessEqual", args: 2, cond: CondLE},
	OpGreater:      {name: "Greater", args: 2, cond: CondGT},
	OpGreaterEqual: {name: "GreaterEqual", args: 2, cond: CondGE},
	OpNegate:       {name: "Negate", args: 1},
	OpNot:          {name: "Not", args: 1},
	OpBitNot:       {name: "BitNot", args: 1},
	OpConvert:      {name: "Convert", args: 1},
	OpCopy:         {name: "Copy", args: 1},
	OpStaticCall:   {name: "StaticCall", args: variadic, aux: auxFunc, call: true, noResult: true},
	OpParam:        {name: "Param", aux: auxIndex},
	OpResult:       {name: "Result", args: 1, aux: auxIndex, noResult: true},
	OpCallResult:   {name: "CallResult", args: 1, aux: auxIndex},
	OpLocalAddr:    {name: "LocalAddr", aux: auxSlotOffset, rematerializable: true},
	OpFieldAddr:    {name: "FieldAddr", args: 1, aux: auxOffset},
	OpClosurePtr:   {name: "ClosurePtr"},
	OpClosureCall:  {name: "ClosureCall", args: variadic, call: true, closureCall: true, noResult: true},
	OpUnit:         {name: "Unit"},
	OpLabelAddr:    {name: "LabelAddr", aux: auxFunc, rematerializable: true},
	OpPhi:          {name: "Phi", args: variadic, aux: auxOptionalSlot},
	OpTerminate:    {name: "Terminate", noResult: true},

	OpX64ADD:  {name: "X64ADD", args: 2, reg: regInfo{twoAddress: true}, clobberFlags: true},
	OpX64SUB:  {name: "X64SUB", args: 2, reg: regInfo{twoAddress: true}, clobberFlags: true},
	OpX64IMUL: {name: "X64IMUL", args: 2, reg: regInfo{twoAddress: true}, clobberFlags: true},
	/*
		NOTE TO SELF:

		idiv divides rdx:rax by the divisor (arbitrary register), and leaves the quotient in rax and the remainder in rdx.
		In codegen, this makes it important to sign-extend rax into rdx before dividing.
	*/
	OpX64IDIV:        {name: "X64IDIV", args: 2, reg: x64DivideRegs, clobberFlags: true},
	OpX64DIV:         {name: "X64DIV", args: 2, reg: x64DivideRegs, clobberFlags: true},
	OpX64AND:         {name: "X64AND", args: 2, reg: regInfo{twoAddress: true}, clobberFlags: true},
	OpX64OR:          {name: "X64OR", args: 2, reg: regInfo{twoAddress: true}, clobberFlags: true},
	OpX64XOR:         {name: "X64XOR", args: 2, reg: regInfo{twoAddress: true}, clobberFlags: true},
	OpX64ANDconst:    {name: "X64ANDconst", args: 1, aux: auxConst, reg: regInfo{twoAddress: true}, clobberFlags: true},
	OpX64SHL:         {name: "X64SHL", args: 2, reg: x64ShiftRegs, clobberFlags: true},
	OpX64SAR:         {name: "X64SAR", args: 2, reg: x64ShiftRegs, clobberFlags: true},
	OpX64SHR:         {name: "X64SHR", args: 2, reg: x64ShiftRegs, clobberFlags: true},
	OpX64SHLconst:    {name: "X64SHLconst", args: 1, aux: auxConst, reg: regInfo{twoAddress: true}, clobberFlags: true},
	OpX64SARconst:    {name: "X64SARconst", args: 1, aux: auxConst, reg: regInfo{twoAddress: true}, clobberFlags: true},
	OpX64SHRconst:    {name: "X64SHRconst", args: 1, aux: auxConst, reg: regInfo{twoAddress: true}, clobberFlags: true},
	OpX64NEG:         {name: "X64NEG", args: 1, reg: regInfo{twoAddress: true}, clobberFlags: true},
	OpX64NOT:         {name: "X64NOT", args: 1, reg: regInfo{twoAddress: true}},
	OpX64MOVSX:       {name: "X64MOVSX", args: 1},
	OpX64MOVZX:       {name: "X64MOVZX", args: 1},
	OpX64MOVLQZX:     {name: "X64MOVLQZX", args: 1},
	OpX64XORconst:    {name: "X64XORconst", args: 1, aux: auxConst, reg: regInfo{twoAddress: true}, clobberFlags: true},
	OpX64CMP:         {name: "X64CMP", args: 2},
	OpX64SETcc:       {name: "X64SETcc", args: 1, aux: auxCond},
	OpX64TEST:        {name: "X64TEST", args: 1},
	OpX64MOVconst:    {name: "X64MOVconst", aux: auxConst, rematerializable: true, constant: true},
	OpX64MOVload:     {name: "X64MOVload", args: 1, aux: auxOffset},
	OpX64MOVstore:    {name: "X64MOVstore", args: 2, aux: auxOffset, noResult: true, store: true},
	OpX64LEAQslot:    {name: "X64LEAQslot", aux: auxSlotOffset, rematerializable: true},
	OpX64LEAQ:        {name: "X64LEAQ", args: 1, aux: auxOffset},
	OpX64LEAQrip:     {name: "X64LEAQrip", aux: auxFunc, rematerializable: true},
	OpX64CALLstatic:  {name: "X64CALLstatic", args: variadic, aux: auxFunc, call: true, noResult: true, clobberFlags: true},
	OpX64CALLclosure: {name: "X64CALLclosure", args: variadic, call: true, closureCall: true, noResult: true, clobberFlags: true},
	OpX64UD2:         {name: "X64UD2", noResult: true},

	OpARM64ADD:      {name: "ARM64ADD", args: 2},
	OpARM64SUB:      {name: "ARM64SUB", args: 2},
	OpARM64MUL:      {name: "ARM64MUL", args: 2},
	OpARM64SDIV:     {name: "ARM64SDIV", args: 2},
	OpARM64UDIV:     {name: "ARM64UDIV", args: 2},
	OpARM64AND:      {name: "ARM64AND", args: 2},
	OpARM64ORR:      {name: "ARM64ORR", args: 2},
	OpARM64EOR:      {name: "ARM64EOR", args: 2},
	OpARM64ANDconst: {name: "ARM64ANDconst", args: 1, aux: auxConst},
	OpARM64LSL:      {name: "ARM64LSL", args: 2},
	OpARM64ASR:      {name: "ARM64ASR", args: 2},
	OpARM64LSR:      {name: "ARM64LSR", args: 2},
	OpARM64LSLconst: {name: "ARM64LSLconst", args: 1, aux: auxConst},
	OpARM64ASRconst: {name: "ARM64ASRconst", args: 1, aux: auxConst},
	OpARM64LSRconst: {name: "ARM64LSRconst", args: 1, aux: auxConst},
	OpARM64NEG:      {name: "ARM64NEG", args: 1},
	OpARM64MVN:      {name: "ARM64MVN", args: 1},
	OpARM64SXTB:     {name: "ARM64SXTB", args: 1},
	OpARM64SXTH:     {name: "ARM64SXTH", args: 1},
	OpARM64UXTB:     {name: "ARM64UXTB", args: 1},
	OpARM64UXTH:     {name: "ARM64UXTH", args: 1},
	OpARM64SXTW:     {name: "ARM64SXTW", args: 1},
	OpARM64UXTW:     {name: "ARM64UXTW", args: 1},
	OpARM64EORconst: {name: "ARM64EORconst", args: 1, aux: auxConst},
	OpARM64CMP:      {name: "ARM64CMP", args: 2},
	OpARM64CSET:     {name: "ARM64CSET", args: 1, aux: auxCond},
	OpARM64MOVconst: {name: "ARM64MOVconst", aux: auxConst, rematerializable: true, constant: true},
	OpARM64LDR:      {name: "ARM64LDR", args: 1, aux: auxOffset},
	OpARM64STR:      {name: "ARM64STR", args: 2, aux: auxOffset, noResult: true, store: true},
	OpARM64ADDslot:  {name: "ARM64ADDslot", aux: auxSlotOffset, rematerializable: true},
	OpARM64ADDconst: {name: "ARM64ADDconst", args: 1, aux: auxOffset},
	OpARM64ADRP:     {name: "ARM64ADRP", aux: auxFunc, rematerializable: true},
	OpARM64BL:       {name: "ARM64BL", args: variadic, aux: auxFunc, call: true, noResult: true, clobberFlags: true},
	OpARM64BLR:      {name: "ARM64BLR", args: variadic, call: true, closureCall: true, noResult: true, clobberFlags: true},
	OpARM64BRK:      {name: "ARM64BRK", noResult: true},
}

func (o Op) info() *opInfo {
	return &opcodeTable[o]
}

func (o Op) String() string {
	return o.info().name
}

func (v *Value) IsCall() bool {
	return v.Op.info().call
}

func (v *Value) IsConstant() bool {
	return v.Op.info().constant
}

func (v *Value) IsAssociativeOp() bool {
	return v.Op.info().associative
}

func (v *Value) Rematerializable() bool {
	return v.Op.info().rematerializable
}

// NeedsRegister reports whether a value produces a result that occupies a physical register.
func (v *Value) NeedsRegister() bool {
	return !(v.Op.info().noResult || v.Type.IsSingleton() || v.Type.IsFlags())
}

func (v *Value) auxKind() auxKind {
	return v.Op.info().aux
}

func (v *Value) mustAux(kinds ...auxKind) {
	for _, k := range kinds {
		if v.auxKind() == k {
			return
		}
	}
	panic(fmt.Sprintf("v%d: op %s keeps %s aux, not %v", v.Id, v.Op, v.auxKind(), kinds))
}

func (v *Value) Const() int64 {
	v.mustAux(auxConst)
	return v.auxInt
}

func (v *Value) ConstBool() bool {
	v.mustAux(auxBool)
	return v.auxInt != 0
}

// Index is which parameter or result v stands for
func (v *Value) Index() int {
	v.mustAux(auxIndex)
	return int(v.auxInt)
}

// Offset is the byte offset v addresses from its slot or pointer operand
func (v *Value) Offset() int {
	v.mustAux(auxOffset, auxSlotOffset)
	return int(v.auxInt)
}

// Func is the function v calls or takes the address of
func (v *Value) Func() *Func {
	v.mustAux(auxFunc)
	return v.aux.(*Func)
}

func (v *Value) Slot() *Slot {
	v.mustAux(auxSlotOffset)
	return v.aux.(*Slot)
}

// maybeSlot is v's slot, or nil if it has none, including a phi that waits in a register
func (v *Value) maybeSlot() *Slot {
	s, _ := v.aux.(*Slot)
	return s
}

func (v *Value) Cond() Cond {
	v.mustAux(auxCond)
	return Cond(v.auxInt)
}

func (v *Value) setConst(c int64) {
	v.mustAux(auxConst)
	v.auxInt = c
}

func (v *Value) setBool(b bool) {
	v.mustAux(auxBool)
	v.auxInt = 0
	if b {
		v.auxInt = 1
	}
}

func (v *Value) setIndex(i int) {
	v.mustAux(auxIndex)
	v.auxInt = int64(i)
}

func (v *Value) setOffset(offset int) {
	v.mustAux(auxOffset, auxSlotOffset)
	v.auxInt = int64(offset)
}

func (v *Value) setSlot(s *Slot) {
	v.mustAux(auxSlotOffset, auxOptionalSlot)
	v.aux = s
}

func (v *Value) setFunc(f *Func) {
	v.mustAux(auxFunc)
	v.aux = f
}

func (v *Value) setCond(c Cond) {
	v.mustAux(auxCond)
	v.auxInt = int64(c)
}

func (v *Value) copyAux(a *Value) {
	v.mustAux(a.auxKind())
	v.aux, v.auxInt = a.aux, a.auxInt
}

func (v *Value) reset(op Op) {
	v.Op = op
	v.setArgs()
	v.aux = nil
	v.auxInt = 0
}

func (v *Value) must(ok bool, what string) {
	if !ok {
		panic(fmt.Sprintf("v%d: op %s is not %s", v.Id, v.Op, what))
	}
}

// Ptr is the pointer an offset op reads, writes, or addresses from
func (v *Value) Ptr() *Value {
	v.mustAux(auxOffset)
	if v.Op.info().store {
		return v.Args[1]
	}
	return v.Args[0]
}

func (v *Value) Stored() *Value {
	v.must(v.Op.info().store, "a store")
	return v.Args[0]
}

// Code is the code pointer a closure call jumps to
func (v *Value) Code() *Value {
	v.must(v.Op.info().closureCall, "a closure call")
	return v.Args[0]
}

func (v *Value) Env() *Value {
	switch {
	case v.Op.info().closureCall:
		return v.Args[1]
	case v.IsCall() && v.Func().hasEnv():
		return v.Args[0]
	}
	panic(fmt.Sprintf("v%d: op %s hands its callee no environment", v.Id, v.Op))
}

// CallArgs returns the operands of a call that are ABI arguments
func (v *Value) CallArgs() []*Value {
	switch {
	case v.Op.info().closureCall:
		return v.Args[2:] // code pointer and env come before arguments
	case v.Func().hasEnv():
		return v.Args[1:] // static call using environment; only environment comes before arguments
	}
	return v.Args
}

func (v *Value) Call() *Value {
	v.must(v.Op == OpCallResult, "a call result")
	return v.Args[0]
}

func (v *Value) setPtr(ptr *Value) {
	v.mustAux(auxOffset)
	v.must(!v.Op.info().store, "a load or an address")
	v.setArgs(ptr)
}

func (v *Value) setStore(val, ptr *Value) {
	v.mustAux(auxOffset)
	v.must(v.Op.info().store, "a store")
	v.setArgs(val, ptr)
}

// setStored sets what a slot store writes
func (v *Value) setStored(val *Value) {
	v.mustAux(auxSlotOffset)
	v.must(v.Op.info().store, "a store")
	v.setArgs(val)
}

// setStaticCall has v call f
func (v *Value) setStaticCall(f *Func, env *Value, args ...*Value) {
	v.must(v.IsCall() && !v.Op.info().closureCall, "a static call")
	if f.hasEnv() != (env != nil) {
		panic(fmt.Sprintf("v%d: %s takes an environment: %t, but is handed one: %t", v.Id, f.Name(), f.hasEnv(), env != nil))
	}

	v.setFunc(f)
	if env != nil {
		args = append([]*Value{env}, args...)
	}
	v.setArgs(args...)
}

func (v *Value) setClosureCall(code, env *Value, args ...*Value) {
	v.must(v.Op.info().closureCall, "a closure call")
	v.setArgs(append([]*Value{code, env}, args...)...)
}

func (v *Value) setCall(call *Value) {
	v.must(v.Op == OpCallResult, "a call result")
	v.setArgs(call)
}
