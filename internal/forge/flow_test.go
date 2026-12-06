package forge

import (
	"strings"
	"testing"
)

const loopIR = `forge-ir 1
block 0 2
jmp 1 %0 %1
block 1 2
%2 = const 0
%3 = eq %0 %2
br %3 2 %1 else 3 %0 %1
block 2 1
ret %0
block 3 2
%2 = const 1
%3 = sub %0 %2
%4 = add %1 %0
jmp 1 %3 %4
`

func TestFlowVerify(t *testing.T) {
	if _, err := ParseFlow([]byte(loopIR)); err != nil {
		t.Fatal(err)
	}
	for label, candidate := range map[string]string{
		"undefined":       strings.Replace(loopIR, "add %1 %0", "add %1 %5", 1),
		"bad-target":      strings.Replace(loopIR, "jmp 1 %0 %1", "jmp 9 %0 %1", 1),
		"entry-edge":      strings.Replace(loopIR, "jmp 1 %0 %1", "jmp 0 %0 %1", 1),
		"arity":           strings.Replace(loopIR, "jmp 1 %0 %1", "jmp 1 %0", 1),
		"condition-word":  strings.Replace(loopIR, "br %3", "br %1", 1),
		"edge-bool":       strings.Replace(loopIR, "br %3 2 %1", "br %3 2 %3", 1),
		"return-bool":     strings.Replace(loopIR, "ret %0", "%1 = eq %0 %0\nret %1", 1),
		"no-terminator":   strings.Replace(loopIR, "ret %0", "", 1),
		"post-terminator": strings.Replace(loopIR, "ret %0", "ret %0\n%1 = const 1", 1),
		"unreachable":     loopIR + "block 4 1\nret %0\n",
	} {
		t.Run(label, func(t *testing.T) {
			if _, err := ParseFlow([]byte(candidate)); err == nil {
				t.Fatal("accepted invalid IR")
			}
		})
	}
}
