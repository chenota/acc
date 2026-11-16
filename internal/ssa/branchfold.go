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
				b.Successors[0], b.Successors[1] = b.Successors[1], b.Successors[0]
				f.removeIfDead(not)
			}

			// a branch on a constant always goes the same way
			if b.Kind == BlockIf && b.Control[0].Op == OpLiteral {
				if taken, ok := b.Control[0].Value.(bool); ok {
					f.takeArm(b, taken)
					folded = true
				}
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
	// Successors[0] is reached when the condition holds
	skip := b.Successors[1]
	if !taken {
		skip = b.Successors[0]
	}

	cond := b.Control[0]
	b.Kind = BlockPlain
	b.setControl()
	f.removeIfDead(cond)

	b.removeEdge(skip)
}
