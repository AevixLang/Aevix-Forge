package forge

import "testing"

func TestTextArrayIndexAndLifetime(t *testing.T) {
	fixture := func() Flow {
		return Flow{Arrays: []int{2}, TextArrayBases: map[int]int{0: 0}, TextCells: 7, Cells: 3, Texts: []string{"", "x"}, Epochs: 1,
			Blocks: []Block{{Values: []Inst{{Op: Const}, {Op: CheckIndex, A: 0}, {Op: EpochBegin, Imm: 1}, {Op: SetText, A: 2, Imm: 1}, {Op: StoreTextElement, A: 1, B: 2}, {Op: EpochEnd, Imm: 1}, {Op: Const}}, End: Term{Op: Ret, Value: 6}}},
		}
	}
	verify := func(f Flow) error { return (Module{Functions: []Flow{f}, Program: true}).Verify() }
	if err := verify(fixture()); err != nil {
		t.Fatal(err)
	}
	f := fixture()
	f.TextOwners = map[int]int{2: 1}
	if err := verify(f); err == nil {
		t.Fatal("stored a temporary string into a longer-lived array")
	}
	f = fixture()
	f.Blocks[0].Values[4].A = 0
	if err := verify(f); err == nil {
		t.Fatal("used an unchecked text index")
	}
	f = fixture()
	f.Blocks[0].Values[4] = Inst{Op: StoreElement, A: 1, B: 0}
	if err := verify(f); err == nil {
		t.Fatal("stored an integer in a text array")
	}
}
