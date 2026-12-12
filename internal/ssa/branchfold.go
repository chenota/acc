package ssa

// branchFold simplifies what branches decide on
func branchFold(f *Func) error {
	for {
		folded := false

		for _, b := range f.Blocks {
			// branching on a !x is branching on x with the arms swapped
			for b.Kind == BlockIf && b.Control[0].Op == OpNot && f.useCount(b.Control[0]) == 1 {
				not := b.Control[0]
				b.setControl(not.Args[0])
				b.swapArms()
				f.removeIfDead(not)
			}

			// a branch on a constant always goes the same way
			if b.Kind == BlockIf && b.Control[0].Op == OpConstBool {
				f.takeArm(b, b.Control[0].ConstBool())
				folded = true
			}
		}

		if !folded {
			return nil
		}

		// dropping what the skipped arms alone reached can settle a phi into a constant
		if err := pruneUnreachable(f); err != nil {
			return err
		}
	}
}

// takeArm turns branch b into a plain jump
func (f *Func) takeArm(b *Block, taken bool) {
	skip := b.Else()
	if !taken {
		skip = b.Then()
	}

	cond := b.Control[0]
	b.Kind = BlockPlain
	b.setControl()
	f.removeIfDead(cond)

	b.removeEdge(skip)
}
