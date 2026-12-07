package forge

import "testing"

func TestArenaAllocationEffectsThroughRecursion(t *testing.T) {
	fn := func(target int) Flow {
		return Flow{Blocks: []Block{{Values: []Inst{{Op: Call}},
			Calls: map[int]DirectCall{0: {Callee: target}}, End: Term{Op: Ret}}}}
	}
	functions := []Flow{fn(1), fn(0), fn(3),
		{Blocks: []Block{{Values: []Inst{{Op: AllocSlice}}, End: Term{Op: Ret}}}}}
	if alloc, recursive := arenaEpochBarrier(functions); alloc != 0b1100 || recursive != 0b0011 {
		t.Fatalf("disconnected recursive group, got effects %04b and recursive reach %04b", alloc, recursive)
	}
	f := &functions[1].Blocks[0]
	f.Values = append(f.Values, Inst{Op: Call})
	f.Calls[1] = DirectCall{Callee: 2}
	if alloc, recursive := arenaEpochBarrier(functions); alloc != 0b1111 || recursive != 0b1111 {
		t.Fatalf("recursive group reaches an allocation, got effects %04b and recursive reach %04b", alloc, recursive)
	}
}
