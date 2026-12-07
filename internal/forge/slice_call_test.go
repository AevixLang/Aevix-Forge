package forge

import (
	"strings"
	"testing"
)

func TestVerifiedBorrowedSliceCall(t *testing.T) {
	fixture := func() Module {
		return Module{Functions: []Flow{
			{Slices: 1, Blocks: []Block{{Values: []Inst{
				{Op: Const, Imm: 2}, {Op: AllocSlice}, {Op: Call},
			}, Calls: map[int]DirectCall{2: {Callee: 1, Args: []int{-1}, Slices: map[int]int{0: 0}}},
				End: Term{Op: Ret, Value: 2}}}},
			{Slices: 1, SliceParams: map[int]int{0: 0}, Blocks: []Block{{Params: 1,
				Values: []Inst{{Op: LenSlice}}, End: Term{Op: Ret, Value: 1}}}},
		}}
	}
	if err := fixture().Verify(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, diagnostic string
		modify           func(*Module)
	}{
		{"wrong-width", "matching element type", func(m *Module) { m.Functions[0].SliceNarrow = 1 }},
		{"wrong-signedness", "matching element type", func(m *Module) {
			m.Functions[0].SliceNarrow, m.Functions[0].SliceUnsigned, m.Functions[1].SliceNarrow = 1, 1, 1
		}},
		{"descriptor-as-word", "ret requires a word", func(m *Module) { m.Functions[1].Blocks[0].End.Value = 0 }},
		{"allocate-incoming", "cannot allocate incoming", func(m *Module) {
			b := &m.Functions[1].Blocks[0]
			b.Values = []Inst{{Op: Const, Imm: 2}, {Op: AllocSlice, A: 1}}
		}},
		{"export", "exported entry", func(m *Module) { m.Entry = 1 }},
		{"coincident-ref-and-slice", "invalid borrowed slice parameter", func(m *Module) { m.Functions[1].RefMask = 1 }},
		{"excess-registers", "eight argument lanes", func(m *Module) { m.Functions[1].Blocks[0].Params = 8 }},
		{"before-allocation", "used before allocation", func(m *Module) {
			b := &m.Functions[0].Blocks[0]
			b.Values[1], b.Values[2] = b.Values[2], b.Values[1]
			b.Calls[1] = b.Calls[2]
			delete(b.Calls, 2)
			b.End.Value = 1
		}},
		{"after-epoch-end", "outside its initialized epoch", func(m *Module) {
			f := &m.Functions[0]
			f.Epochs, f.SliceOwners = 1, map[int]int{0: 1}
			b := &f.Blocks[0]
			b.Values = []Inst{{Op: Const, Imm: 2}, {Op: EpochBegin, Imm: 1}, {Op: AllocSlice},
				{Op: EpochEnd, Imm: 1}, {Op: Call}}
			b.Calls[4] = b.Calls[2]
			delete(b.Calls, 2)
			b.End.Value = 4
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := fixture()
			tc.modify(&m)
			if err := m.Verify(); err == nil || !strings.Contains(err.Error(), tc.diagnostic) {
				t.Fatalf("expected %q, got %v", tc.diagnostic, err)
			}
		})
	}
}
