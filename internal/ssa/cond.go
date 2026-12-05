package ssa

type Cond int

const (
	CondNone Cond = iota
	CondEQ        // equal
	CondNE        // not equal
	CondLT        // signed less
	CondLE        // signed less or equal
	CondGT        // signed greater
	CondGE        // signed greater or equal
	CondULT       // unsigned less
	CondULE       // unsigned less or equal
	CondUGT       // unsigned greater
	CondUGE       // unsigned greater or equal
)

func (c Cond) Inverse() Cond {
	switch c {
	case CondEQ:
		return CondNE
	case CondNE:
		return CondEQ
	case CondLT:
		return CondGE
	case CondGE:
		return CondLT
	case CondLE:
		return CondGT
	case CondGT:
		return CondLE
	case CondULT:
		return CondUGE
	case CondUGE:
		return CondULT
	case CondULE:
		return CondUGT
	case CondUGT:
		return CondULE
	}
	return CondNone
}

// Unsigned is c for comparing operands as unsigned
func (c Cond) Unsigned() Cond {
	switch c {
	case CondLT:
		return CondULT
	case CondLE:
		return CondULE
	case CondGT:
		return CondUGT
	case CondGE:
		return CondUGE
	}
	return c
}
