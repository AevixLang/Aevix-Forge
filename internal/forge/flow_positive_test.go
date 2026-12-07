package forge

import (
	"strings"
	"testing"
)

func TestPositiveI32DivisorProof(t *testing.T) {
	fixture := func() Flow {
		return Flow{Cells: 1, Blocks: []Block{
			{Params: 2, Values: []Inst{{Op: StoreCell, A: 1}, {Op: Const}, {Op: LoadCell}, {Op: Slt32, A: 3, B: 4}},
				Memory: map[int]CellRef{0: {}, 2: {}},
				End:    Term{Op: Branch, Value: 5, Yes: Edge{To: 1, Args: []int{0}}, No: Edge{To: 2}}},
			{Params: 1, Values: []Inst{{Op: LoadCell}, {Op: SDiv32, A: 0, B: 1}},
				Memory: map[int]CellRef{0: {}}, End: Term{Op: Ret, Value: 2}},
			{Values: []Inst{{Op: Const}}, End: Term{Op: Ret, Value: 0}},
		}}
	}
	for _, test := range []struct {
		name   string
		remove bool
		edit   func(*Flow)
	}{
		{"proven-on-true-edge", true, func(*Flow) {}},
		{"wrong-width", false, func(f *Flow) { f.Blocks[0].Values[3].Op = Slt }},
		{"false-edge", false, func(f *Flow) {
			f.Blocks[0].End.Yes, f.Blocks[0].End.No = f.Blocks[0].End.No, f.Blocks[0].End.Yes
		}},
		{"reassigned-before-branch", false, func(f *Flow) {
			b := &f.Blocks[0]
			b.Values = append(b.Values, Inst{Op: StoreCell, A: 0})
			b.Memory[4] = CellRef{}
		}},
		{"reassigned-in-target", false, func(f *Flow) {
			b := &f.Blocks[1]
			b.Values = []Inst{{Op: StoreCell, A: 0}, {Op: LoadCell}, {Op: SDiv32, A: 0, B: 2}}
			b.Memory[1] = CellRef{}
			b.End.Value = 3
		}},
		{"alternate-predecessor", false, func(f *Flow) {
			f.Blocks[2].End = Term{Op: Jump, Yes: Edge{To: 1, Args: []int{0}}}
		}},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := fixture()
			test.edit(&f)
			var asm strings.Builder
			if err := EmitDarwinARM64Flow(&asm, f); err != nil {
				t.Fatal(err)
			}
			if strings.Contains(asm.String(), "bl ___aevix_invalid_integer_arithmetic") == test.remove {
				t.Fatalf("unexpected divide guard:\n%s", asm.String())
			}
		})
	}
}
