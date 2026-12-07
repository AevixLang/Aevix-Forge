package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCheckedI32ConversionErrors(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	tools := filepath.Join(root, "backend", "build")
	for _, case_ := range []struct{ name, expr string }{
		{"above", "max + one"},
		{"below", "((zero - max) - one) - one"},
	} {
		t.Run(case_.name, func(t *testing.T) {
			d := t.TempDir()
			write := func(name, text string) string {
				t.Helper()
				p := filepath.Join(d, name)
				if err := os.WriteFile(p, []byte(text), 0600); err != nil {
					t.Fatal(err)
				}
				return p
			}
			source := write("main.aev", "let zero: i64 = 0; let one: i64 = 1; let max: i64 = 2147483647;\n"+
				"let bad: i64 = "+case_.expr+"; print \"before\"; print to_i64(to_i32(bad)); print \"after\";\n")
			write("aevix.toml", "[package]\nname = \"castprobe\"\nversion = \"0.1.0\"\nentry = \"main.aev\"\n")
			var assembly bytes.Buffer
			if err := run(filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema"), "", source, &assembly); err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(assembly.String(), "bl ___aevix_invalid_numeric_conversion") {
				t.Fatal("missing conversion guard")
			}
			write("forge.s", assembly.String())
			invoke := func(exe string, args ...string) (string, string, int) {
				t.Helper()
				ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
				defer cancel()
				cmd := exec.CommandContext(ctx, exe, args...)
				cmd.Dir = d
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				out, err := cmd.Output()
				status := 0
				if err != nil {
					exit, ok := err.(*exec.ExitError)
					if !ok || ctx.Err() != nil {
						t.Fatalf("%s: %v", exe, err)
					}
					status = exit.ExitCode()
				}
				return string(out), stderr.String(), status
			}
			forge, reference := filepath.Join(d, "forge-bin"), filepath.Join(d, "reference-bin")
			if _, err, status := invoke("xcrun", "clang", "-arch", "arm64", "forge.s", filepath.Join(tools, "runtime.o"), "-lm", "-o", forge); status != 0 {
				t.Fatal(err)
			}
			if _, err, status := invoke(filepath.Join(root, "aevix"), "build", "-o", reference); status != 0 {
				t.Fatal(err)
			}
			a, b, c := invoke(forge)
			x, y, z := invoke(reference)
			if a != "before\n" || b != "numeric conversion out of range\n" || c != 1 || a != x || b != y || c != z {
				t.Fatalf("Forge %d %q %q; LLVM %d %q %q", c, a, b, z, x, y)
			}
		})
	}
}
