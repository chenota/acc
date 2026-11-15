package ssa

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
	case OpNegate:
		v.Op = OpARM64NEG
	case OpNot:
		v.Op = OpARM64EORconst
		v.Value = int32(1)
	case OpEqual:
		lowerComparison(v, OpARM64CMP, OpARM64CSETEQ)
	case OpNotEqual:
		lowerComparison(v, OpARM64CMP, OpARM64CSETNE)
	case OpLess:
		lowerComparison(v, OpARM64CMP, OpARM64CSETLT)
	case OpLessEqual:
		lowerComparison(v, OpARM64CMP, OpARM64CSETLE)
	case OpGreater:
		lowerComparison(v, OpARM64CMP, OpARM64CSETGT)
	case OpGreaterEqual:
		lowerComparison(v, OpARM64CMP, OpARM64CSETGE)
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
