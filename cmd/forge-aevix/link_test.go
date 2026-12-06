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

func TestExecutableCommand(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	fe := filepath.Join(root, "backend", "build", "aevix-frontend")
	se := filepath.Join(root, "backend", "build", "aevix-sema")
	d := t.TempDir()
	driver := filepath.Join(d, "forge-aevix")
	invoke := func(exe string, args ...string) ([]byte, error) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 40*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, args...)
		b, err := cmd.CombinedOutput()
		if ctx.Err() != nil {
			t.Fatalf("%s: %v", exe, ctx.Err())
		}
		return b, err
	}
	if b, err := invoke("go", "build", "-o", driver, "."); err != nil {
		t.Fatalf("build driver: %v\n%s", err, b)
	}
	src, err := filepath.Abs("../../examples/standalone_report.aev")
	if err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(d, "report with spaces")
	args := []string{"-frontend", fe, "-sema", se, "-program", "-o", output, src}
	if b, err := invoke(driver, args...); err != nil {
		t.Fatalf("standalone build: %v\n%s", err, b)
	}
	if b, err := invoke(output); err != nil || string(b) != "20 210 -210\n0\n" {
		t.Fatalf("standalone run: %v %q", err, b)
	}
	initial, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	intact := func() {
		t.Helper()
		got, err := os.ReadFile(output)
		if err != nil || !bytes.Equal(got, initial) {
			t.Fatalf("previous executable changed: %v", err)
		}
		dirs, err := filepath.Glob(filepath.Join(d, ".forge-link-*"))
		if err != nil || len(dirs) > 0 {
			t.Fatalf("left temporary output: %v %v", dirs, err)
		}
	}
	bad := filepath.Join(d, "invalid.aev")
	if err := os.WriteFile(bad, []byte("print unknown;\n"), 0600); err != nil {
		t.Fatal(err)
	}
	args[len(args)-1] = bad
	if b, err := invoke(driver, args...); err == nil || !strings.Contains(string(b), "native sema") {
		t.Fatalf("expected sema rejection: %v %q", err, b)
	}
	intact()
	args[len(args)-1] = src
	// Put a real checker beside an invalid runtime object to force an actual
	// linker failure without modifying the trusted reference toolchain.
	toolDir := filepath.Join(d, "bad runtime")
	if err := os.Mkdir(toolDir, 0700); err != nil {
		t.Fatal(err)
	}
	badSema := filepath.Join(toolDir, "aevix-sema")
	// Some local toolchains resolve their shared libraries via @loader_path.
	// Use a wrapper so the underlying known checker stays in its own directory.
	if err := os.WriteFile(badSema, []byte("#!/bin/sh\nexec "+shQuote(se)+" \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(toolDir, "runtime.o"), []byte("invalid object\n"), 0600); err != nil {
		t.Fatal(err)
	}
	args[3] = badSema
	if b, err := invoke(driver, args...); err == nil || !strings.Contains(string(b), "native link") {
		t.Fatalf("expected link rejection: %v %q", err, b)
	}
	intact()
	args[3] = se
	blocked := filepath.Join(d, "unrelated")
	if err := os.WriteFile(blocked, []byte("user document"), 0600); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(d, "alias")
	if err := os.Symlink(output, alias); err != nil {
		t.Fatal(err)
	}
	for _, target := range []string{blocked, alias, src} {
		args[6] = target
		if b, err := invoke(driver, args...); err == nil {
			t.Fatalf("overwrote %s: %q", target, b)
		}
	}
	if b, err := os.ReadFile(blocked); err != nil || string(b) != "user document" {
		t.Fatalf("document changed: %v", err)
	}
	args[6] = output
	if b, err := invoke(driver, args...); err != nil {
		t.Fatalf("rebuild existing executable: %v\n%s", err, b)
	}
	if b, err := invoke(output); err != nil || string(b) != "20 210 -210\n0\n" {
		t.Fatalf("rebuilt run: %v %q", err, b)
	}
}

func shQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'" }
