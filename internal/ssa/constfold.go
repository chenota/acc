package ssa

import (
	"cmp"

	"github.com/chenota/acc/internal/types"
)

// constFold replaces unary and binary ops on constant operands with the constant they evaluate to.
func constFold(f *Func) error {
	for v := range f.OrderedValues() {
		var (
			foldedVal any
			ok        bool
		)

		switch {
		case v.IsUnaryOp():
			sub := v.Args[0]
			if !sub.IsConstant() {
				continue
			}

			foldedVal, ok = evaluateUop(v.Op, v.Type, sub.Value)
		case v.IsBinaryOp() || v.IsComparison():
			left, right := v.Args[0], v.Args[1]
			if !(left.IsConstant() && right.IsConstant()) {
				continue
			}

			foldedVal, ok = evaluateBop(v.Op, left.Type, left.Value, right.Value)
		}

		if !ok {
			continue
		}

		constOp := f.newValue(OpLiteral, v.Type, v.Block)
		constOp.Value = foldedVal

		// replacing v releases its operands, which may leave them dead
		operands := v.Args
		f.replaceValue(v, constOp)
		for _, a := range operands {
			f.removeIfDead(a)
		}
	}

	return nil
}

// evaluateUop applies op to a constant operand, producing a constant of type t
func evaluateUop(op Op, t *types.Type, sub any) (any, bool) {
	switch {
	case t.IsConcreteNumeric():
		val := sub.(int64)

		switch op {
		case OpNegate:
			return fitInt(t, -val), true
		case OpConvert:
			// TODO: expand cast behavior as more types are added
			return fitInt(t, val), true
		}
	case types.Equal(t, types.Bool()):
		val := sub.(bool)

		switch op {
		case OpNot:
			return !val, true
		}
	}

	return nil, false
}

// evaluateBop applies op to two constant operands of type t
func evaluateBop(op Op, t *types.Type, left, right any) (any, bool) {
	switch {
	case t.IsConcreteNumeric():
		return evaluateIntBop(op, t, left.(int64), right.(int64))
	case t.IsPointer():
		leftVal := left.(int64)
		rightVal := right.(int64)

		switch op {
		case OpEqual:
			return leftVal == rightVal, true
		case OpNotEqual:
			return leftVal != rightVal, true
		}
	case t.IsBool():
		leftVal := left.(bool)
		rightVal := right.(bool)

		switch op {
		case OpEqual:
			return leftVal == rightVal, true
		case OpNotEqual:
			return leftVal != rightVal, true
		}
	}

	return nil, false
}

// evaluateIntBop applies op to two constants of the integer type t, wrapping arithmetic to t's width
func evaluateIntBop(op Op, t *types.Type, left, right int64) (any, bool) {
	order := cmp.Compare(left, right)
	if t.IsUnsigned() {
		order = cmp.Compare(uint64(left), uint64(right))
	}

	switch op {
	case OpAdd:
		return fitInt(t, left+right), true
	case OpSubtract:
		return fitInt(t, left-right), true
	case OpMultiply:
		return fitInt(t, left*right), true
	case OpDivide:
		switch {
		case right == 0:
			return nil, false
		case t.IsUnsigned():
			return fitInt(t, int64(uint64(left)/uint64(right))), true
		default:
			return fitInt(t, left/right), true
		}
	case OpEqual:
		return order == 0, true
	case OpNotEqual:
		return order != 0, true
	case OpLess:
		return order < 0, true
	case OpLessEqual:
		return order <= 0, true
	case OpGreater:
		return order > 0, true
	case OpGreaterEqual:
		return order >= 0, true
	}

	return nil, false
}
