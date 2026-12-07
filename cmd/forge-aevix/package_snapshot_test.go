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

func TestExplicitLockedWorkspace(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	tools := filepath.Join(root, "backend", "build")
	fe, sema := filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema")
	workspace, err := filepath.Abs("../../examples/locked_workspace")
	if err != nil {
		t.Fatal(err)
	}
	app := filepath.Join(workspace, "app")
	source := filepath.Join(app, "main.aev")
	var asm bytes.Buffer
	if err := runTargetWithWorkspace(fe, sema, "", source, "linux-x86_64", "", workspace, &asm, forge.DarwinOptions{}, nil, nil); err != nil || asm.Len() == 0 {
		t.Fatalf("locked package: assembly %d bytes; %v", asm.Len(), err)
	}
	asm.Reset()
	if err := runTargetWithWorkspace(fe, sema, "", source, "linux-x86_64", "", app, &asm, forge.DarwinOptions{}, nil, nil); err == nil || asm.Len() != 0 {
		t.Fatal("package outside selected workspace must be rejected")
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return
	}
	out := filepath.Join(t.TempDir(), "locked-app")
	if err := buildExecutableWithWorkspace(fe, sema, source, out, "darwin-arm64", "", workspace, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	actual, err := exec.Command(out).CombinedOutput()
	if err != nil || string(actual) != "42\n" {
		t.Fatalf("expected 42, stdout %q (%v)", actual, err)
	}
}

func TestPackageSnapshotRejectsUnpinnedAndSymlinkedPaths(t *testing.T) {
	dir := t.TempDir()
	root, err := os.OpenRoot(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	p := packageSnapshots{root: root, tree: t.TempDir()}
	target := t.TempDir()
	if err := os.Symlink(target, filepath.Join(dir, "external")); err != nil {
		t.Fatal(err)
	}
	for _, data := range []string{"{\"version\":\"0.1.0\"}", "{\"path\":\"external\"}", "{\"path\":\"../escape\"}", "{\"path\":\"/tmp\"}"} {
		if err := os.WriteFile(filepath.Join(dir, "aevix.lock"), []byte("{\"dependencies\":{\"p\":"+data+"}}"), 0600); err != nil {
			t.Fatal(err)
		}
		p.originals = nil
		if _, err := p.resolve("main.aev", "p:lib"); err == nil {
			t.Fatalf("accepted forbidden pin %s", data)
		}
	}
}
