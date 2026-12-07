package forge

import "testing"

func TestVerifyArrayCopy(t *testing.T) {
	f := Flow{Arrays: []int{2, 2, 3}, Blocks: []Block{{Values: []Inst{
		{Op: CopyArray, A: 1, B: 0}, {Op: Const},
	}, End: Term{Op: Ret, Value: 1}}}}
	if err := f.Verify(); err != nil {
		t.Fatal(err)
	}
	for _, inst := range []Inst{
		{Op: CopyArray, A: 1, B: 2}, {Op: CopyArray, A: 3}, {Op: CopyArray, B: -1}, {Op: CopyArray, Imm: 1},
	} {
		f.Blocks[0].Values[0] = inst
		if err := f.Verify(); err == nil {
			t.Fatalf("accepted invalid copy %v", inst)
		}
	}
	f.Blocks[0].Values[0] = Inst{Op: CopyArray}
	f.Blocks[0].End.Value = 0
	if err := f.Verify(); err == nil {
		t.Fatal("array copy returned a scalar word")
	}
}
