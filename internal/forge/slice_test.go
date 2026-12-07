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
		{"unsigned-without-narrow", func(f *Flow) { f.SliceUnsigned = 1 }},
		{"width-outside-descriptors", func(f *Flow) { f.SliceNarrow = 4 }},
		{"missing-allocation", func(f *Flow) { f.Blocks[0].Values[1] = Inst{Op: Const} }},
		{"length-before-allocation", func(f *Flow) { f.Blocks[0].Values[0] = Inst{Op: LenSlice} }},
		{"unchecked-index", func(f *Flow) { f.Blocks[0].Values[4].A = 0 }},
		{"other-slice", func(f *Flow) { f.Blocks[0].Values[4].Imm = 1 }},
		{"index-as-word", func(f *Flow) { f.Blocks[0].Values[3].B = 3 }},
		{"index-as-return", func(f *Flow) { f.Blocks[0].End.Value = 3 }},
		{"descriptor-as-return", func(f *Flow) { f.Blocks[0].End.Value = 1 }},
		{"index-to-edge", func(f *Flow) {
			f.Blocks[0].End = Term{Op: Jump, Yes: Edge{To: 1, Args: []int{3}}}
			f.Blocks = append(f.Blocks, Block{Params: 1, End: Term{Op: Ret}})
		}},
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

func TestSliceAllocationDominance(t *testing.T) {
	fixture := func() Flow {
		return Flow{Slices: 1, Blocks: []Block{
			{Params: 1, Values: []Inst{{Op: Const, Imm: 0}, {Op: Eq, A: 0, B: 1}},
				End: Term{Op: Branch, Value: 2, Yes: Edge{To: 1}, No: Edge{To: 2}}},
			{End: Term{Op: Jump, Yes: Edge{To: 3}}},
			{End: Term{Op: Jump, Yes: Edge{To: 3}}},
			{Values: []Inst{{Op: Const, Imm: 3}, {Op: AllocSlice, A: 0}},
				End: Term{Op: Jump, Yes: Edge{To: 4}}},
			{Values: []Inst{{Op: LenSlice}}, End: Term{Op: Ret, Value: 0}},
		}}
	}
	if err := fixture().Verify(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		modify func(*Flow)
	}{
		{"bypass-allocation", func(f *Flow) { f.Blocks[1].End.Yes.To = 4 }},
		{"reenter-allocation", func(f *Flow) {
			f.Blocks[4].Values = append(f.Blocks[4].Values, Inst{Op: Const}, Inst{Op: Eq, A: 0, B: 1})
			f.Blocks[4].End = Term{Op: Branch, Value: 2, Yes: Edge{To: 3}, No: Edge{To: 5}}
			f.Blocks = append(f.Blocks, Block{Values: []Inst{{Op: Const}}, End: Term{Op: Ret, Value: 0}})
		}},
		{"same-block-use-before-allocation", func(f *Flow) {
			f.Blocks[3].Values = append([]Inst{{Op: LenSlice}}, f.Blocks[3].Values...)
			f.Blocks[3].Values[2].A = 1
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := fixture()
			tc.modify(&f)
			if err := f.Verify(); err == nil {
				t.Fatal("accepted invalid allocation path")
			}
		})
	}
}

func TestRootSliceAcrossEpoch(t *testing.T) {
	f := Flow{Slices: 1, Epochs: 1, Blocks: []Block{{Params: 1, Values: []Inst{
		{Op: AllocSlice, A: 0},
		{Op: EpochBegin, Imm: 1},
		{Op: CheckSliceIndex, A: 0},
		{Op: StoreSliceElement, A: 3, B: 0},
		{Op: EpochEnd, Imm: 1},
		{Op: LenSlice},
	}, End: Term{Op: Ret, Value: 6}}}}
	if err := f.Verify(); err != nil {
		t.Fatal(err)
	}
	f.Blocks[0].Values[0], f.Blocks[0].Values[1] = f.Blocks[0].Values[1], f.Blocks[0].Values[0]
	if err := f.Verify(); err == nil {
		t.Fatal("accepted a root slice whose allocation can be rolled back")
	}
}

func TestEpochSliceActivation(t *testing.T) {
	fixture := func() Flow {
		return Flow{Slices: 1, Epochs: 1, SliceOwners: map[int]int{0: 1}, Blocks: []Block{{Params: 1, Values: []Inst{
			{Op: EpochBegin, Imm: 1},
			{Op: AllocSlice, A: 0},
			{Op: CheckSliceIndex, A: 0},
			{Op: LoadSliceElement, A: 3},
			{Op: EpochEnd, Imm: 1},
		}, End: Term{Op: Ret, Value: 4}}}}
	}
	if err := fixture().Verify(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name   string
		modify func(*Flow)
	}{
		{"use-after-end", func(f *Flow) {
			f.Blocks[0].Values[3], f.Blocks[0].Values[4] = Inst{Op: EpochEnd, Imm: 1}, Inst{Op: LenSlice}
			f.Blocks[0].End.Value = 5
		}},
		{"stale-index-after-end", func(f *Flow) {
			f.Blocks[0].Values[3], f.Blocks[0].Values[4] = f.Blocks[0].Values[4], f.Blocks[0].Values[3]
			f.Blocks[0].End.Value = 5
		}},
		{"wrong-owner", func(f *Flow) { f.SliceOwners[0] = 2 }},
		{"allocate-before-owner", func(f *Flow) {
			f.Blocks[0].Values[0], f.Blocks[0].Values[1] = f.Blocks[0].Values[1], f.Blocks[0].Values[0]
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := fixture()
			tc.modify(&f)
			if err := f.Verify(); err == nil {
				t.Fatal("accepted invalid epoch slice")
			}
		})
	}
}
