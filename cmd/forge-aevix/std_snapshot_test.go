package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"

	"aevixforge/internal/forge"
)

func TestExplicitStandardLibrarySnapshot(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	tools := filepath.Join(root, "backend", "build")
	fe, sema := filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema")
	source := "../../examples/stdlib_math.aev"
	stdlib := filepath.Join(root, "stdlib")
	// Ambient overrides must not change the explicitly selected snapshot.
	t.Setenv("AEVIX_STDLIB", t.TempDir())
	t.Setenv("AEVIX_PATH", t.TempDir())
	var asm bytes.Buffer
	if err := runTargetWithSources(fe, sema, "", source, "linux-x86_64", stdlib, &asm, forge.DarwinOptions{}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if asm.Len() == 0 {
		t.Fatal("no assembly for std:math")
	}
	asm.Reset()
	if err := runTargetWithSources(fe, sema, "", source, "linux-x86_64", "", &asm, forge.DarwinOptions{}, nil, nil); err == nil || asm.Len() != 0 {
		t.Fatal("ambient standard-library root must not enable an import")
	}
	t.Run("missing and symlinked modules", func(t *testing.T) {
		dir := t.TempDir()
		for _, symlink := range []bool{false, true} {
			if symlink {
				if err := os.Symlink(filepath.Join(stdlib, "math.aev"), filepath.Join(dir, "math.aev")); err != nil {
					t.Fatal(err)
				}
			}
			if err := runTargetWithSources(fe, sema, "", source, "linux-x86_64", dir, &asm, forge.DarwinOptions{}, nil, nil); err == nil || asm.Len() != 0 {
				t.Fatal("must not fall back for an unavailable or symlinked module")
			}
		}
	})
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return
	}
	out := filepath.Join(t.TempDir(), "math")
	if err := buildExecutableWithSources(fe, sema, source, out, "darwin-arm64", stdlib, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	got, err := exec.Command(out, "-54", "24").CombinedOutput()
	if err != nil || string(got) != "6\n" {
		t.Fatalf("Forge stdout %q (%v)", got, err)
	}
}

func TestStandardModuleNamesAreBounded(t *testing.T) {
	for _, invalid := range []string{"", "../math", "/math", "math.aev", "math/other", "math:other", "Math"} {
		if validStandardModule(invalid) {
			t.Fatalf("accepted %q", invalid)
		}
	}
	if !validStandardModule("math") || !validStandardModule("utf8") {
		t.Fatal("rejected standard module name")
	}
}
