package forge

import "fmt"

// Verify after edges, instruction encodings and reachability are checked.
// A descriptor has a single static initialization site. Frame views and
// private call results can repeat that site: returned backing belongs to the
// caller's arena, so an earlier copied element or alias stays live.
// verifyEpochs checks per-activation initialization for epoch-owned sites.
// Uses in other blocks must be unreachable when its allocation block is
// removed. Uses in the same block must follow the allocation instruction.
func (f Flow) verifySliceLifetimes() error {
	if f.Slices == 0 {
		return nil
	}
	type site struct{ block, inst int }
	var sites [8]site
	for j := range sites[:f.Slices] {
		sites[j].block = -1
	}
	var incoming uint8
	for _, id := range f.SliceParams {
		incoming |= 1 << id
	}
	scratch := func(id int) bool { return f.SliceScratch&(1<<id) != 0 }
	if f.SliceScratch&incoming != 0 {
		return fmt.Errorf("local byte scratch cannot be a borrowed descriptor")
	}
	for id := 0; id < f.Slices; id++ {
		if scratch(id) && f.SliceOwners[id] != 0 {
			return fmt.Errorf("local byte scratch needs a root owner")
		}
	}
	for id, b := range f.Blocks {
		for j, v := range b.Values {
			outputs := [maxPrivateSliceResults]int{}
			if v.Op == AllocSlice || v.Op == SplitText || v.Op == InitSliceView || v.Op == InitEmptySlice {
				outputs[0] = int(v.Imm) + 1
			} else if v.Op == Call {
				outputs = b.Calls[j].sliceOutputs()
			}
			for _, output := range outputs {
				if output == 0 {
					continue
				}
				descriptor := output - 1
				if f.SliceInitViews&(1<<descriptor) != 0 &&
					(v.Op != AllocSlice || f.SliceOwners[descriptor] != 0) {
					return fmt.Errorf("adopted field requires its own direct root allocation")
				}
				if scratch(descriptor) && v.Op != AllocSlice {
					return fmt.Errorf("local byte scratch needs a direct allocation")
				}
				if incoming&(1<<descriptor) != 0 {
					return fmt.Errorf("cannot allocate incoming slice %d", descriptor)
				}
				if sites[descriptor].block >= 0 {
					return fmt.Errorf("slice %d has multiple allocation sites", descriptor)
				}
				sites[descriptor] = site{id, j}
			}
		}
	}
	walk := func(start, skip int, fromSuccessors bool) graphBits {
		var seen graphBits
		var queue [maxNativeBlocks]int
		size := 0
		if skip >= 0 {
			seen.add(skip)
		}
		add := func(id int) {
			if !seen.has(id) {
				seen.add(id)
				queue[size] = id
				size++
			}
		}
		successors := func(from int) {
			term := f.Blocks[from].End
			if term.Op == Jump || term.Op == Branch {
				add(term.Yes.To)
			}
			if term.Op == Branch {
				add(term.No.To)
			}
		}
		if fromSuccessors {
			successors(start)
		} else {
			add(start)
		}
		for i := 0; i < size; i++ {
			successors(queue[i])
		}
		return seen
	}
	var bypass [8]graphBits
	for id, alloc := range sites[:f.Slices] {
		if incoming&(1<<id) != 0 {
			continue
		}
		if alloc.block < 0 {
			return fmt.Errorf("slice %d lacks an allocation site", id)
		}
		if f.SliceOwners[id] != 0 {
			continue
		}
		op := f.Blocks[alloc.block].Values[alloc.inst].Op
		if !scratch(id) && (op == AllocSlice || op == SplitText) && walk(alloc.block, -1, true).has(alloc.block) {
			return fmt.Errorf("slice %d allocation cannot be revisited in a loop", id)
		}
		bypass[id] = walk(0, alloc.block, false)
	}
	for id, b := range f.Blocks {
		for j, v := range b.Values {
			check := func(descriptor int) error {
				if f.SliceOwners[descriptor] != 0 || incoming&(1<<descriptor) != 0 {
					return nil
				}
				alloc := sites[descriptor]
				before := id == alloc.block && j < alloc.inst
				otherPath := id != alloc.block && bypass[descriptor].has(id)
				if before || otherPath {
					return fmt.Errorf("block %d value %d: slice %d used before allocation", id, j, descriptor)
				}
				return nil
			}
			switch v.Op {
			case LenSlice, CheckSliceIndex, LoadSliceElement, StoreSliceElement, LoadTextSliceElement, StoreTextSliceElement, JoinText:
				if err := check(int(v.Imm)); err != nil {
					return err
				}
			case BytesToText:
				if err := check(v.B); err != nil {
					return err
				}
			case InitSliceView, RebindSliceView:
				if scratch(v.A) || scratch(int(v.Imm)) {
					return fmt.Errorf("local byte scratch cannot escape through a view")
				}
				if err := check(v.A); err != nil {
					return err
				}
				if v.Op == RebindSliceView {
					if err := check(int(v.Imm)); err != nil {
						return err
					}
				}
			case Call:
				for _, descriptor := range b.Calls[j].Slices {
					if scratch(descriptor) {
						return fmt.Errorf("local byte scratch cannot escape through a call")
					}
					if err := check(descriptor); err != nil {
						return err
					}
				}
			}
		}
		if f.SliceResult != 0 && b.End.Op == Ret {
			for _, output := range [...]int{b.End.Value + 1, b.End.Slice2, b.End.Slice3, b.End.Slice4} {
				if output == 0 {
					continue
				}
				descriptor := output - 1
				if scratch(descriptor) {
					return fmt.Errorf("local byte scratch cannot escape as a returned slice")
				}
				alloc := sites[descriptor]
				if id != alloc.block && bypass[descriptor].has(id) {
					return fmt.Errorf("block %d: returned slice has no dominating allocation", id)
				}
			}
		}
	}
	return nil
}
