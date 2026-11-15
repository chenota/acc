package ssa

import (
	"fmt"

	"github.com/chenota/acc/internal/buildcfg"
	"github.com/chenota/acc/internal/types"
)

// lowerValue rewrites v into its target's machine ops
type lowerValue func(v *Value)

// lower swaps every generic op with a machine form for that form on f's target
func lower(f *Func) error {
	rewrite, err := lowerValueFor(f.Target.Arch)
	if err != nil {
		return err
	}

	for v := range f.UnorderedValues() {
		rewrite(v)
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

// lowerComparison splits comparison v into a cmp followed by set
func lowerComparison(v *Value, cmp, set Op) {
	c := v.Block.Func.insertValueBefore(v, cmp, types.Flags(), v.Block)
	c.setArgs(v.Args...)
	v.setArgs(c)
	v.Op = set
}
