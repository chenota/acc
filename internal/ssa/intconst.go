package ssa

import (
	"math/big"

	"github.com/chenota/acc/internal/types"
)

// fitInt wraps n to the width of the integer type t
func fitInt(t *types.Type, n int64) int64 {
	shift := 64 - 8*t.Size()
	if t.IsUnsigned() {
		return int64(uint64(n) << shift >> shift)
	}
	return n << shift >> shift
}

// lowBits is the low 64 bits of n in two's complement
func lowBits(n *big.Int) int64 {
	if n.IsInt64() {
		return n.Int64()
	}
	return int64(n.Uint64())
}
