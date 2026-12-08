package forge

import "testing"

func TestNumericSliceViewInvalidatesPriorBoundsCheck(t *testing.T) {
	f := Flow{Slices: 3, SliceViews: 4, Blocks: []Block{{Values: []Inst{
		{Op: Const, Imm: 3},
		{Op: AllocSlice, A: 0},
		{Op: Const, Imm: 1},
		{Op: AllocSlice, A: 2, Imm: 1},
		{Op: InitSliceView, A: 0, Imm: 2},
		{Op: CheckSliceIndex, A: 2, Imm: 2},
		{Op: RebindSliceView, A: 1, Imm: 2},
		{Op: LoadSliceElement, A: 5, Imm: 2},
	}, End: Term{Op: Ret, Value: 7}}}}
	verify := func(f Flow) error { return (Module{Program: true, Functions: []Flow{f}}).Verify() }
	if err := verify(f); err == nil {
		t.Fatal("stale bounds proof accepted")
	}
	f.Blocks[0].Values[7] = Inst{Op: CheckSliceIndex, A: 2, Imm: 2}
	f.Blocks[0].Values = append(f.Blocks[0].Values, Inst{Op: LoadSliceElement, A: 7, Imm: 2})
	f.Blocks[0].End.Value = 8
	if err := verify(f); err != nil {
		t.Fatal(err)
	}
	_, omitted := coalesceArrayChecks(f.Blocks[0], [64]bool{})
	if omitted[7] {
		t.Fatal("optimizer reused stale bounds proof")
	}
}

func TestBorrowedNumericRebindInvalidatesCallerBounds(t *testing.T) {
	f := Flow{Slices: 2, SliceViews: 2, Blocks: []Block{{Values: []Inst{
		{Op: Const, Imm: 4}, {Op: AllocSlice}, {Op: InitSliceView, A: 0, Imm: 1},
		{Op: CheckSliceIndex, A: 0, Imm: 1}, {Op: Call}, {Op: LoadSliceElement, A: 3, Imm: 1},
	}, Calls: map[int]DirectCall{4: {Callee: 1, Args: []int{-1}, Slices: map[int]int{0: 1}}}, End: Term{Op: Ret, Value: 5}}}}
	callee := Flow{Slices: 2, SliceParams: map[int]int{0: 0}, SliceRefParams: 1, Void: true,
		Blocks: []Block{{Params: 1, Values: []Inst{
			{Op: Const, Imm: 1}, {Op: AllocSlice, A: 1, Imm: 1}, {Op: RebindSliceView, A: 1},
		}, End: Term{Op: Ret, Value: -1}}}}
	verify := func(f Flow) error { return (Module{Program: true, Functions: []Flow{f, callee}}).Verify() }
	if err := verify(f); err == nil {
		t.Fatal("stale caller bounds check accepted")
	}
	b := &f.Blocks[0]
	b.Values[5] = Inst{Op: CheckSliceIndex, A: 0, Imm: 1}
	b.Values = append(b.Values, Inst{Op: LoadSliceElement, A: 5, Imm: 1})
	b.End.Value = 6
	if err := verify(f); err != nil {
		t.Fatal(err)
	}
	_, omitted := coalesceArrayChecks(*b, [64]bool{})
	if omitted[5] {
		t.Fatal("caller bounds check eliminated across mutable descriptor borrow")
	}
	f.Epochs = 1
	b.Values = append(b.Values[:4], Inst{Op: EpochBegin, Imm: 1}, Inst{Op: Call},
		Inst{Op: EpochEnd, Imm: 1}, Inst{Op: Const})
	b.Calls[5] = b.Calls[4]
	delete(b.Calls, 4)
	b.End.Value = 7
	if err := verify(f); err == nil {
		t.Fatal("descriptor reference escaped active epoch")
	}
}
