package main

import (
	"os"
	"runtime"
	"testing"
)

func TestUnsigned64DivisionByZero(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	source := `let max: u64 = 18446744073709551615;
let zero: u64 = 0;
print "before";
let quotient: u64 = max / zero;
print quotient;
`
	checkProgramTrap(t, root, source, "___aevix_invalid_integer_arithmetic", "before\n", "integer division or remainder by zero\n")
}
