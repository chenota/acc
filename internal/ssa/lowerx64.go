package ssa

import "github.com/chenota/acc/internal/types"

func lowerBlockX64(b *Block) {
	if b.Kind != BlockIf {
		return
	}

	lowerBranch(b)
	if !b.Control[0].Type.IsFlags() {
		// a bool holds when it's nonzero
		test := b.Func.appendValue(OpX64TEST, types.Flags(), b)
		test.setArgs(b.Control[0])
		branchOnFlags(b, test, CondNE)
	}
}

func lowerValueX64(v *Value) {
	switch v.Op {
	case OpAdd:
		v.Op = OpX64ADD
	case OpSubtract:
		v.Op = OpX64SUB
	case OpMultiply:
		v.Op = OpX64IMUL
	case OpDivide:
		// widen narrow divides to 32 bits to support wrapping
		x64ExtendNarrowArgs(v)
		v.Op = OpX64IDIV
		if v.Type.IsUnsigned() {
			v.Op = OpX64DIV
		}
	case OpBitAnd:
		v.Op = OpX64AND
	case OpBitOr:
		v.Op = OpX64OR
	case OpBitXor:
		v.Op = OpX64XOR
	case OpShl:
		lowerShift(v, OpX64SHL, OpX64SHLconst, OpX64ANDconst)
	case OpShr:
		// there are byte and word shifts, so a narrow value doesn't need extending
		if v.Type.IsUnsigned() {
			lowerShift(v, OpX64SHR, OpX64SHRconst, OpX64ANDconst)
		} else {
			lowerShift(v, OpX64SAR, OpX64SARconst, OpX64ANDconst)
		}
	case OpNegate:
		v.Op = OpX64NEG
	case OpBitNot:
		v.Op = OpX64NOT
	case OpConvert:
		// a narrowing conversion reads its operand as is, since upper bits are ignored
		v.Op = OpCopy
		if v.Type.Size() > v.Args[0].Type.Size() {
			v.Op = x64Extension(v.Args[0].Type)
		}
	case OpNot:
		v.Op = OpX64XORconst
		v.setConst(1)
	case OpEqual, OpNotEqual, OpLess, OpLessEqual, OpGreater, OpGreaterEqual:
		lowerComparison(v, OpX64CMP, OpX64SETcc)
	case OpLiteral, OpConstBool:
		// a bool is just its 0 or 1 once it's in a register
		v.Op = OpX64MOVconst
	case OpLoad:
		v.Op = OpX64MOVload
	case OpStore:
		v.Op = OpX64MOVstore
	case OpLocalAddr:
		v.Op = OpX64LEAQslot
	case OpFieldAddr:
		v.Op = OpX64LEAQ
	case OpLabelAddr:
		v.Op = OpX64LEAQrip
	case OpStaticCall:
		v.Op = OpX64CALLstatic
	case OpClosureCall:
		v.Op = OpX64CALLclosure
	case OpTerminate:
		v.Op = OpX64UD2
	}
}

// x64ExtendNarrowArgs widens each of v's integer operands narrower than a long to a long by its signedness
func x64ExtendNarrowArgs(v *Value) {
	for i, arg := range v.Args {
		if !arg.Type.IsConcreteNumeric() || arg.Type.Size() >= 4 {
			continue
		}

		t := types.Int32()
		if arg.Type.IsUnsigned() {
			t = types.Uint32()
		}

		ext := v.Block.Func.insertValueBefore(v, x64Extension(arg.Type), t, v.Block)
		ext.setArgs(arg)
		v.setArg(i, ext)
	}
}

// x64Extension is the op that widens a value of integer type t by t's signedness
func x64Extension(t *types.Type) Op {
	if t.IsUnsigned() && t.Size() == 4 {
		// nothing zero-extends a long, since a long move already clears the upper half
		return OpX64MOVLQZX
	}
	if t.IsUnsigned() {
		return OpX64MOVZX
	}
	return OpX64MOVSX
}
