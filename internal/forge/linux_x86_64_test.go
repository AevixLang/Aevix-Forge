package forge

import (
	"strings"
	"testing"
)

func TestLinuxX8664ScalarABI(t *testing.T) {
	p := Program{Arity: 8, Result: 2, Values: []Inst{
		{Op: Arg, Imm: 6}, {Op: Arg, Imm: 7}, {Op: Mul, A: 0, B: 1},
	}}
	var out strings.Builder
	if err := EmitLinuxX8664(&out, p); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"aevix_forge_entry:", "40(%rsp), %rax", "48(%rsp), %rax", "imulq", ".note.GNU-stack"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %q in %s", want, out.String())
		}
	}
	p.Values[0].Imm = 8
	out.Reset()
	if err := EmitLinuxX8664(&out, p); err == nil || out.Len() != 0 {
		t.Fatal("invalid IR must not emit")
	}
}
