package ssa

import (
	"slices"

	"github.com/chenota/acc/internal/types"
)

// heapify moves escaping slots off the frame, handing each one to the runtime allocator.
func heapify(f *Func) error {
	nearestDominators := f.nearestDominatingBlocks()
	for _, slot := range f.slotEscapes() {
		block := nearestDominators[slot]
		i := block.firstUse(slot)

		size := f.insertValueAt(i, OpLiteral, types.Int(), block)
		size.setConst(int64(slot.Type.Size()))

		alloc := f.insertValueAt(i+1, OpStaticCall, types.Pointer(slot.Type), block)
		alloc.setFunc(Alloc)
		alloc.setArgs(size)

		// the call is the instruction, the pointer is the value it hands back
		heapPtr := f.insertValueAt(i+2, OpCallResult, types.Pointer(slot.Type), block)
		heapPtr.setIndex(0)
		heapPtr.setArgs(alloc)

		for v := range f.SlotValues(slot) {
			switch v.Op {
			case OpLocalAddr:
				// a field address keeps its offset, just from the new base
				if offset := v.Offset(); offset != 0 {
					v.reset(OpFieldAddr)
					v.setArgs(heapPtr)
					v.setOffset(offset)
					continue
				}
				// the slot's address is now whatever the allocation handed back
				f.redirectUses(v, heapPtr)
				f.removeValue(v)
			case OpStaticLoad:
				offset := v.Offset()
				v.reset(OpLoad)
				v.setArgs(heapPtr)
				v.setOffset(offset)
			case OpStaticStore:
				offset, val := v.Offset(), v.Args[0]
				v.reset(OpStore)
				v.setArgs(val, heapPtr)
				v.setOffset(offset)
			}
		}

		f.Slots = slices.DeleteFunc(f.Slots, func(s *Slot) bool { return s == slot })
	}

	return nil
}
