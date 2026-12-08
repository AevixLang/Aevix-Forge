package forge

import "testing"

func TestPrivateStringResultVerifier(t *testing.T) {
	build := func() Module {
		return Module{Program: true, Functions: []Flow{
			{Cells: 1, TextCells: 1, Texts: []string{""}, Blocks: []Block{{Values: []Inst{{Op: Call}, {Op: LenText}}, Calls: map[int]DirectCall{0: {Callee: 1, TextOut: 1}}, End: Term{Op: Ret, Value: 1}}}},
			{Cells: 1, TextCells: 1, Texts: []string{""}, TextResult: true, Blocks: []Block{{End: Term{Op: Ret, Value: 0}}}},
		}}
	}
	if err := build().Verify(); err != nil {
		t.Fatal(err)
	}
	for name, reject := range map[string]func(*Module){
		"missing result slot":    func(m *Module) { m.Functions[0].Blocks[0].Calls[0] = DirectCall{Callee: 1} },
		"raw ordinary call word": func(m *Module) { m.Functions[0].Blocks[0].End.Value = 0 },
		"callee epoch text return": func(m *Module) {
			f := &m.Functions[1]
			f.Epochs, f.TextOwners = 1, map[int]int{0: 1}
		},
		"call overwrites borrowed argument": func(m *Module) {
			f := &m.Functions[1]
			f.TextParams, f.Blocks[0].Params = map[int]int{0: 0}, 1
			m.Functions[0].Blocks[0].Calls[0] = DirectCall{Callee: 1, Args: []int{-1}, Texts: map[int]int{0: 0}, TextOut: 1}
		},
		"caller outer text slot": func(m *Module) {
			f := &m.Functions[0]
			f.Epochs = 1
			f.Blocks[0].Values = []Inst{{Op: EpochBegin, Imm: 1}, {Op: Call}, {Op: EpochEnd, Imm: 1}, {Op: LenText}}
			f.Blocks[0].Calls = map[int]DirectCall{1: {Callee: 1, TextOut: 1}}
			f.Blocks[0].End.Value = 3
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := build()
			reject(&m)
			if err := m.Verify(); err == nil {
				t.Fatal("unproven string result accepted")
			}
		})
	}
}
