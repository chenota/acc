package ssa

// branchFold simplifies what branches decide on
func branchFold(f *Func) error {
	for _, b := range f.Blocks {
		// branching on a !x that nothing else reads lets x die at the branch
		for b.branchesOnBool() && b.Control[0].Op == OpNot && f.useCount(b.Control[0]) == 1 {
			not := b.Control[0]
			b.setControl(not.Args[0])
			if b.Kind == BlockIf {
				b.Kind = BlockIfNot
			} else {
				b.Kind = BlockIf
			}
			f.removeIfDead(not)
		}
	}

	return nil
}
