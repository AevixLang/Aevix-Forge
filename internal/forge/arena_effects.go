package forge

// arenaAllocationEffects computes a conservative transitive call summary
// over a verified module. A function may allocate if any reachable callee
// allocates or concatenates text. Retain the effect even for slices that a
// native target could later place in a stack slot. The monotone bitset
// iteration handles recursive cycles without recursion or unbounded work.
func arenaAllocationEffects(functions []Flow) uint32 {
	var callees [32]uint32
	var allocating uint32
	for i, f := range functions {
		for _, b := range f.Blocks {
			for j, v := range b.Values {
				switch v.Op {
				case AllocSlice, ConcatText:
					allocating |= 1 << i
				case Call:
					callees[i] |= 1 << b.Calls[j].Callee
				}
			}
		}
	}
	for {
		before := allocating
		for i, edges := range callees[:len(functions)] {
			if edges&allocating != 0 {
				allocating |= 1 << i
			}
		}
		if allocating == before {
			return allocating
		}
	}
}
