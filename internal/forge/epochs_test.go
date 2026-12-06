package forge

import "testing"

func epochFixture() Module {
	return Module{Program: true, Functions: []Flow{{
		Epochs: 2, Texts: []string{"", "x"}, Cells: 3, TextCells: 7, TextOwners: map[int]int{1: 1, 2: 2},
		Blocks: []Block{{Values: []Inst{
			{Op: EpochBegin, Imm: 1}, {Op: SetText, A: 1, Imm: 1}, {Op: EpochBegin, Imm: 2},
			{Op: CopyText, A: 2, B: 1}, {Op: LenText, A: 2}, {Op: EpochEnd, Imm: 2},
			{Op: EpochEnd, Imm: 1},
		}, End: Term{Op: Ret, Value: 4}}},
	}}}
}

func TestEpochVerification(t *testing.T) {
	if err := epochFixture().Verify(); err != nil {
		t.Fatal(err)
	}
	for label, edit := range map[string]func(*Flow){
		"duplicate-begin":  func(f *Flow) { f.Blocks[0].Values[2].Imm = 1 },
		"out-of-order":     func(f *Flow) { f.Blocks[0].Values[5].Imm = 1 },
		"after-end":        func(f *Flow) { f.Blocks[0].Values[6] = Inst{Op: LenText, A: 2} },
		"return-leak":      func(f *Flow) { f.Blocks[0].Values = f.Blocks[0].Values[:6] },
		"outer-copy":       func(f *Flow) { f.Blocks[0].Values[3] = Inst{Op: CopyText, A: 1, B: 2} },
		"outer-allocation": func(f *Flow) { f.Blocks[0].Values[3] = Inst{Op: ConcatText, A: 1, B: 0, Imm: 2} },
		"bad-owner":        func(f *Flow) { f.TextOwners[2] = 3 },
	} {
		t.Run(label, func(t *testing.T) {
			m := epochFixture()
			edit(&m.Functions[0])
			if err := m.Verify(); err == nil {
				t.Fatal("accepted invalid epoch flow")
			}
		})
	}
}

func TestEpochMergeMismatch(t *testing.T) {
	f := Flow{Epochs: 1, Blocks: []Block{
		{Values: []Inst{{Op: Const}, {Op: Eq, A: 0, B: 0}}, End: Term{Op: Branch, Value: 1, Yes: Edge{To: 1}, No: Edge{To: 2}}},
		{Values: []Inst{{Op: EpochBegin, Imm: 1}}, End: Term{Op: Jump, Yes: Edge{To: 3}}},
		{End: Term{Op: Jump, Yes: Edge{To: 3}}},
		{Values: []Inst{{Op: Const}}, End: Term{Op: Ret, Value: 0}},
	}}
	if err := f.Verify(); err == nil {
		t.Fatal("accepted inconsistent epoch stack")
	}
}
