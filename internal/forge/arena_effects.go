package forge

// runtimeTextAllocates is shared by the call-graph pass and the local
// Darwin decision. Keep this true for operations that may allocate even
// on length-dependent paths (such as a nonempty substring).
func runtimeTextAllocates(op Op) bool {
	switch op {
	case ConcatText, ArgText, FileNext, FileContents, DirNext, FormatIntegerText, SubstrText, CharAtText, BytesToText, SplitText, JoinText:
		return true
	default:
		return false
	}
}

// arenaEpochBarrier returns the transitive arena effects and a separate mask
// of functions that can reach or are reachable from recursive groups. Their
// marks still enforce the runtime's active-epoch depth limit.
// Retain allocation effects even for slices that a target could place in
// a stack slot. Bitset closure is bounded by the module function limit.
func arenaEpochBarrier(functions []Flow) (allocating, recursiveReach graphBits) {
	var callees [maxModuleFunctions]graphBits
	for i, f := range functions {
		for _, b := range f.Blocks {
			for j, v := range b.Values {
				switch {
				case v.Op == AllocSlice || runtimeTextAllocates(v.Op):
					allocating.add(i)
				case v.Op == Call:
					callees[i].add(b.Calls[j].Callee)
				}
			}
		}
	}
	closeGraph(callees[:len(functions)])
	direct := allocating
	var cycles graphBits
	for i, reachable := range callees[:len(functions)] {
		if reachable.intersects(direct) {
			allocating.add(i)
		}
		if reachable.has(i) {
			cycles.add(i)
			recursiveReach.union(reachable)
		}
	}
	for i, reachable := range callees[:len(functions)] {
		if reachable.intersects(cycles) {
			recursiveReach.add(i)
		}
	}
	return allocating, recursiveReach
}
