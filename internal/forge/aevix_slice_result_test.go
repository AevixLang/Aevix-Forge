package forge

import "testing"

func TestOwnedStringSliceResultProof(t *testing.T) {
	fixture := func() Module {
		return Module{Program: true, Functions: []Flow{
			{Slices: 1, SliceText: 1, Blocks: []Block{{Values: []Inst{{Op: Call}, {Op: LenSlice}}, Calls: map[int]DirectCall{0: {Callee: 1, TextSliceOut: 1}}, End: Term{Op: Ret, Value: 1}}}},
			{Slices: 1, SliceText: 1, TextSliceResult: true, Blocks: []Block{{Values: []Inst{{Op: Const, Imm: 2}, {Op: AllocSlice, A: 0}}, End: Term{Op: Ret, Value: 0}}}},
		}}
	}
	if err := fixture().Verify(); err != nil {
		t.Fatal(err)
	}
	for label, change := range map[string]func(*Module){
		"ordinary-result": func(m *Module) { m.Functions[0].Blocks[0].End.Value = 0 },
		"borrowed-return": func(m *Module) {
			f := &m.Functions[1]
			f.SliceParams = map[int]int{0: 0}
			f.Blocks[0].Params = 1
			f.Blocks[0].Values = nil
			m.Functions[0].Blocks[0].Calls[0] = DirectCall{Callee: 1, TextSliceOut: 1, Args: []int{-1}, Slices: map[int]int{0: 0}}
		},
		"inside-epoch": func(m *Module) {
			f := &m.Functions[1]
			f.Epochs = 1
			f.SliceOwners = map[int]int{0: 1}
			f.Blocks[0].Values = []Inst{{Op: Const, Imm: 2}, {Op: EpochBegin, Imm: 1}, {Op: AllocSlice, A: 0}, {Op: EpochEnd, Imm: 1}}
		},
		"no-dominating-init": func(m *Module) {
			f := &m.Functions[1]
			f.Blocks = []Block{
				{Values: []Inst{{Op: Const}, {Op: Eq, A: 0, B: 0}}, End: Term{Op: Branch, Value: 1, Yes: Edge{To: 1}, No: Edge{To: 2}}},
				{Values: []Inst{{Op: Const, Imm: 2}, {Op: AllocSlice, A: 0}}, End: Term{Op: Jump, Yes: Edge{To: 2}}},
				{End: Term{Op: Ret, Value: 0}},
			}
		},
	} {
		t.Run(label, func(t *testing.T) {
			m := fixture()
			change(&m)
			if err := m.Verify(); err == nil {
				t.Fatal("unproven text slice return accepted")
			}
		})
	}
}
