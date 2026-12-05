package ssa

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
		v.Op = OpARM64SDIV
		if v.Type.IsUnsigned() {
			v.Op = OpARM64UDIV
		}
	case OpNegate:
		v.Op = OpARM64NEG
	case OpNot:
		v.Op = OpARM64EORconst
		v.Value = int64(1)
	case OpEqual, OpNotEqual, OpLess, OpLessEqual, OpGreater, OpGreaterEqual:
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
