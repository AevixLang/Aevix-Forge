package forge

import (
	"strings"
	"testing"
)

func TestVerifiedBorrowedTextCall(t *testing.T) {
	fixture := func() Module {
		return Module{Program: true, Functions: []Flow{
			{Cells: 1, TextCells: 1, Texts: []string{"", "hello"}, Blocks: []Block{{
				Values: []Inst{{Op: SetText, Imm: 1}, {Op: Call}},
				Calls:  map[int]DirectCall{1: {Callee: 1, Args: []int{-1}, Texts: map[int]int{0: 0}}},
				End:    Term{Op: Ret, Value: 1},
			}}},
			{Cells: 1, TextCells: 1, Texts: []string{""}, TextParams: map[int]int{0: 0}, Blocks: []Block{{
				Params: 1, Values: []Inst{{Op: LenText}}, End: Term{Op: Ret, Value: 1},
			}}},
		}}
	}
	if err := fixture().Verify(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, diagnostic string
		modify           func(*Module)
	}{
		{"wrong-kind", "borrowed string argument needs a text slot", func(m *Module) {
			m.Functions[0].Blocks[0].Calls[1].Texts[0] = 1
		}},
		{"text-as-word", "ret requires a word", func(m *Module) {
			m.Functions[1].Blocks[0].End.Value = 0
		}},
		{"overlap", "invalid borrowed string parameter", func(m *Module) {
			m.Functions[1].I32Args = 1
		}},
		{"over-nine-lanes", "nine argument lanes", func(m *Module) {
			f := &m.Functions[1]
			f.Blocks[0].Params = 8
			f.Cells = 2
			f.TextCells = 3
			f.TextParams[1] = 1
		}},
		{"borrow-after-epoch", "borrowed string used outside its epoch", func(m *Module) {
			f := &m.Functions[0]
			f.Epochs, f.TextOwners = 1, map[int]int{0: 1}
			b := &f.Blocks[0]
			b.Values = []Inst{{Op: EpochBegin, Imm: 1}, {Op: SetText, Imm: 1}, {Op: EpochEnd, Imm: 1}, {Op: Call}}
			b.Calls[3] = b.Calls[1]
			delete(b.Calls, 1)
			b.End.Value = 3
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
