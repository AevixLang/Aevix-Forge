package main

import "testing"

func TestParseDisabledOptimizations(t *testing.T) {
	defaults, err := parseDisabledOptimizations("")
	if err != nil || defaults.DisableCellRegisters || defaults.DisableWordTemps {
		t.Fatalf("bad default: %+v %v", defaults, err)
	}
	both, err := parseDisabledOptimizations("word-temps,cell-regs")
	if err != nil || !both.DisableCellRegisters || !both.DisableWordTemps {
		t.Fatalf("bad combined options: %+v %v", both, err)
	}
	for _, input := range []string{"unknown", "word-temps,"} {
		if _, err := parseDisabledOptimizations(input); err == nil {
			t.Fatalf("accepted %q", input)
		}
	}
}
