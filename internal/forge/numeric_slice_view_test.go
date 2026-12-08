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
