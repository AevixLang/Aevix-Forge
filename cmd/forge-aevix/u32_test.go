package main

import (
	"os"
	"runtime"
	"testing"
)

func TestCheckedU32DivRemErrors(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	for _, test := range []struct{ name, statement string }{
		{"division", "print max / zero;"},
		{"remainder", "print max % zero;"},
		{"compound", "max /= zero;"},
	} {
		t.Run(test.name, func(t *testing.T) {
			program := "let zero: u32 = 0; let max: u32 = 4294967295; print \"before\"; " +
				test.statement + " print \"after\";\n"
			checkIntegerTrap(t, root, program, "___aevix_invalid_integer_arithmetic", "integer division or remainder by zero\n")
		})
	}
}
