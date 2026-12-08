package forge

import (
	"strings"
	"testing"
)

func TestVerifiedNativeCFGBudget(t *testing.T) {
	m := Module{Program: true, Functions: []Flow{{Blocks: make([]Block, maxNativeBlocks)}}}
	f := &m.Functions[0]
	for i := range f.Blocks {
		if i+1 < len(f.Blocks) {
			f.Blocks[i].End = Term{Op: Jump, Yes: Edge{To: i + 1}}
		} else {
			f.Blocks[i].Values = []Inst{{Op: Const, Imm: 1}}
			f.Blocks[i].End = Term{Op: Ret, Value: 0}
		}
	}
	if err := m.Verify(); err != nil {
		t.Fatal(err)
	}
	if err := f.Verify(); err == nil || !strings.Contains(err.Error(), "64 blocks") {
		t.Fatalf("standalone IR v1 bound changed: %v", err)
	}
	f.Blocks = append(f.Blocks, Block{})
	if err := m.Verify(); err == nil || !strings.Contains(err.Error(), "256 blocks") {
		t.Fatalf("past the checked module bound: %v", err)
	}
}

func TestVerifiedSliceDominanceBeyondFirstBitWord(t *testing.T) {
	f := Flow{Slices: 1, Blocks: make([]Block, 72)}
	for i := range f.Blocks {
		f.Blocks[i].End = Term{Op: Jump, Yes: Edge{To: i + 1}}
	}
	f.Blocks[0].Values = []Inst{{Op: Const, Imm: 1}, {Op: Eq, A: 0, B: 0}}
	f.Blocks[69].Values = []Inst{{Op: InitEmptySlice}}
	f.Blocks[71] = Block{Values: []Inst{{Op: LenSlice}}, End: Term{Op: Ret}}
	m := Module{Program: true, Functions: []Flow{f}}
	if err := m.Verify(); err != nil {
		t.Fatal(err)
	}
	f.Blocks[0].End = Term{Op: Branch, Value: 1, Yes: Edge{To: 1}, No: Edge{To: 70}}
	if err := m.Verify(); err == nil || !strings.Contains(err.Error(), "used before allocation") {
		t.Fatalf("join reaching uninitialized slice past block 64: %v", err)
	}
}
