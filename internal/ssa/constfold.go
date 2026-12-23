package ssa

import (
	"cmp"

	"github.com/chenota/acc/internal/types"
)

// constFold replaces unary and binary ops on constant operands with the constant they evaluate to.
func constFold(f *Func) error {
	for v := range f.OrderedValues() {
		if !allConstant(v.Args) {
			continue
		}

		var folded *Value
		switch v.Op {
		case OpNegate, OpConvert, OpNot, OpBitNot:
			folded = evaluateUop(v)
		case OpAdd, OpSubtract, OpMultiply, OpDivide, OpBitAnd, OpBitOr, OpBitXor, OpShl, OpShr, OpEqual, OpNotEqual, OpLess, OpLessEqual, OpGreater, OpGreaterEqual:
			folded = evaluateBop(v)
		}

		if folded == nil {
			continue
		}

		// replacing v releases its operands, which may leave them dead
		operands := v.Args
		f.replaceValue(v, folded)
		for _, a := range operands {
			f.removeIfDead(a)
		}
	}

	return nil
}

func allConstant(vals []*Value) bool {
	for _, v := range vals {
		if !v.IsConstant() {
			return false
		}
	}
	return true
}

// evaluateUop is the constant v folds to, or nil if it doesn't fold
func evaluateUop(v *Value) *Value {
	sub := v.Args[0]

	switch v.Op {
	case OpNegate:
		return literalFor(v, fitInt(v.Type, -sub.Const()))
	case OpConvert:
		// TODO: expand cast behavior as more types are added
		return literalFor(v, fitInt(v.Type, sub.Const()))
	case OpNot:
		return boolFor(v, !sub.ConstBool())
	case OpBitNot:
		return literalFor(v, fitInt(v.Type, ^sub.Const()))
	}

	return nil
}

// evaluateBop is the constant v folds to, or nil if it doesn't fold
func evaluateBop(v *Value) *Value {
	left, right := v.Args[0], v.Args[1]

	switch t := left.Type; {
	case t.IsConcreteNumeric():
		return evaluateIntBop(v, left.Const(), right.Const())
	case t.IsPointer():
		return evaluateEquality(v, left.Const() == right.Const())
	case t.IsBool():
		return evaluateEquality(v, left.ConstBool() == right.ConstBool())
	}

	return nil
}

func evaluateIntBop(v *Value, left, right int64) *Value {
	t := v.Args[0].Type
	if c, ok := evaluateArith(v.Op, t, left, right); ok {
		return literalFor(v, c)
	}

	order := cmp.Compare(left, right)
	if t.IsUnsigned() {
		order = cmp.Compare(uint64(left), uint64(right))
	}

	switch v.Op {
	case OpEqual:
		return boolFor(v, order == 0)
	case OpNotEqual:
		return boolFor(v, order != 0)
	case OpLess:
		return boolFor(v, order < 0)
	case OpLessEqual:
		return boolFor(v, order <= 0)
	case OpGreater:
		return boolFor(v, order > 0)
	case OpGreaterEqual:
		return boolFor(v, order >= 0)
	}

	return nil
}

func evaluateEquality(v *Value, equal bool) *Value {
	switch v.Op {
	case OpEqual:
		return boolFor(v, equal)
	case OpNotEqual:
		return boolFor(v, !equal)
	}

	return nil
}

// evaluateArith applies an arithmetic or bitwise op to two constants of the integer type t, wrapping to t's width.
func evaluateArith(op Op, t *types.Type, left, right int64) (int64, bool) {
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
			return 0, false
		case t.IsUnsigned():
			return fitInt(t, int64(uint64(left)/uint64(right))), true
		default:
			return fitInt(t, left/right), true
		}
	case OpBitAnd:
		return fitInt(t, left&right), true
	case OpBitOr:
		return fitInt(t, left|right), true
	case OpBitXor:
		return fitInt(t, left^right), true
	case OpShl:
		return fitInt(t, left<<(right&shiftMask(t))), true
	case OpShr:
		count := right & shiftMask(t)
		if t.IsUnsigned() {
			return fitInt(t, int64(uint64(left)>>count)), true
		}
		return fitInt(t, left>>count), true
	}

	return 0, false
}

func literalFor(v *Value, c int64) *Value {
	lit := v.Block.Func.newValue(OpLiteral, v.Type, v.Block)
	lit.setConst(c)
	return lit
}

func boolFor(v *Value, b bool) *Value {
	c := v.Block.Func.newValue(OpConstBool, v.Type, v.Block)
	c.setBool(b)
	return c
}
