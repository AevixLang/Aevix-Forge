package forge

import (
	"strings"
	"testing"
)

func TestDarwinArrayStaticIndexGuards(t *testing.T) {
	for _, test := range []struct {
		name  string
		word  int64
		guard bool
	}{
		{"lower", 0, false},
		{"upper-in-bounds", 2, false},
		{"uses-low-word", 1<<32 | 2, false},
		{"negative", -1, true},
		{"equal-size", 3, true},
		{"low-word-negative", 1 << 31, true},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := Flow{Arrays: []int{3}, Blocks: []Block{{Values: []Inst{
				{Op: Const, Imm: test.word},
				{Op: CheckIndex, A: 0},
				{Op: Const, Imm: 42},
				{Op: StoreElement, A: 1, B: 2},
				{Op: LoadElement, A: 1},
			}, End: Term{Op: Ret, Value: 4}}}}
			var out strings.Builder
			if err := EmitDarwinARM64Flow(&out, f); err != nil {
				t.Fatal(err)
			}
			s := out.String()
			if strings.Contains(s, "bl _exit") != test.guard ||
				strings.Contains(s, "[x10, x9, lsl #3]") != test.guard {
				t.Fatalf("unexpected guard/access pair:\n%s", s)
			}
		})
	}
}
