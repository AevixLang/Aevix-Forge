package forge

import (
	"strings"
	"testing"
)

func TestFloatToIntegerRejectsInvalidSourceWidth(t *testing.T) {
	f := Flow{Blocks: []Block{{Values: []Inst{
		{Op: F32Const, Imm: 0x3f800000}, {Op: FloatToI32, Imm: 32, A: 0},
	}, End: Term{Op: Ret, Value: 1}}}}
	if err := f.Verify(); err != nil {
		t.Fatal(err)
	}
	for _, width := range []int64{0, 64} {
		f.Blocks[0].Values[1].Imm = width
		if err := f.Verify(); err == nil || !strings.Contains(err.Error(), "invalid checked conversion") {
			t.Fatalf("width %d was accepted: %v", width, err)
		}
	}
}

func TestFloatConversionsAreTyped(t *testing.T) {
	f := Flow{Blocks: []Block{{Values: []Inst{
		{Op: Const, Imm: 123}, {Op: SignedToF32, A: 0},
		{Op: WidenF32, A: 1}, {Op: NarrowF64, A: 2},
	}, End: Term{Op: Ret, Value: 0}}}}
	if err := f.Verify(); err != nil {
		t.Fatal(err)
	}
	for i, op := range []Inst{{Op: WidenF32, A: 0}, {Op: NarrowF64, A: 1}, {Op: UnsignedToF64, A: 2}} {
		old := f.Blocks[0].Values[i+1]
		f.Blocks[0].Values[i+1] = op
		if err := f.Verify(); err == nil || !strings.Contains(err.Error(), "invalid conversion to floating value") {
			t.Fatalf("conversion accepted mismatched operand: %v", err)
		}
		f.Blocks[0].Values[i+1] = old
	}
}

func TestFloatingWidthsDoNotMix(t *testing.T) {
	f := Flow{Cells: 2, F32Cells: 1, F64Cells: 2, Blocks: []Block{{Values: []Inst{
		{Op: F32Const, Imm: 0x3f800000}, {Op: StoreF32, A: 0, B: 0},
		{Op: F64Const, Imm: 0x3ff0000000000000}, {Op: StoreF64, A: 1, B: 2},
		{Op: LoadF32, A: 0}, {Op: LoadF64, A: 1},
		{Op: AddF32, A: 0, B: 4}, {Op: Const},
	}, End: Term{Op: Ret, Value: 7}}}}
	if err := f.Verify(); err != nil {
		t.Fatal(err)
	}
	out := &f.Blocks[0].Values[6]
	*out = Inst{Op: CmpF64, A: 4, B: 5}
	if err := f.Verify(); err == nil || !strings.Contains(err.Error(), "floating binary operation") {
		t.Fatalf("mixed-width comparison accepted: %v", err)
	}
	*out = Inst{Op: StoreF64, A: 0, B: 5}
	if err := f.Verify(); err == nil || !strings.Contains(err.Error(), "floating cell access") {
		t.Fatalf("f64 write to f32 cell accepted: %v", err)
	}
}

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
		{"word into FP store", "floating cell access", func(f *Flow) { f.Blocks[0].Values[0].Op = Const }},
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
