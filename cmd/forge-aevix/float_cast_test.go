package main

import (
	"os"
	"runtime"
	"testing"
)

func TestCheckedFloatToIntegerTraps(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	for _, tc := range []struct{ name, width, expr, call string }{
		{"nan", "f64", "zero / zero", "to_i32"},
		{"infinity", "f32", "one / zero", "to_u32"},
		{"positive-signed-end", "f32", "2147483648.0", "to_i32"},
		{"negative-signed-end", "f64", "-2147483649.0", "to_i32"},
		{"unsigned-upper-end", "f64", "4294967296.0", "to_u32"},
		{"negative-unsigned", "f32", "zero - one", "to_u32"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			source := "let zero: " + tc.width + " = 0.0; let one: " + tc.width + " = 1.0; let value: " +
				tc.width + " = " + tc.expr + "; print \"before\"; print " + tc.call + "(value); print \"unreachable\";"
			checkProgramTrap(t, root, source, "___aevix_invalid_numeric_conversion", "before\n", "numeric conversion out of range\n")
		})
	}
}
