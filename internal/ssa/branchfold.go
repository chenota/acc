package ssa

// branchFold simplifies what branches decide on
func branchFold(f *Func) error {
	for _, b := range f.Blocks {
		// branching on a !x that nothing else reads is branching on x with the arms swapped, which lets x die at the branch
		for b.Kind == BlockIf && b.Control[0].Op == OpNot && f.useCount(b.Control[0]) == 1 {
			not := b.Control[0]
			b.setControl(not.Args[0])
			b.Successors[0], b.Successors[1] = b.Successors[1], b.Successors[0]
			f.removeIfDead(not)
		}
	}

	return nil
}
