package forge

import (
	"fmt"
	"math/bits"
)

// Verify after edges, instruction encodings and reachability are checked.
// A descriptor has a single allocation site. No path can revisit a root site;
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
	var edges [64]uint64
	for id, b := range f.Blocks {
		if b.End.Op != Ret {
			edges[id] |= uint64(1) << b.End.Yes.To
		}
		if b.End.Op == Branch {
			edges[id] |= uint64(1) << b.End.No.To
		}
		for j, v := range b.Values {
			if v.Op == AllocSlice {
				if sites[v.Imm].block >= 0 {
					return fmt.Errorf("slice %d has multiple allocation sites", v.Imm)
				}
				sites[v.Imm] = site{id, j}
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
		if alloc.block < 0 {
			return fmt.Errorf("slice %d lacks an allocation site", id)
		}
		if f.SliceOwners[id] != 0 {
			continue
		}
		if reachable(edges[alloc.block], -1)&(uint64(1)<<alloc.block) != 0 {
			return fmt.Errorf("slice %d allocation cannot be revisited in a loop", id)
		}
		bypass[id] = reachable(1, alloc.block)
	}
	for id, b := range f.Blocks {
		for j, v := range b.Values {
			switch v.Op {
			case LenSlice, CheckSliceIndex, LoadSliceElement, StoreSliceElement:
				if f.SliceOwners[int(v.Imm)] != 0 {
					continue
				}
				alloc := sites[v.Imm]
				before := id == alloc.block && j < alloc.inst
				otherPath := id != alloc.block && bypass[v.Imm]&(uint64(1)<<id) != 0
				if before || otherPath {
					return fmt.Errorf("block %d value %d: slice %d used before allocation", id, j, v.Imm)
				}
			}
		}
	}
	return nil
}
