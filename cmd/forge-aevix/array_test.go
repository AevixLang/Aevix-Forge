package main

import (
	"os"
	"runtime"
	"testing"
)

func TestFixedArrayBounds(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	for _, test := range []struct{ name, index, line string }{
		{"negative-load", "zero-one", "print a[i];"},
		{"upper-load", "3", "print a[i];"},
		{"upper-store-before-effects", "3", "a[i] = side();"},
		{"upper-compound-before-effects", "3", "a[i] /= side();"},
	} {
		t.Run(test.name, func(t *testing.T) {
			program := `func side(): i64 { let value: i64 = 10; print value; return value; }
let a: i64[3] = [3, 5, 7]; let zero: i32 = 0; let one: i32 = 1; let i: i32 = ` + test.index +
				`; print "before"; ` + test.line
			index := "3"
			if test.index == "zero-one" {
				index = "-1"
			}
			checkProgramTrap(t, root, program, "_exit", "before\narray index "+index+" out of bounds (size 3)\n", "")
		})
	}
}

func TestUnsignedArrayIndexKeepsReferenceDiagnostic(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	for _, tc := range []struct{ name, declaration string }{
		{"fixed", "let data: i64[3] = [1, 2, 3];"},
		{"slice", "let data = new i64[3];"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			prog := tc.declaration + ` let i: u32 = 4294967295; print "before"; print data[i];`
			checkProgramTrap(t, root, prog, "_exit", "before\narray index -1 out of bounds (size 3)\n", "")
		})
	}
}
