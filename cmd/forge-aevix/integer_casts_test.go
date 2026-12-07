package main

import (
	"os"
	"runtime"
	"testing"
)

func TestIntegerCastBoundaries(t *testing.T) {
	checkStandalone(t, "integer_casts.aev",
		"-2147483648 9223372036854775807 4294967295 2147483647\n4294967295 9223372036854775807 18446744073709551615 -1 9223372036854775807\n42 17\n")
}

func TestIntegerCastRangeErrors(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	for _, test := range []struct{ name, declaration, result string }{
		{"negative-i64", "let x: i64 = -9223372036854775808;", "to_u64(x)"},
		{"negative-i32", "let x: i32 = -1;", "to_u64(x)"},
		{"negative-i32-to-u32", "let x: i32 = -1;", "to_u32(x)"},
		{"high-u32-to-i32", "let x: u32 = 2147483648;", "to_i32(x)"},
		{"high-u64-to-i32", "let x: u64 = 18446744073709551615;", "to_i32(x)"},
		{"high-u64-to-u32", "let x: u64 = 4294967296;", "to_u32(x)"},
	} {
		t.Run(test.name, func(t *testing.T) {
			checkIntegerTrap(t, root, test.declaration+"\nprint \"before\"; print "+test.result+"; print \"after\";\n",
				"___aevix_invalid_numeric_conversion", "numeric conversion out of range\n")
		})
	}
}
