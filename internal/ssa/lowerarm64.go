package ssa

import "github.com/chenota/acc/internal/types"

func lowerBlockARM64(b *Block) {
	// any other bool stays put, since cbz and cbnz branch on its register directly
	if b.Kind == BlockIf {
		lowerBranch(b)
	}
}

func lowerValueARM64(v *Value) {
	switch v.Op {
	case OpAdd:
		v.Op = OpARM64ADD
	case OpSubtract:
		v.Op = OpARM64SUB
	case OpMultiply:
		v.Op = OpARM64MUL
	case OpDivide:
		// nothing narrower than a word has a register, so a narrow divide has to fill the word it runs in
		arm64ExtendNarrowArgs(v)
		v.Op = OpARM64SDIV
		if v.Type.IsUnsigned() {
			v.Op = OpARM64UDIV
		}
	case OpBitAnd:
		v.Op = OpARM64AND
	case OpBitOr:
		v.Op = OpARM64ORR
	case OpBitXor:
		v.Op = OpARM64EOR
	case OpShl:
		lowerShift(v, OpARM64LSL, OpARM64LSLconst, OpARM64ANDconst)
	case OpShr:
		// nothing narrower than a word has a register, so the bits shifted in have to come from filling the word
		arm64ExtendNarrowArg(v, 0)
		if v.Type.IsUnsigned() {
			lowerShift(v, OpARM64LSR, OpARM64LSRconst, OpARM64ANDconst)
		} else {
			lowerShift(v, OpARM64ASR, OpARM64ASRconst, OpARM64ANDconst)
		}
	case OpNegate:
		v.Op = OpARM64NEG
	case OpBitNot:
		v.Op = OpARM64MVN
	case OpConvert:
		// a narrowing conversion reads its operand as is, since upper bits are ignored
		v.Op = OpCopy
		if v.Type.Size() > v.Args[0].Type.Size() {
			v.Op = arm64Extension(v.Args[0].Type)
		}
	case OpNot:
		v.Op = OpARM64EORconst
		v.setConst(1)
	case OpEqual, OpNotEqual, OpLess, OpLessEqual, OpGreater, OpGreaterEqual:
		// nothing narrower than a word has a register, so a narrow compare has to fill the word it compares
		arm64ExtendNarrowArgs(v)
		lowerComparison(v, OpARM64CMP, OpARM64CSET)
	case OpLiteral, OpConstBool:
		// a bool is just its 0 or 1 once it's in a register
		v.Op = OpARM64MOVconst
	case OpLoad:
		v.Op = OpARM64LDR
	case OpStore:
		v.Op = OpARM64STR
	case OpLocalAddr:
		v.Op = OpARM64ADDslot
	case OpFieldAddr:
		v.Op = OpARM64ADDconst
	case OpLabelAddr:
		v.Op = OpARM64ADRP
	case OpStaticCall:
		v.Op = OpARM64BL
	case OpClosureCall:
		v.Op = OpARM64BLR
	case OpTerminate:
		v.Op = OpARM64BRK
	}
}

// arm64ExtendNarrowArgs widens each of v's byte and halfword integer operands to a word by its signedness
func arm64ExtendNarrowArgs(v *Value) {
	for i := range v.Args {
		arm64ExtendNarrowArg(v, i)
	}
}

// arm64ExtendNarrowArg widens v's ith operand to a word by its signedness, if it's a byte or halfword integer
func arm64ExtendNarrowArg(v *Value, i int) {
	arg := v.Args[i]
	if !arg.Type.IsConcreteNumeric() || arg.Type.Size() >= 4 {
		return
	}

	t := types.Int32()
	if arg.Type.IsUnsigned() {
		t = types.Uint32()
	}

	ext := v.Block.Func.insertValueBefore(v, arm64Extension(arg.Type), t, v.Block)
	ext.setArgs(arg)
	v.setArg(i, ext)
}

// arm64Extension is the op that widens a value of integer type t
func arm64Extension(t *types.Type) Op {
	unsigned := t.IsUnsigned()
	switch {
	case t.Size() == 1 && unsigned:
		return OpARM64UXTB
	case t.Size() == 1:
		return OpARM64SXTB
	case t.Size() == 2 && unsigned:
		return OpARM64UXTH
	case t.Size() == 2:
		return OpARM64SXTH
	case unsigned:
		return OpARM64UXTW
	default:
		return OpARM64SXTW
	}
}
