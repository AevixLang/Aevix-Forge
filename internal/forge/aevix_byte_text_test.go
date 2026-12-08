package forge

import (
	"strings"
	"testing"
)

func TestVerifiedByteCopy(t *testing.T) {
	fixture := func() Flow {
		return Flow{Cells: 1, TextCells: 1, Texts: []string{""}, Epochs: 1, Slices: 1, SliceByte: 1,
			TextOwners: map[int]int{0: 1}, SliceOwners: map[int]int{0: 1},
			Blocks: []Block{{Values: []Inst{{Op: Const, Imm: 1}, {Op: EpochBegin, Imm: 1},
				{Op: AllocSlice}, {Op: BytesToText}, {Op: EpochEnd, Imm: 1}}, End: Term{Op: Ret, Value: 0}}}}
	}
	check := func(f Flow) error { return (Module{Functions: []Flow{f}, Program: true}).Verify() }
	if err := check(fixture()); err != nil {
		t.Fatal(err)
	}
	f := fixture()
	f.SliceByte = 0
	if err := check(f); err == nil || !strings.Contains(err.Error(), "byte slice") {
		t.Fatalf("accepting nonbyte slice: %v", err)
	}
	f = fixture()
	f.TextOwners = nil
	if err := check(f); err == nil || !strings.Contains(err.Error(), "active text owner") {
		t.Fatalf("escaping copy: %v", err)
	}
	f = fixture()
	b := &f.Blocks[0]
	b.Values[3], b.Values[4] = b.Values[4], b.Values[3]
	b.Values = append(b.Values[:4], Inst{Op: EpochBegin, Imm: 1}, b.Values[4], Inst{Op: EpochEnd, Imm: 1})
	if err := check(f); err == nil || !strings.Contains(err.Error(), "live source") {
		t.Fatalf("stale epoch slice: %v", err)
	}
	f = fixture()
	if alloc, _ := arenaEpochBarrier([]Flow{f}); !alloc.has(0) || !runtimeTextAllocates(BytesToText) {
		t.Fatal("copy must be treated as arena allocation")
	}
}
