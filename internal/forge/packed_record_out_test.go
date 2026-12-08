package forge

import (
	"strings"
	"testing"
)

func TestVerifiedPackedRecordDestination(t *testing.T) {
	fixture := func() Module {
		return Module{Program: true, Functions: []Flow{
			{Cells: 3, Blocks: []Block{{Values: []Inst{{Op: Call}, {Op: LoadCell}},
				Calls:  map[int]DirectCall{0: {Callee: 1, PackedRecordWords: 2, Args: []int{-1, -1}, Refs: map[int]CellRef{0: {Index: 0}, 1: {Index: 1}}}},
				Memory: map[int]CellRef{1: {Index: 2}}, End: Term{Op: Ret, Value: 1}}}},
			{Void: true, RefMask: 3, PackedRecordWords: 2, Blocks: []Block{{Params: 2, Values: []Inst{{Op: Const, Imm: 5}, {Op: StoreCell, A: 2}},
				Memory: map[int]CellRef{1: {Incoming: true, Index: 1, Field: 1}}, End: Term{Op: Ret, Value: -1}}}},
		}}
	}
	if m := fixture(); m.Verify() != nil || !flowAddressedCells(m.Functions[0])[2] {
		t.Fatalf("valid span and last covered cell: %v", m.Verify())
	}
	for _, c := range []struct {
		name       string
		change     func(*Module)
		diagnostic string
	}{
		{"short span", func(m *Module) { m.Functions[0].Cells = 2 }, "complete local staging span"},
		{"forged width", func(m *Module) {
			k := m.Functions[0].Blocks[0].Calls[0]
			k.PackedRecordWords = 3
			m.Functions[0].Blocks[0].Calls[0] = k
		}, "width disagrees"},
		{"aliased input", func(m *Module) { m.Functions[0].Blocks[0].Calls[0].Refs[0] = CellRef{Index: 2} }, "aliases a source reference"},
		{"past result", func(m *Module) { m.Functions[1].Blocks[0].Memory[1] = CellRef{Incoming: true, Index: 1, Field: 2} }, "invalid cell"},
		{"wrong reference", func(m *Module) { m.Functions[1].Blocks[0].Memory[1] = CellRef{Incoming: true, Index: 0, Field: 1} }, "invalid cell"},
	} {
		t.Run(c.name, func(t *testing.T) {
			m := fixture()
			c.change(&m)
			if err := m.Verify(); err == nil || !strings.Contains(err.Error(), c.diagnostic) {
				t.Fatalf("want %s, got %v", c.diagnostic, err)
			}
		})
	}
}
