package forge

import (
	"os"
	"strings"
	"testing"
)

func TestLinuxX8664ControlFlow(t *testing.T) {
	example, err := os.ReadFile("../../examples/linux_flow.fir")
	if err != nil {
		t.Fatal(err)
	}
	flow, err := ParseFlow(example)
	if err != nil {
		t.Fatal(err)
	}
	var out strings.Builder
	if err := EmitLinuxX8664Flow(&out, flow); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"jmp .Lforge_linux_block_1", "setb %al", "setl %al", "sete %al", "movzbq"} {
		if !strings.Contains(out.String(), s) {
			t.Fatalf("missing assembly %q", s)
		}
	}
	flow.Epochs = 1
	out.Reset()
	if err := EmitLinuxX8664Flow(&out, flow); err == nil || out.Len() != 0 {
		t.Fatal("unsupported epoch shape must emit nothing")
	}
}
