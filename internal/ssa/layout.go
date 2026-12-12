package ssa

import "slices"

// layoutBlocks puts f's blocks in reverse post-order and splits between the epilogue
func layoutBlocks(f *Func) error {
	var runs, stops []*Block
	for b := range f.OrderedBlocks() {
		if b.Kind == BlockTerminate {
			stops = append(stops, b)
		} else {
			runs = append(runs, b)
		}
	}

	f.Blocks = append(runs, stops...)
	f.pastEpilogue = len(stops)

	return nil
}

// SplitAtEpilogue divides Blocks around the epilogue
func (f *Func) SplitAtEpilogue() (before, after []*Block) {
	i := len(f.Blocks) - f.pastEpilogue
	return f.Blocks[:i], f.Blocks[i:]
}

// layoutFrame drops the slots no value names any more and gives the survivors a home in the stack frame.
func layoutFrame(f *Func) error {
	f.Slots = namedSlots(f)

	// widest slots first
	slices.SortStableFunc(f.Slots, func(a, b *Slot) int {
		return b.Type.Size() - a.Type.Size()
	})

	// start locals below callee-saved reigsters
	offset := f.savedRegBytes()
	for _, s := range f.Slots {
		offset = roundUp(offset+s.Type.Size(), s.Type.Align())
		s.Loc = f.frameLoc(-offset)
	}

	return nil
}

// namedSlots returns the slots some value still reads or writes
func namedSlots(f *Func) []*Slot {
	named := make(map[*Slot]struct{})
	for v := range f.UnorderedValues() {
		if s := v.maybeSlot(); s != nil {
			named[s] = struct{}{}
		}
	}

	var live []*Slot
	for _, s := range f.Slots {
		if _, ok := named[s]; ok {
			live = append(live, s)
		}
	}
	return live
}
