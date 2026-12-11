package ssa

import "github.com/chenota/acc/internal/types"

func unaryFold(f *Func) error {
	for v := range f.OrderedValues() {
		if !v.IsUnaryOp() {
			continue
		}

		sub := v.Args[0]

		if !sub.IsConstant() {
			continue
		}

		foldedVal, ok := evaluateUop(v.Op, v.Type, sub.Value)
		if !ok {
			continue
		}

		constOp := f.newValue(OpLiteral, v.Type, v.Block)
		constOp.Value = foldedVal

		// replace the top-level value with the new constant
		f.replaceValue(v, constOp)
		f.removeIfDead(sub)
	}

	return nil
}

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
