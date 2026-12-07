package main

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestTSVSummaryNativeParity(t *testing.T) {
	checkTSVNativeParity(t, "tsv_summary", []string{"main.aev", "aevix.toml"})
}

func TestTSVModulesNativeParity(t *testing.T) {
	checkTSVNativeParity(t, "tsv_modules", []string{"main.aev", "row.aev", "aevix.toml"})
}

func checkTSVNativeParity(t *testing.T, example string, sources []string) {
	t.Helper()
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	project := t.TempDir()
	for _, name := range sources {
		b, err := os.ReadFile(filepath.Join("../../examples", example, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(project, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	tools := filepath.Join(root, "backend", "build")
	forge := filepath.Join(project, "forge")
	if err := buildExecutable(filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema"), filepath.Join(project, "main.aev"), forge); err != nil {
		t.Fatal(err)
	}
	llvm := filepath.Join(project, "llvm")
	ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancel()
	build := exec.CommandContext(ctx, filepath.Join(root, "aevix"), "build", "-o", llvm)
	build.Dir = project
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("LLVM build: %v: %s", err, b)
	}
	const invalid = "tsv-summary: invalid row or row limit exceeded\n"
	for _, tt := range []struct {
		name, input, stdout, stderr string
		missing, noArgs             bool
		code                        int
	}{
		{name: "mixed-line-endings", input: "17\t2\r\n31\t4\n0\t1", stdout: "3 158\n"},
		{name: "empty", stdout: "0 0\n"},
		{name: "maximum", input: "1000000\t1000000\n", stdout: "1 1000000000000\n"},
		{name: "partial-then-bad", input: "17\t2\n99\tx\n", stderr: invalid, code: 2},
		{name: "out-of-range", input: "1000001\t1\n", stderr: invalid, code: 2},
		{name: "extra-field", input: "1\t1\t1\n", stderr: invalid, code: 2},
		{name: "blank", input: "\n", stderr: invalid, code: 2},
		{name: "long-line", input: "1\t1\n" + strings.Repeat("0", 65), stderr: "tsv-summary: cannot read input\n", code: 2},
		{name: "missing", missing: true, stderr: "tsv-summary: cannot open input\n", code: 2},
		{name: "usage", noArgs: true, stderr: "usage: tsv-summary INPUT.tsv\n", code: 2},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var args []string
			if !tt.noArgs {
				path := filepath.Join(project, tt.name+" путь.tsv")
				if !tt.missing {
					if err := os.WriteFile(path, []byte(tt.input), 0600); err != nil {
						t.Fatal(err)
					}
				}
				args = []string{path}
			}
			for _, exe := range []string{forge, llvm} {
				runCtx, stop := context.WithTimeout(context.Background(), 10*time.Second)
				cmd := exec.CommandContext(runCtx, exe, args...)
				var stderr bytes.Buffer
				cmd.Stderr = &stderr
				stdout, err := cmd.Output()
				deadline := runCtx.Err()
				stop()
				code := 0
				if err != nil {
					var exit *exec.ExitError
					if deadline != nil || !errors.As(err, &exit) {
						t.Fatalf("%s: %v", exe, err)
					}
					code = exit.ExitCode()
				}
				if code != tt.code || string(stdout) != tt.stdout || stderr.String() != tt.stderr {
					t.Fatalf("%s: %d %q %q", exe, code, stdout, stderr.String())
				}
			}
		})
	}
}
