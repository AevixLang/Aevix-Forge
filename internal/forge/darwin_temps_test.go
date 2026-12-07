package forge

import (
	"strings"
	"testing"
)

func TestDarwinBlockTempsPressureAndABI(t *testing.T) {
	b := Block{Params: 1, Values: []Inst{
		{Op: Const, Imm: 11}, {Op: Const, Imm: 12}, {Op: Const, Imm: 13}, {Op: Const, Imm: 14},
		{Op: Add, A: 1, B: 4}, {Op: Add, A: 2, B: 3}, {Op: Add, A: 5, B: 6},
	}, End: Term{Op: Ret, Value: 7}}
	regs := darwinBlockTemps(b, false)
	for i, want := range []int{0, 13, 14, 15, 0, 13, 14, 13} {
		if regs[i] != want {
			t.Fatalf("value %d: register %d, want %d", i, regs[i], want)
		}
	}
	var out strings.Builder
	if err := EmitDarwinARM64Flow(&out, Flow{Blocks: []Block{b}}); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"movz x13, #11", "str x9, [sp, #32]", "add x13, x13, x10", "add x14, x14, x15", "mov x0, x13"} {
		if !strings.Contains(out.String(), part) {
			t.Fatalf("missing %q:\n%s", part, out.String())
		}
	}
	b.Values = append(b.Values, Inst{Op: PrintWord, A: 7})
	if got := darwinBlockTemps(b, false); got != ([256]int{}) {
		t.Fatalf("allocated across print: %v", got[:9])
	}
}
