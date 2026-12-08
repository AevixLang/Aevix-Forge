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

func TestStandardCheckedOpenInput(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	tools := filepath.Join(root, "backend", "build")
	fe, sema := filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema")
	source := "../../examples/stdlib_open_input.aev"
	stdlib := filepath.Join(root, "stdlib")
	var asm bytes.Buffer
	if err := runTargetWithSources(fe, sema, "", source, "linux-x86_64", stdlib, &asm, forge.DarwinOptions{}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(asm.Bytes(), []byte("call __aevix_file_open_checked@PLT")) {
		t.Fatal("missing checked runtime call")
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return
	}
	work := t.TempDir()
	exe := filepath.Join(work, "open-input")
	if err := buildExecutableWithSources(fe, sema, source, exe, "darwin-arm64", stdlib, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(work, "hello world.tsv"), []byte("snow\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ path, out string }{{"hello world.tsv", "0\nsnow\n"}, {"missing.tsv", "4\n"}, {"", "2\n"}} {
		cmd := exec.Command(exe, test.path)
		cmd.Dir = work
		var diagnostics bytes.Buffer
		cmd.Stderr = &diagnostics
		actual, err := cmd.Output()
		if err != nil || string(actual) != test.out || diagnostics.Len() != 0 {
			t.Fatalf("%q: output %q, stderr %q, error %v", test.path, actual, diagnostics.Bytes(), err)
		}
	}
}

func TestStandardJSONStatusRecords(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	tools := filepath.Join(root, "backend", "build")
	fe, sema := filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema")
	source := "../../examples/stdlib_json_status.aev"
	stdlib := filepath.Join(root, "stdlib")
	var asm bytes.Buffer
	if err := runTargetWithSources(fe, sema, "", source, "linux-x86_64", stdlib, &asm, forge.DarwinOptions{}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return
	}
	work := t.TempDir()
	exe := filepath.Join(work, "json-status")
	if err := buildExecutableWithSources(fe, sema, source, exe, "darwin-arm64", stdlib, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	got, err := exec.Command(exe).CombinedOutput()
	if err != nil || string(got) != "true 12 0\nfalse 7 3\n" {
		t.Fatalf("status records %q (%v)", got, err)
	}
}

func TestStandardJSONValidator(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	tools := filepath.Join(root, "backend", "build")
	fe, sema := filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema")
	source := "../../examples/stdlib_json_validate.aev"
	stdlib := filepath.Join(root, "stdlib")
	var asm bytes.Buffer
	if err := runTargetWithSources(fe, sema, "", source, "linux-x86_64", stdlib, &asm, forge.DarwinOptions{}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return
	}
	work := t.TempDir()
	exe := filepath.Join(work, "json-validate")
	if err := buildExecutableWithSources(fe, sema, source, exe, "darwin-arm64", stdlib, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct{ data, out string }{
		{"{}", "true 2 0\n"},
		{"{\"x\": [1, true, \"雪\"]}", "true 23 0\n"},
		{"{\"x\": }", "false 6 1\n"},
		{"0.5", "true 3 0\n"},
		{"{\"x\": 1}junk", "false 8 4\n"},
	} {
		got, err := exec.Command(exe, test.data).CombinedOutput()
		if err != nil || string(got) != test.out {
			t.Fatalf("%q: %q (%v), want %q", test.data, got, err, test.out)
		}
	}
}

func TestStandardDirectoryIteration(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	tools := filepath.Join(root, "backend", "build")
	fe, sema := filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema")
	source, stdlib := "../../examples/stdlib_directory_iteration.aev", filepath.Join(root, "stdlib")
	var asm bytes.Buffer
	if err := runTargetWithSources(fe, sema, "", source, "linux-x86_64", stdlib, &asm, forge.DarwinOptions{}, nil, nil); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"dir_open", "dir_next", "dir_status", "dir_close"} {
		if !bytes.Contains(asm.Bytes(), []byte("call __aevix_"+name+"@PLT")) {
			t.Fatalf("missing runtime call %s", name)
		}
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return
	}
	work := t.TempDir()
	exe := filepath.Join(work, "iterate")
	if err := buildExecutableWithSources(fe, sema, source, exe, "darwin-arm64", stdlib, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"one", "empty"} {
		if err := os.Mkdir(filepath.Join(work, dir), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(work, "one", "雪.tsv"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, limit, want string }{
		{"one", "1", "0\n0\n7 0\n雪.tsv\n0 1\ntrue false 2\n"},
		{"one", "0", "0\n0\n0 3\n\n0 3\ntrue false 2\n"},
		{"empty", "1", "0\n0\n0 1\n\n0 1\ntrue false 2\n"},
		{"missing", "1", "4\n"},
		{"one", "-1", "3\n"},
	} {
		cmd := exec.Command(exe, tc.path, tc.limit)
		cmd.Dir = work
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		out, err := cmd.Output()
		if err != nil || stderr.Len() != 0 || string(out) != tc.want {
			t.Fatalf("%s/%s: stdout %q stderr %q err %v", tc.path, tc.limit, out, stderr.Bytes(), err)
		}
	}
}

func TestStandardComputedStringResults(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	tools := filepath.Join(root, "backend", "build")
	fe, sema := filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema")
	source, stdlib := "../../examples/stdlib_computed_string_results.aev", filepath.Join(root, "stdlib")
	var asm bytes.Buffer
	if err := runTargetWithSources(fe, sema, "", source, "linux-x86_64", stdlib, &asm, forge.DarwinOptions{}, nil, nil); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return
	}
	exe := filepath.Join(t.TempDir(), "join")
	if err := buildExecutableWithSources(fe, sema, source, exe, "darwin-arm64", stdlib, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	want := "root/file\nhello base /tmp\nnested/data path/雪.tsv\nparent/item\n17\nroot/file-branch/leaf\nroot/file parent/item\n"
	if got, err := exec.Command(exe).CombinedOutput(); err != nil || string(got) != want {
		t.Fatalf("got %q (%v), want %q", got, err, want)
	}
}
