package main

import (
	"os"
	"runtime"
	"testing"
)

func TestFixedArrayDivideAssignment(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	checkIntegerTrap(t, root,
		`let a: i64[2] = [12, 4]; let zero: i64 = 0; print "before"; a[0] /= zero;`,
		"___aevix_invalid_integer_arithmetic", "integer division or remainder by zero\n")
}
