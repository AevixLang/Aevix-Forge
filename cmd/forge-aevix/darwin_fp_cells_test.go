package main

import (
	"aevixforge/internal/forge"
	"bytes"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestDarwinFloatCellsSurvivePrivateCalls(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	d := t.TempDir()
	src := filepath.Join(d, "main.aev")
	if err := os.WriteFile(src, []byte(`
func scramble(x: f64): f64 {
    let v: f64 = x;
    v += 2.0;
    return v * v;
}
let state: f64 = 3.0;
let total: f64 = 0.0;
let small: f32 = 16777216.0;
let one32: f32 = 1.0;
let i: i32 = 0;
while (i < 4) {
    total += scramble(state);
    state += 1.0;
    small += one32;
    i += 1;
}
print state, total, small;
`), 0600); err != nil {
		t.Fatal(err)
	}
	tools := filepath.Join(root, "backend", "build")
	fe, sema := filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema")
	for _, forward := range []bool{false, true} {
		opts := forge.DarwinOptions{EnableFloatCellRegisters: true, EnableFloatCellForwarding: forward}
		t.Run(fmt.Sprintf("forward=%v", forward), func(t *testing.T) {
			var asm bytes.Buffer
			if err := runTargetProfile(fe, sema, "", src, "darwin-arm64", &asm, opts, nil); err != nil {
				t.Fatal(err)
			}
			if strings.Count(asm.String(), "str d8,") < 2 || strings.Count(asm.String(), "ldr d8,") < 2 {
				t.Fatalf("want independent save/restore in caller and callee:\n%s", asm.String())
			}
			bin := filepath.Join(d, "fp-cells")
			if err := buildExecutableWithOptions(fe, sema, src, bin, opts); err != nil {
				t.Fatal(err)
			}
			var stderr bytes.Buffer
			cmd := exec.Command(bin)
			cmd.Stderr = &stderr
			got, err := cmd.Output()
			if err != nil || stderr.Len() != 0 || string(got) != "7.000000 174.000000 16777216.000000\n" {
				t.Fatalf("output %q, stderr %q, error %v", got, stderr.String(), err)
			}
		})
	}
}
