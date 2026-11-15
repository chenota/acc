package ssa

import (
	"fmt"

	"github.com/chenota/acc/internal/buildcfg"
	"github.com/chenota/acc/internal/types"
)

type lowerValue func(v *Value)

// lower swaps every generic op and block with a machine form for that form on f's target
func lower(f *Func) error {
	rewrite, err := lowerValueFor(f.Target.Arch)
	if err != nil {
		return err
	}

	for v := range f.UnorderedValues() {
		rewrite(v)
	}

	// every comparison is a compare and a read of its flags by now, so a branch can read the flags itself
	for _, b := range f.Blocks {
		if b.Kind == BlockIf {
			lowerBranch(b)
		}
	}

	return nil
}

func lowerValueFor(arch buildcfg.Arch) (lowerValue, error) {
	switch arch {
	case buildcfg.ArchX64:
		return lowerValueX64, nil
	case buildcfg.ArchARM64:
		return lowerValueARM64, nil
	}
	return nil, fmt.Errorf("no lowering rules for %s", arch)
}

func lowerComparison(v *Value, cmp, set Op) {
	c := v.Block.Func.insertValueBefore(v, cmp, types.Flags(), v.Block)
	c.setArgs(v.Args...)
	v.setArgs(c)
	v.Value = v.Op.info().cond
	v.Op = set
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

	b.Kind = BlockIfFlags
	b.Cond = cond
	b.setControl(flags)
	b.Func.removeIfDead(set)
	b.Func.removeIfDead(cmp)
}

func holdsFlagsToEnd(b *Block, v *Value) bool {
	for _, u := range b.Values[b.indexOf(v)+1:] {
		if u.Type.IsFlags() || u.Op.info().clobberFlags {
			return false
		}
	}
	return true
}
