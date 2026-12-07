package forge

import (
	"strings"
	"testing"
)

func TestCoalesceArrayIndexChecks(t *testing.T) {
	for _, test := range []struct {
		name                                           string
		mutate, addressed, incoming, distinct, sameSSA bool
		want                                           int
	}{
		{name: "stable-local", want: 1},
		{name: "same-ssa", sameSSA: true, addressed: true, mutate: true, want: 1},
		{name: "write-invalidates", mutate: true, want: 2},
		{name: "address-exposed", addressed: true, want: 2},
		{name: "incoming", incoming: true, want: 2},
		{name: "other-array", distinct: true, want: 2},
	} {
		t.Run(test.name, func(t *testing.T) {
			cell := CellRef{Incoming: test.incoming}
			b := Block{Memory: map[int]CellRef{0: cell, 4: cell}, Values: []Inst{
				{Op: LoadCell}, {Op: CheckIndex, A: 0}, {Op: LoadElement, A: 1},
				{Op: Const, Imm: 42}, {Op: LoadCell}, {Op: CheckIndex, A: 4},
				{Op: StoreElement, A: 5, B: 3}, {Op: LoadElement, A: 5},
			}, End: Term{Op: Ret, Value: 7}}
			if test.mutate {
				b.Values[4] = Inst{Op: StoreCell, A: 3}
				b.Memory[5] = cell
				b.Values = append(b.Values[:5], Inst{Op: LoadCell}, b.Values[5], b.Values[6], b.Values[7])
				b.Values[6].A, b.Values[7].A, b.Values[8].A = 5, 6, 6
				b.End.Value = 8
			}
			check := len(b.Values) - 3
			if test.sameSSA {
				b.Values[check].A = 0
			}
			if test.distinct {
				for i := check; i < len(b.Values); i++ {
					b.Values[i].Imm = 1
				}
			}
			var addressed [64]bool
			addressed[0] = test.addressed
			optimized, omitted := coalesceArrayChecks(b, addressed)
			total := 0
			for _, v := range optimized.Values {
				if v.Op == CheckIndex {
					total++
				}
			}
			if total != test.want || b.Values[check].Op != CheckIndex {
				t.Fatalf("got %d guards or mutated the input, want %d", total, test.want)
			}
			if test.want == 1 && (!omitted[check] || optimized.Values[check+1].A != 1 || optimized.Values[check+2].A != 1) {
				t.Fatal("omitted check must redirect both accesses to the first capability")
			}
		})
	}
}

func TestDarwinCoalescesDynamicArrayCheck(t *testing.T) {
	f := Flow{Arrays: []int{2}, Blocks: []Block{{Params: 1, Values: []Inst{
		{Op: CheckIndex, A: 0}, {Op: LoadElement, A: 1}, {Op: CheckIndex, A: 0},
		{Op: StoreElement, A: 3, B: 2},
	}, End: Term{Op: Ret, Value: 2}}}}
	var out strings.Builder
	if err := EmitDarwinARM64Flow(&out, f); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), "bl _exit") != 1 || !strings.Contains(out.String(), "str x11, [x10, x9, lsl #3]") {
		t.Fatalf("expected one runtime guard and an indexed write:\n%s", out.String())
	}
}

func TestCoalesceSliceChecksKeepsDescriptorIdentity(t *testing.T) {
	b := Block{Params: 1, Values: []Inst{
		{Op: CheckIndex, A: 0},
		{Op: CheckSliceIndex, A: 0},
		{Op: CheckSliceIndex, A: 0, Imm: 1},
		{Op: LoadSliceElement, A: 2},
		{Op: CheckSliceIndex, A: 0},
		{Op: StoreSliceElement, A: 5, B: 4},
	}}
	rewritten, omitted := coalesceArrayChecks(b, [64]bool{})
	if omitted[1] || omitted[2] || omitted[3] || !omitted[5] ||
		rewritten.Values[5].A != 2 || b.Values[5].A != 5 {
		t.Fatalf("changed descriptor identity or mutated input: %+v, %v", rewritten.Values, omitted[:7])
	}
}
