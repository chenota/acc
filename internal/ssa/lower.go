package ssa

import (
	"fmt"

	"github.com/chenota/acc/internal/buildcfg"
	"github.com/chenota/acc/internal/types"
)

type lowerValue func(v *Value)
type lowerBlock func(b *Block)

// lower swaps every generic op and block with a machine form for that form on f's target
func lower(f *Func) error {
	rewriteValue, rewriteBlock, err := lowerFor(f.Target.Arch)
	if err != nil {
		return err
	}

	for v := range f.UnorderedValues() {
		rewriteValue(v)
	}

	// every comparison is a compare and a read of its flags by now, so a branch can read the flags itself
	for _, b := range f.Blocks {
		rewriteBlock(b)
	}

	return nil
}

func lowerFor(arch buildcfg.Arch) (lowerValue, lowerBlock, error) {
	switch arch {
	case buildcfg.ArchX64:
		return lowerValueX64, lowerBlockX64, nil
	case buildcfg.ArchARM64:
		return lowerValueARM64, lowerBlockARM64, nil
	}
	return nil, nil, fmt.Errorf("no lowering rules for %s", arch)
}

func lowerComparison(v *Value, cmp, set Op) {
	// pick cond based on op and signedness
	cond := v.Op.info().cond
	if v.Args[0].Type.IsUnsigned() {
		cond = cond.Unsigned()
	}

	c := v.Block.Func.insertValueBefore(v, cmp, types.Flags(), v.Block)
	c.setArgs(v.Args...)
	v.setArgs(c)
	v.Value = cond
	v.Op = set
}

// lowerNarrowingConvert turns a narrowing conversion into a copy
func lowerNarrowingConvert(v *Value) {
	if v.Type.Size() <= v.Args[0].Type.Size() {
		v.Op = OpCopy
	}
}

func lowerBranch(b *Block) {
	set := b.Control[0]
	cond := set.Cond()
	if cond == CondNone || set.Block != b {
		return
	}

	cmp := set.Args[0]
	flags := cmp
	if !holdsFlagsToEnd(b, cmp) {
		// something overwrites the flags before b ends, so re-run comparison before the end of b
		flags = b.Func.appendValue(cmp.Op, cmp.Type, b)
		flags.setArgs(cmp.Args...)
	}

	branchOnFlags(b, flags, cond)
	b.Func.removeIfDead(set)
	b.Func.removeIfDead(cmp)
}

// branchOnFlags has b take its first successor when flags satisfy cond, and its second otherwise
func branchOnFlags(b *Block, flags *Value, cond Cond) {
	b.Cond = cond
	b.setControl(flags)
}

func holdsFlagsToEnd(b *Block, v *Value) bool {
	for _, u := range b.Values[b.indexOf(v)+1:] {
		if u.Type.IsFlags() || u.Op.info().clobberFlags {
			return false
		}
	}
	return true
}
