package forge

import "testing"

func TestOwnedStringSliceResultProof(t *testing.T) {
	fixture := func() Module {
		return Module{Program: true, Functions: []Flow{
			{Slices: 1, SliceText: 1, Blocks: []Block{{Values: []Inst{{Op: Call}, {Op: LenSlice}}, Calls: map[int]DirectCall{0: {Callee: 1, SliceOut: 1}}, End: Term{Op: Ret, Value: 1}}}},
			{Slices: 1, SliceText: 1, SliceResult: sliceString, Blocks: []Block{{Values: []Inst{{Op: Const, Imm: 2}, {Op: AllocSlice, A: 0}}, End: Term{Op: Ret, Value: 0}}}},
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
			m.Functions[0].Blocks[0].Calls[0] = DirectCall{Callee: 1, SliceOut: 1, Args: []int{-1}, Slices: map[int]int{0: 0}}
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

func TestPairedStringSliceResultProof(t *testing.T) {
	for _, tc := range []struct {
		name   string
		output int
		term   int
		valid  bool
	}{
		{"distinct destinations", 2, 2, true},
		{"source alias is legal", 2, 1, true},
		{"duplicate destinations", 1, 2, false},
		{"missing second destination", 0, 2, false},
		{"missing second source", 2, 0, false},
		{"invalid second source", 2, 3, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := Module{Program: true, Functions: []Flow{
				{Slices: 2, SliceText: 3, Blocks: []Block{{Values: []Inst{{Op: Call}, {Op: LenSlice, Imm: 1}}, Calls: map[int]DirectCall{0: {Callee: 1, SliceOut: 1, SliceOut2: tc.output}}, End: Term{Op: Ret, Value: 1}}}},
				{Slices: 2, SliceText: 3, SliceResult: sliceString, SliceResult2: sliceString, Blocks: []Block{{Values: []Inst{{Op: Const, Imm: 2}, {Op: AllocSlice, A: 0}, {Op: AllocSlice, A: 0, Imm: 1}}, End: Term{Op: Ret, Value: 0, Slice2: tc.term}}}},
			}}
			if err := m.Verify(); (err == nil) != tc.valid {
				t.Fatalf("want valid=%v, got %v", tc.valid, err)
			}
		})
	}
}

func TestSliceResultRejectsElementKindMismatch(t *testing.T) {
	for name, flags := range map[string][2]uint8{"same": {1, 1}, "wrong caller": {0, 1}, "wrong callee": {1, 0}} {
		t.Run(name, func(t *testing.T) {
			m := Module{Program: true, Functions: []Flow{
				{Slices: 1, SliceNarrow: flags[0], Blocks: []Block{{Values: []Inst{{Op: Call}, {Op: LenSlice}}, Calls: map[int]DirectCall{0: {Callee: 1, SliceOut: 1}}, End: Term{Op: Ret, Value: 1}}}},
				{Slices: 1, SliceNarrow: flags[1], SliceResult: sliceI32, Blocks: []Block{{Values: []Inst{{Op: Const, Imm: 2}, {Op: AllocSlice, A: 0}}, End: Term{Op: Ret, Value: 0}}}},
			}}
			if err := m.Verify(); (err == nil) != (name == "same") {
				t.Fatalf("unexpected verification result: %v", err)
			}
		})
	}
}

func TestThirdSliceResultVerification(t *testing.T) {
	fixture := func() Module {
		return Module{Program: true, Functions: []Flow{
			{Slices: 3, SliceText: 1, SliceNarrow: 2, Blocks: []Block{{Values: []Inst{{Op: Call}, {Op: LenSlice, Imm: 2}},
				Calls: map[int]DirectCall{0: {Callee: 1, SliceOut: 1, SliceOut2: 2, SliceOut3: 3}}, End: Term{Op: Ret, Value: 1}}}},
			{Slices: 3, SliceText: 1, SliceNarrow: 2, SliceResult: sliceString, SliceResult2: sliceI32, SliceResult3: sliceI64,
				Blocks: []Block{{Values: []Inst{{Op: Const, Imm: 2}, {Op: AllocSlice}, {Op: AllocSlice, Imm: 1}, {Op: AllocSlice, Imm: 2}},
					End: Term{Op: Ret, Value: 0, Slice2: 2, Slice3: 3}}}},
		}}
	}
	if err := fixture().Verify(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		change func(*Module)
	}{
		{"missing third", func(m *Module) {
			b := &m.Functions[0].Blocks[0]
			call := b.Calls[0]
			call.SliceOut3 = 0
			b.Calls[0] = call
		}},
		{"incomplete signature", func(m *Module) { m.Functions[1].SliceResult2 = 0 }},
		{"wrong third kind", func(m *Module) { m.Functions[0].SliceUnsigned = 2; m.Functions[0].SliceNarrow = 6 }},
		{"wrong third source", func(m *Module) { m.Functions[1].Blocks[0].End.Slice3 = 2 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := fixture()
			tc.change(&m)
			if err := m.Verify(); err == nil {
				t.Fatal("invalid third slice result accepted")
			}
		})
	}
}
