package forge

import (
	"strings"
	"testing"
)

func TestVerifiedIntegerFormatLifetime(t *testing.T) {
	f := Flow{Cells: 1, TextCells: 1, Texts: []string{""}, Epochs: 1, TextOwners: map[int]int{0: 1},
		Blocks: []Block{{Values: []Inst{{Op: Const, Imm: -71}, {Op: EpochBegin, Imm: 1},
			{Op: FormatIntegerText, Imm: textSigned64}, {Op: EpochEnd, Imm: 1}},
			End: Term{Op: Ret, Value: 0}}}}
	m := Module{Program: true, Functions: []Flow{f}}
	if err := m.Verify(); err != nil {
		t.Fatal(err)
	}
	if alloc, _ := arenaEpochBarrier(m.Functions); alloc != (graphBits{1}) {
		t.Fatal("integer formatting must keep the runtime epoch active")
	}
	m.Functions[0].TextOwners = nil
	if err := m.Verify(); err == nil || !strings.Contains(err.Error(), "must belong to active epoch") {
		t.Fatalf("format into parent scope must fail: %v", err)
	}
}
