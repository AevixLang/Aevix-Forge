package main

import "testing"

func TestParseDisabledOptimizations(t *testing.T) {
	defaults, err := parseDisabledOptimizations("")
	if err != nil || defaults.DisableCellRegisters || defaults.DisableWordTemps || defaults.DisableReciprocalI64 || defaults.DisableReciprocalHoisting {
		t.Fatalf("bad default: %+v %v", defaults, err)
	}
	both, err := parseDisabledOptimizations("word-temps,cell-regs,reciprocal-i64,hoist-reciprocal-i64")
	if err != nil || !both.DisableCellRegisters || !both.DisableWordTemps || !both.DisableReciprocalI64 || !both.DisableReciprocalHoisting {
		t.Fatalf("bad combined options: %+v %v", both, err)
	}
	for _, input := range []string{"unknown", "word-temps,"} {
		if _, err := parseDisabledOptimizations(input); err == nil {
			t.Fatalf("accepted %q", input)
		}
	}
}
