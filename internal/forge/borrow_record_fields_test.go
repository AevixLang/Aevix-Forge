package forge

import (
	"strings"
	"testing"
)

func TestMutableBorrowedTextSliceProof(t *testing.T) {
	fixture := func() Module {
		return Module{Program: true, Functions: []Flow{
			{
				Slices: 1, SliceText: 1,
				Blocks: []Block{{Values: []Inst{
					{Op: Const, Imm: 2}, {Op: AllocSlice}, {Op: Call},
				}, Calls: map[int]DirectCall{2: {Callee: 1, Args: []int{-1}, Slices: map[int]int{0: 0}}},
					End: Term{Op: Ret, Value: 2}}},
			},
			{
				Slices: 1, SliceText: 1, MutableTextParams: 1, SliceParams: map[int]int{0: 0},
				Cells: 1, TextCells: 1, Texts: []string{"", "literal"},
				Blocks: []Block{{Params: 1, Values: []Inst{
					{Op: Const}, {Op: CheckSliceIndex, A: 1}, {Op: SetText, Imm: 1},
					{Op: StoreTextSliceElement, A: 2},
				}, End: Term{Op: Ret, Value: 1}}},
			},
		}}
	}
	if err := fixture().Verify(); err != nil {
		t.Fatal(err)
	}
	withEpoch := func(m *Module, localBacking bool) {
		f := &m.Functions[0]
		b := &f.Blocks[0]
		f.Epochs = 1
		b.Values = []Inst{{Op: Const, Imm: 2}, {Op: AllocSlice}, {Op: EpochBegin, Imm: 1},
			{Op: Call}, {Op: EpochEnd, Imm: 1}}
		b.Calls[3] = b.Calls[2]
		delete(b.Calls, 2)
		b.End.Value = 3
		if localBacking {
			b.Values[1], b.Values[2] = b.Values[2], b.Values[1]
			f.SliceOwners = map[int]int{0: 1}
		}
	}
	m := fixture()
	withEpoch(&m, true)
	if err := m.Verify(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, diagnostic string
		modify           func(*Module)
	}{
		{"wrong-owner", "belong to active epoch", func(m *Module) { withEpoch(m, false) }},
		{"read-only", "text slice access", func(m *Module) { m.Functions[1].MutableTextParams = 0 }},
		{"invalid-capability", "incoming string descriptor", func(m *Module) { m.Functions[1].MutableTextParams = 2 }},
		{"read-only-forwarder", "writable backing", func(m *Module) {
			m.Functions = append(m.Functions, Flow{Slices: 1, SliceText: 1, SliceParams: map[int]int{0: 0},
				Blocks: []Block{{Params: 1, Values: []Inst{{Op: Call}},
					Calls: map[int]DirectCall{0: {Callee: 1, Args: []int{-1}, Slices: map[int]int{0: 0}}},
					End:   Term{Op: Ret, Value: 1}}}})
			call := m.Functions[0].Blocks[0].Calls[2]
			call.Callee = 2
			m.Functions[0].Blocks[0].Calls[2] = call
		}},
		{"escape-short-lived-text", "outlive its owner", func(m *Module) {
			f := &m.Functions[1]
			f.Epochs = 1
			f.TextOwners = map[int]int{0: 1}
			f.Blocks[0].Values = []Inst{{Op: Const}, {Op: CheckSliceIndex, A: 1}, {Op: EpochBegin, Imm: 1},
				{Op: SetText, Imm: 1}, {Op: StoreTextSliceElement, A: 2}, {Op: EpochEnd, Imm: 1}}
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
