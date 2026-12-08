package forge

import (
	"fmt"
	"math/bits"
)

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
	var edges [64]uint64
	for id, b := range f.Blocks {
		if b.End.Op == Jump || b.End.Op == Branch {
			edges[id] |= uint64(1) << b.End.Yes.To
		}
		if b.End.Op == Branch {
			edges[id] |= uint64(1) << b.End.No.To
		}
		for j, v := range b.Values {
			outputs := [maxPrivateSliceResults]int{}
			if v.Op == AllocSlice || v.Op == InitSliceView || v.Op == InitEmptySlice {
				outputs[0] = int(v.Imm) + 1
			} else if v.Op == Call {
				outputs = [...]int{b.Calls[j].SliceOut, b.Calls[j].SliceOut2, b.Calls[j].SliceOut3}
			}
			for _, output := range outputs {
				if output == 0 {
					continue
				}
				descriptor := output - 1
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
	reachable := func(next uint64, skip int) uint64 {
		var seen uint64
		if skip >= 0 {
			seen = uint64(1) << skip
		}
		for next&^seen != 0 {
			id := bits.TrailingZeros64(next &^ seen)
			seen |= uint64(1) << id
			next |= edges[id]
		}
		return seen
	}
	var bypass [8]uint64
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
		if f.Blocks[alloc.block].Values[alloc.inst].Op == AllocSlice && reachable(edges[alloc.block], -1)&(uint64(1)<<alloc.block) != 0 {
			return fmt.Errorf("slice %d allocation cannot be revisited in a loop", id)
		}
		bypass[id] = reachable(1, alloc.block)
	}
	for id, b := range f.Blocks {
		for j, v := range b.Values {
			check := func(descriptor int) error {
				if f.SliceOwners[descriptor] != 0 || incoming&(1<<descriptor) != 0 {
					return nil
				}
				alloc := sites[descriptor]
				before := id == alloc.block && j < alloc.inst
				otherPath := id != alloc.block && bypass[descriptor]&(uint64(1)<<id) != 0
				if before || otherPath {
					return fmt.Errorf("block %d value %d: slice %d used before allocation", id, j, descriptor)
				}
				return nil
			}
			switch v.Op {
			case LenSlice, CheckSliceIndex, LoadSliceElement, StoreSliceElement, LoadTextSliceElement, StoreTextSliceElement:
				if err := check(int(v.Imm)); err != nil {
					return err
				}
			case InitSliceView, RebindSliceView:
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
					if err := check(descriptor); err != nil {
						return err
					}
				}
			}
		}
		if f.SliceResult != 0 && b.End.Op == Ret {
			for _, output := range [...]int{b.End.Value + 1, b.End.Slice2, b.End.Slice3} {
				if output == 0 {
					continue
				}
				descriptor := output - 1
				alloc := sites[descriptor]
				if id != alloc.block && bypass[descriptor]&(uint64(1)<<id) != 0 {
					return fmt.Errorf("block %d: returned slice has no dominating allocation", id)
				}
			}
		}
	}
	return nil
}
