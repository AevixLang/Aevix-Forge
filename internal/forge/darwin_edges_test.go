package forge

import (
	"strings"
	"testing"
)

func TestDarwinSkipsOnlyInPlaceStackEdgeMoves(t *testing.T) {
	for _, test := range []struct {
		name  string
		b     Block
		want  []string
		avoid []string
	}{
		{
			name:  "stack-identities-with-swap",
			b:     Block{Params: 3, End: Term{Op: Jump, Yes: Edge{To: 1, Args: []int{0, 2, 1}}}},
			want:  []string{"ldr x1, [sp, #16]", "ldr x2, [sp, #8]", "str x1, [sp, #8]", "str x2, [sp, #16]"},
			avoid: []string{"ldr x0", "str x0"},
		},
		{
			name: "same-numbered-register-result",
			b: Block{Params: 1, Values: []Inst{{Op: Const, Imm: 91}, {Op: Const, Imm: 27}},
				End: Term{Op: Jump, Yes: Edge{To: 1, Args: []int{0, 1, 2}}}},
			want:  []string{"mov x1, x13", "str x1, [sp, #8]", "str x2, [sp, #16]"},
			avoid: []string{"ldr x0", "str x0"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			f := Flow{Blocks: []Block{test.b, {Params: 3, End: Term{Op: Ret, Value: 1}}}}
			var out strings.Builder
			if err := EmitDarwinARM64Flow(&out, f); err != nil {
				t.Fatal(err)
			}
			_, body, ok := strings.Cut(out.String(), "Lforge_block_0_0:\n")
			if !ok {
				t.Fatal("missing entry block")
			}
			body, _, _ = strings.Cut(body, "Lforge_block_0_1:\n")
			for _, s := range test.want {
				if !strings.Contains(body, s) {
					t.Fatalf("missing %q:\n%s", s, body)
				}
			}
			for _, s := range test.avoid {
				if strings.Contains(body, s) {
					t.Fatalf("unexpected %q:\n%s", s, body)
				}
			}
		})
	}
}
