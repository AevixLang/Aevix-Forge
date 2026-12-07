package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDynamicSliceTraps(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	for _, tt := range []struct{ name, width, length string }{
		{"zero", "i32", "0"},
		{"negative", "i32", "zero - one"},
		{"over-byte-limit", "i32", "268435456"},
		{"unsigned-no-truncation", "u32", "4294967295"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			prog := "func count(): " + tt.width + " { let zero: i32 = 0; let one: i32 = 1; return " + tt.length +
				"; } let n: " + tt.width + " = count(); print \"before\"; let a = new i64[n]; print len(a);"
			checkProgramTrap(t, root, prog, "___aevix_invalid_array_length", "before\n", "invalid array length or allocation too large\n")
		})
	}
	for _, tt := range []struct{ name, expr string }{
		{"wide-positive-no-truncation", "to_i64(max) + four"},
		{"wide-negative-no-truncation", "zero - to_i64(max) + four"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			prog := `func count(): i64 {
    let max: u32 = 4294967295; let four: i64 = 4; let zero: i64 = 0;
    return ` + tt.expr + `;
}
let n: i64 = count(); print "before"; let a = new i64[n]; print len(a);
`
			checkProgramTrap(t, root, prog, "___aevix_invalid_array_length", "before\n", "invalid array length or allocation too large\n")
		})
	}
	t.Run("out-of-bounds-in-borrowed-callee", func(t *testing.T) {
		prog := `func write_at(a: i64[], at: i32): i64 {
    let val: i64 = 10;
    a[at] = val;
    return val;
}
let a = new i64[3];
let i: i32 = 3;
print "before";
write_at(a, i);
print "unreachable";
`
		checkProgramTrap(t, root, prog, "_exit", "before\narray index 3 out of bounds (size 3)\n", "")
	})
	t.Run("i32-cap-is-in-bytes", func(t *testing.T) {
		prog := `func count(): i32 { return 536870912; }
let n: i32 = count(); print "before"; let a = new i32[n]; print len(a);
`
		checkProgramTrap(t, root, prog, "___aevix_invalid_array_length", "before\n", "invalid array length or allocation too large\n")
	})
	for _, tt := range []struct{ name, index, line, actual string }{
		{"negative-index", "zero - one", "print a[i];", "-1"},
		{"upper-bound-before-rhs", "3", "a[i] = side();", "3"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			prog := `func count(): i32 { return 3; }
func side(): i64 { let value: i64 = 10; print value; return value; }
let n: i32 = count(); let a = new i64[n]; let zero: i32 = 0; let one: i32 = 1; let i: i32 = ` + tt.index +
				`; print "before"; ` + tt.line
			checkProgramTrap(t, root, prog, "_exit", "before\narray index "+tt.actual+" out of bounds (size 3)\n", "")
		})
	}
}

func TestLiteralSliceLengthErrors(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	tools := filepath.Join(root, "backend", "build")
	for _, tc := range []struct{ size, diagnostic string }{
		{"0", "new requires an explicit positive array size"},
		{"-1", "new requires an explicit positive array size"},
		{"268435456", "array size exceeds the allocation limit"},
	} {
		t.Run(tc.size, func(t *testing.T) {
			d := t.TempDir()
			src := filepath.Join(d, "main.aev")
			if err := os.WriteFile(src, []byte("let a = new i64["+tc.size+"]; print len(a);"), 0600); err != nil {
				t.Fatal(err)
			}
			var assembly bytes.Buffer
			err := run(filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema"), "", src, &assembly)
			if err == nil || !strings.Contains(err.Error(), tc.diagnostic) || assembly.Len() != 0 {
				t.Fatalf("Forge compile result: %v; output size %d", err, assembly.Len())
			}
			cmd := exec.Command(filepath.Join(root, "aevix"), "run", src)
			cmd.Dir = d
			out, err := cmd.CombinedOutput()
			if err == nil || !bytes.Contains(out, []byte(tc.diagnostic)) {
				t.Fatalf("reference compile result: %v, %q", err, out)
			}
		})
	}
}
