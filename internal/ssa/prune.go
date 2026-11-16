package ssa

import "slices"

// pruneUnreachable drops the blocks control can never reach, along with the phi operands that flowed in from them
func pruneUnreachable(f *Func) error {
	reachable := make(map[*Block]struct{})
	for b := range f.OrderedBlocks() {
		reachable[b] = struct{}{}
	}

	dead := func(b *Block) bool {
		_, ok := reachable[b]
		return !ok
	}

	// a dead block's values and terminator stop reading the values they name
	for _, b := range f.Blocks {
		if !dead(b) {
			continue
		}
		for _, v := range b.Values {
			v.setArgs()
		}
		b.setControl()
	}

	f.Blocks = slices.DeleteFunc(f.Blocks, dead)

	// only predecessors can still name a dead block
	for _, b := range f.Blocks {
		for i := len(b.Predecessors) - 1; i >= 0; i-- {
			if dead(b.Predecessors[i]) {
				b.removePred(i)
			}
		}
	}

	// losing predecessors can leave a phi merging a single value
	for _, b := range f.Blocks {
		for _, phi := range slices.Clone(b.Values[:b.phiIndex()]) {
			// an earlier removal may have taken phi with it
			if b.indexOf(phi) >= 0 {
				f.removeTrivialPhi(phi)
			}
		}
	}

	return nil
}

// removeEdge drops the edge from b to s, along with the operand each of s's phis takes along it
func (b *Block) removeEdge(s *Block) {
	i := slices.Index(b.Successors, s)
	b.Successors = slices.Delete(b.Successors, i, i+1)
	s.removePred(slices.Index(s.Predecessors, b))
}

// removePred drops b's ith predecessor
func (b *Block) removePred(i int) {
	for _, phi := range b.Values[:b.phiIndex()] {
		phi.Args[i].users = removeOne(phi.Args[i].users, phi)
		phi.Args = slices.Delete(phi.Args, i, i+1)
	}
	b.Predecessors = slices.Delete(b.Predecessors, i, i+1)
}

// removeTrivialPhi replaces phi with the one value it merges besides itself
func (f *Func) removeTrivialPhi(phi *Value) {
	var same *Value
	for _, a := range phi.Args {
		if a == same || a == phi {
			continue
		}
		if same != nil {
			return
		}
		same = a
	}
	// only a block nothing reaches merges nothing but itself
	if same == nil {
		return
	}

	// removing phi lets go of its operands, so it no longer counts among its own users
	f.removeValue(phi)
	users := slices.Clone(phi.users)
	f.redirectUses(phi, same)

	for _, u := range users {
		if u.Op == OpPhi && u.Block.indexOf(u) >= 0 {
			f.removeTrivialPhi(u)
		}
	}
}
