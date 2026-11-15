package ssa

import "github.com/chenota/acc/internal/types"

func lowerBlockX64(b *Block) {
	if !b.branchesOnBool() {
		return
	}

	lowerBranch(b)
	if b.branchesOnBool() {
		cond := CondNE
		if b.Kind == BlockIfNot {
			cond = CondEQ
		}
		test := b.Func.appendValue(OpX64TEST, types.Flags(), b)
		test.setArgs(b.Control[0])
		branchOnFlags(b, test, cond)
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
		v.Op = OpX64IDIV
	case OpNegate:
		v.Op = OpX64NEG
	case OpNot:
		v.Op = OpX64XORconst
		v.Value = int32(1)
	case OpEqual, OpNotEqual, OpLess, OpLessEqual, OpGreater, OpGreaterEqual:
		lowerComparison(v, OpX64CMP, OpX64SETcc)
	case OpLiteral:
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
	case OpTermiante:
		v.Op = OpX64UD2
	}
}
