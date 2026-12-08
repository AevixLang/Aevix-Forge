package forge

import "testing"

func TestLocalTextSliceProof(t *testing.T) {
	fixture := func() Flow {
		return Flow{Slices: 1, SliceText: 1, TextCells: 1, Cells: 1, Texts: []string{"", "sample"}, Epochs: 1,
			Blocks: []Block{{Values: []Inst{{Op: Const, Imm: 3}, {Op: AllocSlice, A: 0}, {Op: Const},
				{Op: CheckSliceIndex, A: 2}, {Op: EpochBegin, Imm: 1}, {Op: SetText, Imm: 1},
				{Op: StoreTextSliceElement, A: 3}, {Op: EpochEnd, Imm: 1}, {Op: Const}},
				End: Term{Op: Ret, Value: 8}}},
		}
	}
	verify := func(f Flow) error { return (Module{Functions: []Flow{f}, Program: true}).Verify() }
	if err := verify(fixture()); err != nil {
		t.Fatal(err)
	}
	f := fixture()
	f.TextOwners = map[int]int{0: 1}
	if err := verify(f); err == nil {
		t.Fatal("short-lived string escaped into a root slice")
	}
	f = fixture()
	f.Blocks[0].Values[6] = Inst{Op: StoreSliceElement, A: 3, B: 2}
	if err := verify(f); err == nil {
		t.Fatal("scalar store into a string slice accepted")
	}
	f = fixture()
	f.Blocks[0].Values[6].A = 2
	if err := verify(f); err == nil {
		t.Fatal("unchecked text slice index accepted")
	}
}
