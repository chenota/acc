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
	}
	return CondNone
}
