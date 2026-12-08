package forge

import "testing"

func TestArenaAllocationEffectsThroughRecursion(t *testing.T) {
	fn := func(target int) Flow {
		return Flow{Blocks: []Block{{Values: []Inst{{Op: Call}},
			Calls: map[int]DirectCall{0: {Callee: target}}, End: Term{Op: Ret}}}}
	}
	functions := []Flow{fn(1), fn(0), fn(3),
		{Blocks: []Block{{Values: []Inst{{Op: AllocSlice}}, End: Term{Op: Ret}}}}}
	if alloc, recursive := arenaEpochBarrier(functions); alloc != (graphBits{0b1100}) || recursive != (graphBits{0b0011}) {
		t.Fatalf("disconnected recursive group, got effects %v and recursive reach %v", alloc, recursive)
	}
	f := &functions[1].Blocks[0]
	f.Values = append(f.Values, Inst{Op: Call})
	f.Calls[1] = DirectCall{Callee: 2}
	if alloc, recursive := arenaEpochBarrier(functions); alloc != (graphBits{0b1111}) || recursive != (graphBits{0b1111}) {
		t.Fatalf("recursive group reaches an allocation, got effects %v and recursive reach %v", alloc, recursive)
	}
}

func TestArenaEffectsAcrossBitWords(t *testing.T) {
	fn := func(target int) Flow {
		return Flow{Blocks: []Block{{Values: []Inst{{Op: Call}},
			Calls: map[int]DirectCall{0: {Callee: target}}, End: Term{Op: Ret}}}}
	}
	functions := make([]Flow, maxModuleFunctions)
	functions[0] = fn(65)
	functions[65] = fn(78)
	functions[78] = fn(65)
	b := &functions[78].Blocks[0]
	b.Values = append(b.Values, Inst{Op: Call})
	b.Calls[1] = DirectCall{Callee: maxModuleFunctions - 1}
	functions[maxModuleFunctions-1] = Flow{Blocks: []Block{{Values: []Inst{{Op: AllocSlice}}}}}
	alloc, recursive := arenaEpochBarrier(functions)
	var want graphBits
	for _, i := range []int{0, 65, 78, maxModuleFunctions - 1} {
		want.add(i)
	}
	if alloc != want || recursive != want {
		t.Fatalf("allocation and recursion must cross word boundaries: %v %v", alloc, recursive)
	}
}
