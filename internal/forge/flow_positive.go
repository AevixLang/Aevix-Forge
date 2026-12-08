package forge

// flowI32PositiveEntries proves a small dominance fact on a taken edge.
// The destination must have a single incoming edge, the branch must test
// the same 32-bit lane as the division, and the tested cell may not be
// address-exposed or overwritten between its load and the branch.
func flowI32PositiveEntries(f Flow, cells [64]flowLiteral) (positive [maxNativeBlocks]uint64) {
	var incoming [maxNativeBlocks]int
	for _, b := range f.Blocks {
		if b.End.Op == Jump || b.End.Op == Branch {
			incoming[b.End.Yes.To]++
		}
		if b.End.Op == Branch {
			incoming[b.End.No.To]++
		}
	}
	addressed := flowAddressedCells(f)
	for i, b := range f.Blocks {
		if b.End.Op != Branch || incoming[b.End.Yes.To] != 1 || b.End.Value < b.Params {
			continue
		}
		cond := b.Values[b.End.Value-b.Params]
		if cond.Op != Slt32 || cond.B < b.Params {
			continue
		}
		load := cond.B - b.Params
		ref, ok := b.Memory[load]
		if b.Values[load].Op != LoadCell || !ok || ref.Incoming || addressed[ref.Index] {
			continue
		}
		literals := flowBlockLiterals(b, i == 0, cells)
		if zero := literals[cond.A]; !zero.known || int32(zero.value) != 0 {
			continue
		}
		valid := true
		for j := load + 1; j < len(b.Values); j++ {
			if b.Values[j].Op == StoreCell && b.Memory[j] == ref {
				valid = false
				break
			}
		}
		if valid {
			positive[b.End.Yes.To] |= uint64(1) << ref.Index
		}
	}
	return positive
}

// A fact belongs to the loaded SSA value, not to the storage after a store.
func flowI32PositiveLoads(b Block, cells uint64) (positive [256]bool) {
	if cells == 0 {
		return positive
	}
	for j, v := range b.Values {
		if v.Op != LoadCell && v.Op != StoreCell {
			continue
		}
		ref := b.Memory[j]
		if ref.Incoming {
			continue
		}
		mask := uint64(1) << ref.Index
		if v.Op == LoadCell {
			positive[b.Params+j] = cells&mask != 0
		} else {
			cells &^= mask
		}
	}
	return positive
}
