package forge

import (
	"strings"
	"testing"
)

func TestF64FlowKeepsValuesAndCellsSeparate(t *testing.T) {
	fixture := func() Flow {
		return Flow{Cells: 1, F64Cells: 1, Blocks: []Block{{Values: []Inst{
			{Op: F64Const, Imm: 0x3ff0000000000000}, {Op: StoreF64, A: 0, B: 0},
			{Op: LoadF64}, {Op: AddF64, A: 0, B: 2}, {Op: Const},
		}, End: Term{Op: Ret, Value: 4}}}}
	}
	if err := fixture().Verify(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, diagnostic string
		mutate           func(*Flow)
	}{
		{"word into FP store", "f64 cell access", func(f *Flow) { f.Blocks[0].Values[0].Op = Const }},
		{"FP returned as word", "ret requires a word", func(f *Flow) { f.Blocks[0].End.Value = 3 }},
		{"word reads FP cell", "invalid cell", func(f *Flow) {
			f.Blocks[0].Memory = map[int]CellRef{2: {Index: 0}}
			f.Blocks[0].Values[2] = Inst{Op: LoadCell}
		}},
		{"undefined FP operand", "binary operation", func(f *Flow) { f.Blocks[0].Values[3].B = 4 }},
		{"invalid predicate", "binary operation", func(f *Flow) {
			f.Blocks[0].Values[3] = Inst{Op: CmpF64, A: 0, B: 2, Imm: fpGE + 1}
		}},
		{"type overlap", "invalid f64 cells", func(f *Flow) { f.TextCells, f.Texts = 1, []string{""} }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := fixture()
			tc.mutate(&f)
			err := f.verify(nil, true)
			if err == nil || !strings.Contains(err.Error(), tc.diagnostic) {
				t.Fatalf("want %q, got %v", tc.diagnostic, err)
			}
		})
	}
}
