package forge

import "testing"

func TestVerifiedArrayIndex(t *testing.T) {
	fixture := func() Flow {
		return Flow{Arrays: []int{2, 3}, Blocks: []Block{{Params: 1, Values: []Inst{
			{Op: CheckIndex, A: 0, Imm: 1},
			{Op: Const, Imm: 42},
			{Op: StoreElement, A: 1, B: 2, Imm: 1},
			{Op: LoadElement, A: 1, Imm: 1},
		}, End: Term{Op: Ret, Value: 4}}}}
	}
	if err := fixture().Verify(); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		edit func(*Flow)
	}{
		{"unverified-index", func(f *Flow) { f.Blocks[0].Values[3].A = 0 }},
		{"other-array", func(f *Flow) { f.Blocks[0].Values[3].Imm = 0 }},
		{"array-unknown", func(f *Flow) { f.Blocks[0].Values[0].Imm = 2 }},
		{"aliased-store", func(f *Flow) { f.Blocks[0].Values[2].Imm = 0 }},
		{"capability-as-value", func(f *Flow) { f.Blocks[0].Values[2].B = 1 }},
		{"capability-return", func(f *Flow) { f.Blocks[0].End.Value = 1 }},
		{"capability-to-edge", func(f *Flow) {
			f.Blocks[0].End = Term{Op: Jump, Yes: Edge{To: 1, Args: []int{1}}}
			f.Blocks = append(f.Blocks, Block{Params: 1, End: Term{Op: Ret}})
		}},
		{"empty-array", func(f *Flow) { f.Arrays[0] = 0 }},
		{"frame-limit", func(f *Flow) { f.Arrays[0] = 64 }},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := fixture()
			test.edit(&f)
			if err := f.Verify(); err == nil {
				t.Fatal("accepted invalid checked array operation")
			}
		})
	}
}
