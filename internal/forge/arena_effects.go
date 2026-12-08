package forge

// runtimeTextAllocates is shared by the call-graph pass and the local
// Darwin decision. Keep this true for operations that may allocate even
// on length-dependent paths (such as a nonempty substring).
func runtimeTextAllocates(op Op) bool {
	switch op {
	case ConcatText, ArgText, FileNext, DirNext, FormatIntegerText, SubstrText, CharAtText:
		return true
	default:
		return false
	}
}

// arenaEpochBarrier returns the transitive arena effects and a separate mask
// of functions that can reach or are reachable from recursive groups. Their
// marks still enforce the runtime's active-epoch depth limit.
// Retain allocation effects even for slices that a target could place in
// a stack slot. Bitset closure is bounded by the 32-function module limit.
func arenaEpochBarrier(functions []Flow) (allocating, recursiveReach uint32) {
	var callees [32]uint32
	for i, f := range functions {
		for _, b := range f.Blocks {
			for j, v := range b.Values {
				switch {
				case v.Op == AllocSlice || runtimeTextAllocates(v.Op):
					allocating |= 1 << i
				case v.Op == Call:
					callees[i] |= 1 << b.Calls[j].Callee
				}
			}
		}
	}
	for via := range functions {
		for i := range functions {
			if callees[i]&(1<<via) != 0 {
				callees[i] |= callees[via]
			}
		}
	}
	direct := allocating
	var cycles uint32
	for i, reachable := range callees[:len(functions)] {
		if reachable&direct != 0 {
			allocating |= 1 << i
		}
		if reachable&(1<<i) != 0 {
			cycles |= 1 << i
			recursiveReach |= reachable
		}
	}
	for i, reachable := range callees[:len(functions)] {
		if reachable&cycles != 0 {
			recursiveReach |= 1 << i
		}
	}
	return allocating, recursiveReach
}
