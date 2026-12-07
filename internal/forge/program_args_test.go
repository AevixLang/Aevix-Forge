package forge

import "testing"

func TestArgumentTextMustBelongToActiveEpoch(t *testing.T) {
	f := Flow{
		Cells: 1, TextCells: 1, Texts: []string{""}, Epochs: 1,
		Blocks: []Block{{Values: []Inst{
			{Op: Const}, {Op: EpochBegin, Imm: 1}, {Op: ArgText}, {Op: EpochEnd, Imm: 1},
		}, End: Term{Op: Ret, Value: 0}}},
	}
	m := Module{Functions: []Flow{f}, Program: true}
	if err := m.Verify(); err == nil {
		t.Fatal("allowed an epoch allocation into a root string slot")
	}
	m.Functions[0].TextOwners = map[int]int{0: 1}
	if err := m.Verify(); err != nil {
		t.Fatal(err)
	}
	for _, ins := range []Inst{{Op: ArgText, A: 1}, {Op: ArgText, B: 2}, {Op: ArgText, Imm: 1}} {
		m.Functions[0].Blocks[0].Values[2] = ins
		if err := m.Verify(); err == nil {
			t.Fatalf("accepted invalid argument access: %+v", ins)
		}
	}
}

func TestFileNextResultMustBelongToActiveEpoch(t *testing.T) {
	f := Flow{
		Cells: 1, TextCells: 1, Texts: []string{""}, Epochs: 1,
		Blocks: []Block{{Values: []Inst{
			{Op: Const, Imm: 1}, {Op: Const, Imm: 32}, {Op: EpochBegin, Imm: 1},
			{Op: FileNext, A: 0, B: 0, Imm: 1}, {Op: EpochEnd, Imm: 1},
		}, End: Term{Op: Ret, Value: 0}}},
	}
	m := Module{Functions: []Flow{f}, Program: true}
	if err := m.Verify(); err == nil {
		t.Fatal("allowed an epoch line into a root string slot")
	}
	m.Functions[0].TextOwners = map[int]int{0: 1}
	if err := m.Verify(); err != nil {
		t.Fatal(err)
	}
	for _, ins := range []Inst{{Op: FileNext, A: 1, Imm: 1}, {Op: FileNext, B: 3, Imm: 1}, {Op: FileNext, Imm: -1}, {Op: FileNext, Imm: 3}} {
		m.Functions[0].Blocks[0].Values[3] = ins
		if err := m.Verify(); err == nil {
			t.Fatalf("accepted invalid file read: %+v", ins)
		}
	}
}

func TestArgumentCountIsProgramOnly(t *testing.T) {
	f := Flow{Blocks: []Block{{Values: []Inst{{Op: ArgCount}}, End: Term{Op: Ret, Value: 0}}}}
	if err := f.Verify(); err == nil {
		t.Fatal("standalone exported function accepted argument access")
	}
	m := Module{Functions: []Flow{f}, Program: true}
	if err := m.Verify(); err != nil {
		t.Fatal(err)
	}
	for name, ins := range map[string]Inst{
		"extra-a":   {Op: ArgCount, A: 1},
		"extra-b":   {Op: ArgCount, B: 1},
		"extra-imm": {Op: ArgCount, Imm: 1},
	} {
		t.Run(name, func(t *testing.T) {
			f.Blocks[0].Values[0] = ins
			if err := m.Verify(); err == nil {
				t.Fatal("argument-count operation accepted an operand")
			}
		})
	}
}
