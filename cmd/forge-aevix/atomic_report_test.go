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

func TestAtomicReportOutput(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	work := t.TempDir()
	data, err := os.ReadFile("../../examples/atomic_report_output.aev")
	if err != nil {
		t.Fatal(err)
	}
	write := func(path, contents string) {
		t.Helper()
		if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
			t.Fatal(err)
		}
	}
	src := filepath.Join(work, "main.aev")
	write(src, string(data))
	write(filepath.Join(work, "aevix.toml"), "[package]\nname = \"report\"\nversion = \"0.1.0\"\nentry = \"main.aev\"\n")
	ref := filepath.Join(root, "backend", "build")
	forge, llvm := filepath.Join(work, "forge"), filepath.Join(work, "llvm")
	if err := buildExecutable(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"), src, forge); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithTimeout(context.Background(), 20*time.Second)
	defer stop()
	build := exec.CommandContext(ctx, filepath.Join(root, "aevix"), "build", "-o", llvm)
	build.Dir = work
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("LLVM build: %v %s", err, out)
	}
	for i, exe := range []string{forge, llvm} {
		dir := t.TempDir()
		path := filepath.Join(dir, "отчёт.txt")
		blocked := filepath.Join(dir, "folder")
		if err := os.Mkdir(blocked, 0700); err != nil {
			t.Fatal(err)
		}
		sentinel := filepath.Join(blocked, "keep")
		write(sentinel, "old directory contents")
		run := func(path string, success bool) {
			t.Helper()
			runCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			var stderr bytes.Buffer
			cmd := exec.CommandContext(runCtx, exe, path)
			cmd.Stderr = &stderr
			out, err := cmd.Output()
			if success {
				if err != nil || string(out) != "saved\n" || stderr.Len() != 0 {
					t.Fatalf("backend %d: %v %q %q", i, err, out, stderr.String())
				}
			} else {
				var status *exec.ExitError
				if !errors.As(err, &status) || status.ExitCode() != 2 || len(out) != 0 || stderr.String() != "cannot replace report\n" {
					t.Fatalf("backend %d: %v %q %q", i, err, out, stderr.String())
				}
			}
		}
		for _, exists := range []bool{false, true} {
			if exists {
				write(path, strings.Repeat("obsolete contents", 10))
			}
			run(path, true)
			got, err := os.ReadFile(path)
			if err != nil || string(got) != "строк=2147483648\n" {
				t.Fatalf("backend %d: wrong replacement: %q %v", i, got, err)
			}
			info, err := os.Stat(path)
			if err != nil || info.Mode().Perm() != 0600 {
				t.Fatalf("backend %d: unexpected replacement permission: %v %v", i, info, err)
			}
		}
		run(blocked, false)
		run(filepath.Join(dir, "missing-parent", "out"), false)
		run("", false)
		got, err := os.ReadFile(sentinel)
		if err != nil || string(got) != "old directory contents" {
			t.Fatalf("backend %d: failure changed previous output: %q %v", i, got, err)
		}
		staging, err := filepath.Glob(filepath.Join(dir, ".aevix-output.*"))
		if err != nil || len(staging) != 0 {
			t.Fatalf("backend %d: output staging leaked: %v %v", i, staging, err)
		}
	}
}
