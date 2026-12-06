package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
	"time"
)

func TestStandaloneScalarProgram(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	fe := filepath.Join(root, "backend", "build", "aevix-frontend")
	se := filepath.Join(root, "backend", "build", "aevix-sema")
	d := t.TempDir()
	write := func(name string, b []byte) string {
		t.Helper()
		p := filepath.Join(d, name)
		if err := os.WriteFile(p, b, 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	src, err := os.ReadFile("../../examples/standalone_report.aev")
	if err != nil {
		t.Fatal(err)
	}
	file := write("report.aev", src)
	var out bytes.Buffer
	if err := run(fe, se, "", file, &out); err != nil {
		t.Fatal(err)
	}
	write("report.s", out.Bytes())
	call := func(exe string, args ...string) []byte {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, args...)
		cmd.Dir = d
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		b, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", exe, args, err, stderr.Bytes())
		}
		return b
	}
	call("xcrun", "clang", "-arch", "arm64", "-Wl,-dead_strip", "report.s", "-o", "report")
	got := call(filepath.Join(d, "report"))
	want := call(filepath.Join(root, "aevix"), "run", file)
	if string(got) != "20 210 -210\n0\n" || !bytes.Equal(got, want) {
		t.Fatalf("Forge %q; LLVM %q", got, want)
	}
}
