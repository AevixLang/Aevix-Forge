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
	usage := "usage: tsv-summary INPUT.tsv\n"
	if example == "tsv_modules" {
		usage = "usage: tsv-summary INPUT.tsv [OUTPUT.json]\n"
		checkTSVReportFiles(t, project, forge, llvm)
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
		{name: "usage", noArgs: true, stderr: usage, code: 2},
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

func checkTSVReportFiles(t *testing.T, project string, executables ...string) {
	t.Helper()
	valid := filepath.Join(project, "report valid.tsv")
	invalid := filepath.Join(project, "report invalid.tsv")
	for path, data := range map[string]string{valid: "2\t3\r\n4\t5", invalid: "2\t3\n?\t0\n"} {
		if err := os.WriteFile(path, []byte(data), 0600); err != nil {
			t.Fatal(err)
		}
	}
	output := filepath.Join(project, "отчёт.json")
	blocked := filepath.Join(project, "keep")
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}
	const sentinel = "old report\n"
	const want = "{\"rows\":2,\"total_cents\":26}\n"
	for _, exe := range executables {
		if err := os.WriteFile(output, []byte(sentinel), 0600); err != nil {
			t.Fatal(err)
		}
		for _, tc := range []struct {
			input, path, message, contents string
			code                           int
		}{
			{invalid, output, "tsv-summary: invalid row or row limit exceeded\n", sentinel, 2},
			{valid, output, "", want, 0},
			{valid, blocked, "tsv-summary: cannot replace report\n", want, 2},
		} {
			ctx, stop := context.WithTimeout(context.Background(), 10*time.Second)
			cmd := exec.CommandContext(ctx, exe, tc.input, tc.path)
			var stderr bytes.Buffer
			cmd.Stderr = &stderr
			stdout, err := cmd.Output()
			deadline := ctx.Err()
			stop()
			code := 0
			if err != nil {
				var exit *exec.ExitError
				if deadline != nil || !errors.As(err, &exit) {
					t.Fatalf("%s: %v", exe, err)
				}
				code = exit.ExitCode()
			}
			if code != tc.code || len(stdout) != 0 || stderr.String() != tc.message {
				t.Fatalf("%s: %d %q %q", exe, code, stdout, stderr.String())
			}
			got, err := os.ReadFile(output)
			if err != nil || string(got) != tc.contents {
				t.Fatalf("%s: report %q: %v", exe, got, err)
			}
			leftovers, err := filepath.Glob(filepath.Join(project, ".aevix-output.*"))
			if err != nil || len(leftovers) != 0 {
				t.Fatalf("%s: output leftovers %v: %v", exe, leftovers, err)
			}
		}
	}
}
