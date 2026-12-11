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
	case OpNegate:
		v.Op = OpARM64NEG
	case OpConvert:
		lowerNarrowingConvert(v)
	case OpNot:
		v.Op = OpARM64EORconst
		v.Value = int64(1)
	case OpEqual, OpNotEqual, OpLess, OpLessEqual, OpGreater, OpGreaterEqual:
		// nothing narrower than a word has a register, so a narrow compare has to fill the word it compares
		arm64ExtendNarrowArgs(v)
		lowerComparison(v, OpARM64CMP, OpARM64CSET)
	case OpLiteral:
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
	case OpTermiante:
		v.Op = OpARM64BRK
	}
}

// arm64ExtendNarrowArgs widens each of v's byte and halfword integer operands to a word by its signedness
func arm64ExtendNarrowArgs(v *Value) {
	for i, arg := range v.Args {
		if !arg.Type.IsConcreteNumeric() {
			continue
		}

		var op Op
		switch arg.Type.Size() {
		case 1:
			op = OpARM64SXTB
			if arg.Type.IsUnsigned() {
				op = OpARM64UXTB
			}
		case 2:
			op = OpARM64SXTH
			if arg.Type.IsUnsigned() {
				op = OpARM64UXTH
			}
		default:
			continue
		}

		t := types.Int32()
		if arg.Type.IsUnsigned() {
			t = types.Uint32()
		}

		ext := v.Block.Func.insertValueBefore(v, op, t, v.Block)
		ext.setArgs(arg)
		v.setArg(i, ext)
	}
}
