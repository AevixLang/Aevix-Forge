package forge

import (
	"strings"
	"testing"
)

func TestVerifiedNonEscapingByteScratch(t *testing.T) {
	f := Flow{Slices: 2, SliceByte: 3, SliceScratch: 1, SliceViews: 2, Blocks: []Block{{Values: []Inst{
		{Op: Const, Imm: 1}, {Op: AllocSlice, A: 0}, {Op: InitSliceView, A: 0, Imm: 1}, {Op: LenSlice, Imm: 1},
	}, End: Term{Op: Ret, Value: 3}}}}
	m := Module{Program: true, Functions: []Flow{f}}
	if err := m.Verify(); err == nil || !strings.Contains(err.Error(), "cannot escape through a view") {
		t.Fatalf("want escape rejection, got %v", err)
	}
	f = m.Functions[0]
	f.Slices, f.SliceByte, f.SliceViews = 1, 1, 0
	f.Blocks[0].Values = []Inst{{Op: Const, Imm: 1}, {Op: CheckSliceIndex, A: 0}, {Op: AllocSlice, A: 0}, {Op: LoadSliceElement, A: 1}}
	m.Functions[0] = f
	if err := m.Verify(); err == nil || !strings.Contains(err.Error(), "prior checked index") {
		t.Fatalf("want old bounds proof rejection, got %v", err)
	}
}
