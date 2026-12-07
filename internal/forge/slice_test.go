package forge

import "testing"

func TestVerifiedSliceDescriptor(t *testing.T) {
	fixture := func() Flow {
		return Flow{Slices: 2, Blocks: []Block{{Params: 1, Values: []Inst{
			{Op: AllocSlice, A: 0},
			{Op: AllocSlice, A: 0, Imm: 1},
			{Op: CheckSliceIndex, A: 0},
			{Op: StoreSliceElement, A: 3, B: 0},
			{Op: LoadSliceElement, A: 3},
		}, End: Term{Op: Ret, Value: 5}}}}
	}
	if err := fixture().Verify(); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		edit func(*Flow)
	}{
		{"duplicate-allocation", func(f *Flow) { f.Blocks[0].Values[1].Imm = 0 }},
		{"missing-allocation", func(f *Flow) { f.Blocks[0].Values[1] = Inst{Op: Const} }},
		{"length-before-allocation", func(f *Flow) { f.Blocks[0].Values[0] = Inst{Op: LenSlice} }},
		{"allocation-in-later-block", func(f *Flow) {
			f.Blocks = append(f.Blocks, f.Blocks[0])
			f.Blocks[0] = Block{Params: 1, End: Term{Op: Jump, Yes: Edge{To: 1, Args: []int{0}}}}
		}},
		{"unchecked-index", func(f *Flow) { f.Blocks[0].Values[4].A = 0 }},
		{"other-slice", func(f *Flow) { f.Blocks[0].Values[4].Imm = 1 }},
		{"index-as-word", func(f *Flow) { f.Blocks[0].Values[3].B = 3 }},
		{"index-as-return", func(f *Flow) { f.Blocks[0].End.Value = 3 }},
		{"descriptor-as-return", func(f *Flow) { f.Blocks[0].End.Value = 1 }},
		{"index-to-edge", func(f *Flow) {
			f.Blocks[0].End = Term{Op: Jump, Yes: Edge{To: 1, Args: []int{3}}}
			f.Blocks = append(f.Blocks, Block{Params: 1, End: Term{Op: Ret}})
		}},
		{"root-frame-only", func(f *Flow) { f.Epochs = 1 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := fixture()
			test.edit(&f)
			if err := f.Verify(); err == nil {
				t.Fatal("accepted invalid slice operation")
			}
		})
	}
}
