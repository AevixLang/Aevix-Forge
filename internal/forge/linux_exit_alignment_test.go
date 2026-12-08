package forge

import (
	"fmt"
	"strings"
	"testing"
)

func TestLinuxLeafExitAlignsStack(t *testing.T) {
	leaf := Flow{Void: true, Blocks: []Block{{Values: []Inst{{Op: Const, Imm: 7}}, End: Term{Op: Exit, Value: 0}}}}
	var asm strings.Builder
	emitLinuxScalarFlow(&asm, leaf, 1, 0, true, true, []Flow{{}, leaf}, false, false)
	var frame int
	found := false
	for _, line := range strings.Split(asm.String(), "\n") {
		if _, err := fmt.Sscanf(strings.TrimSpace(line), "subq $%d, %%rsp", &frame); err == nil {
			found = true
			break
		}
	}
	if !found || frame%16 != 8 || !strings.Contains(asm.String(), "call exit@PLT") {
		t.Fatalf("private leaf exit without SysV call alignment:\n%s", asm.String())
	}
}
