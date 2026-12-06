package forge

import "testing"

func refFixture() Module {
	return Module{Functions: []Flow{
		{Cells: 1, Blocks: []Block{{Params: 1,
			Values: []Inst{{Op: StoreCell, A: 0}, {Op: Call}, {Op: LoadCell}},
			Memory: map[int]CellRef{0: {}, 2: {}},
			Calls:  map[int]DirectCall{1: {Callee: 1, Args: []int{-1}, Refs: map[int]CellRef{0: {}}}},
			End:    Term{Op: Ret, Value: 3},
		}}},
		{RefMask: 1, Blocks: []Block{{Params: 1,
			Values: []Inst{{Op: LoadCell}, {Op: Const, Imm: 1}, {Op: Add, A: 1, B: 2}, {Op: StoreCell, A: 3}},
			Memory: map[int]CellRef{0: {Incoming: true}, 3: {Incoming: true}},
			End:    Term{Op: Ret, Value: 3},
		}}},
	}}
}

func TestCellsVerify(t *testing.T) {
	if err := refFixture().Verify(); err != nil {
		t.Fatal(err)
	}
	for label, edit := range map[string]func(*Module){
		"out-of-frame":            func(m *Module) { m.Functions[0].Blocks[0].Memory[2] = CellRef{Index: 1} },
		"unavailable-store-value": func(m *Module) { m.Functions[0].Blocks[0].End.Value = 1 },
		"wrong-incoming":          func(m *Module) { m.Functions[1].Blocks[0].Memory[0] = CellRef{Incoming: true, Index: 1} },
		"return-reference":        func(m *Module) { m.Functions[1].Blocks[0].End.Value = 0 },
		"pointer-as-word":         func(m *Module) { m.Functions[1].Blocks[0].Values[2].A = 0 },
		"wrong-mask":              func(m *Module) { m.Functions[1].RefMask = 2 },
		"foreign-entry":           func(m *Module) { m.Entry = 1 },
		"wrong-argument-kind":     func(m *Module) { m.Functions[0].Blocks[0].Calls[1] = DirectCall{Callee: 1, Args: []int{0}} },
	} {
		t.Run(label, func(t *testing.T) {
			m := refFixture()
			edit(&m)
			if err := m.Verify(); err == nil {
				t.Fatal("accepted invalid memory IR")
			}
		})
	}
}
