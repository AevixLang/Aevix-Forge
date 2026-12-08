package forge

import (
	"strings"
	"testing"
)

func TestVerifiedConditionalEpochSlice(t *testing.T) {
	fixture := func() Module {
		return Module{Program: true, Functions: []Flow{{
			Epochs: 1, Slices: 1, SliceOwners: map[int]int{0: 1},
			Blocks: []Block{
				{Values: []Inst{{Op: EpochBegin, Imm: 1}, {Op: Const, Imm: 1}, {Op: Eq, A: 1, B: 1}}, End: Term{Op: Branch, Value: 2, Yes: Edge{To: 1}, No: Edge{To: 2}}},
				{Values: []Inst{{Op: Const, Imm: 1}, {Op: AllocSlice}}, End: Term{Op: Jump, Yes: Edge{To: 3}}},
				{End: Term{Op: Jump, Yes: Edge{To: 3}}},
				{Values: []Inst{{Op: EpochEnd, Imm: 1}, {Op: Const}}, End: Term{Op: Ret, Value: 1}},
			},
		}}}
	}
	for _, reverse := range []bool{false, true} {
		m := fixture()
		b := m.Functions[0].Blocks
		if reverse {
			b[0].End.Yes, b[0].End.No = b[0].End.No, b[0].End.Yes
		}
		if err := m.Verify(); err != nil {
			t.Fatalf("conditional local slice should not escape: %v", err)
		}
		b[3].Values = append([]Inst{{Op: LenSlice}}, b[3].Values...)
		b[3].End.Value = 2
		if err := m.Verify(); err == nil || !strings.Contains(err.Error(), "initialized epoch activation") {
			t.Fatalf("join must reject conditionally initialized read: %v", err)
		}
	}
	m := fixture()
	b := m.Functions[0].Blocks
	b[3] = Block{Values: []Inst{{Op: Const, Imm: 1}, {Op: Eq, A: 0, B: 0}}, End: Term{Op: Branch, Value: 1, Yes: Edge{To: 1}, No: Edge{To: 4}}}
	m.Functions[0].Blocks = append(b, Block{Values: []Inst{{Op: EpochEnd, Imm: 1}, {Op: Const}}, End: Term{Op: Ret, Value: 1}})
	if err := m.Verify(); err == nil || !strings.Contains(err.Error(), "twice in one epoch") {
		t.Fatalf("reprocessing a backedge must reject repeated allocation: %v", err)
	}
}
