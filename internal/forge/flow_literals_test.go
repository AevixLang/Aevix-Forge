package forge

import (
	"strings"
	"testing"
)

func TestConstDivisorGuards(t *testing.T) {
	for _, test := range []struct {
		name          string
		divisor       int64
		early, mutate bool
		wantGuard     bool
	}{
		{"safe", 3, false, false, false},
		{"early", 3, true, false, true},
		{"mutated", 3, false, true, true},
		{"zero", 0, false, false, true},
		{"negative-one", -1, false, false, true},
		{"negative-safe", -3, false, false, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := Flow{Cells: 1, Blocks: []Block{
				{Params: 1,
					Values: []Inst{{Op: LoadCell}, {Op: Const, Imm: test.divisor},
						{Op: StoreCell, A: 2}, {Op: SRem, A: 0, B: 1}},
					Memory: map[int]CellRef{0: {}, 2: {}},
					End:    Term{Op: Jump, Yes: Edge{To: 1, Args: []int{0}}}},
				{Params: 1, Values: []Inst{{Op: LoadCell}, {Op: SRem, A: 0, B: 1}},
					Memory: map[int]CellRef{0: {}},
					End:    Term{Op: Ret, Value: 2}},
			}}
			if test.early {
				f.Blocks[0].End = Term{Op: Ret, Value: 4}
				f.Blocks = f.Blocks[:1]
			} else {
				f.Blocks[0].Values = f.Blocks[0].Values[:3]
				if test.mutate {
					b := &f.Blocks[1]
					b.Values = append([]Inst{{Op: StoreCell, A: 0}}, b.Values...)
					b.Values[2].B = 2
					b.Memory[1] = CellRef{}
					b.End.Value = 3
				}
			}
			var out strings.Builder
			if err := EmitDarwinARM64Flow(&out, f); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(out.String(), "bl ___aevix_invalid_integer_arithmetic") != test.wantGuard {
				t.Fatalf("guard mismatch:\n%s", out.String())
			}
		})
	}
}
