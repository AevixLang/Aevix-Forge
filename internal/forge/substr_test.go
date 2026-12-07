package forge

import (
	"strings"
	"testing"
)

func TestVerifiedSubstringLifetime(t *testing.T) {
	verify := func(owner int, packed int64) error {
		f := Flow{Cells: 2, TextCells: 3, Texts: []string{"", "x"}, Epochs: 1,
			Blocks: []Block{{Values: []Inst{{Op: Const}, {Op: Const, Imm: 1},
				{Op: EpochBegin, Imm: 1}, {Op: SetText, Imm: 1}, {Op: SubstrText, A: 1, Imm: packed},
				{Op: EpochEnd, Imm: 1}},
				End: Term{Op: Ret, Value: 0}}}}
		if owner != 0 {
			f.TextOwners = map[int]int{1: owner}
		}
		return (Module{Functions: []Flow{f}, Program: true}).Verify()
	}
	if err := verify(1, 0x100); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		owner int
		ids   int64
		want  string
	}{
		{0, 0x100, "active owner"},
		{1, 0x10000, "prior word indices"},
		{1, 0xff00, "prior word indices"},
	} {
		if err := verify(tc.owner, tc.ids); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Fatalf("want %q; got %v", tc.want, err)
		}
	}
}
