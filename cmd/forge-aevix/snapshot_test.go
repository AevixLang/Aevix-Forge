package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBoundedFileStream(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "путь с пробелами.tsv")
	if err := os.WriteFile(path, []byte("17\t2\r\n\n31\t4"), 0600); err != nil {
		t.Fatal(err)
	}
	overlong := filepath.Join(dir, "overlong.tsv")
	if err := os.WriteFile(overlong, []byte("overlong-record\n"), 0600); err != nil {
		t.Fatal(err)
	}
	checkImportedProgram(t, "file_stream", "4 17\t2\n0 \n4 31\t4\n1 true\n", path)
	checkImportedProgram(t, "file_stream", "3 true\n", overlong)
	checkImportedProgram(t, "file_stream", "missing\n", filepath.Join(dir, "absent.tsv"))
}

func TestProgramArgText(t *testing.T) {
	t.Run("no arguments", func(t *testing.T) {
		checkImportedProgram(t, "arg_text", "0 0\n\n")
	})
	t.Run("utf8-and-epochs", func(t *testing.T) {
		checkImportedProgram(t, "arg_text", "a b! 3\n! 0\n猫! 3\n0 0\nпервый\n", "первый", "a b", "", "猫")
	})
}

func TestProgramArgCount(t *testing.T) {
	t.Run("no arguments", func(t *testing.T) {
		checkImportedProgram(t, "import_arg_count", "0 0\n")
	})
	t.Run("four arguments", func(t *testing.T) {
		checkImportedProgram(t, "import_arg_count", "4 4\n", "привет", "", "--", "hello world")
	})
}

func TestLocalImportedU64Calls(t *testing.T) {
	checkImportedProgram(t, "import_u64_calls", "18446744073709551615\n9223372036854775807\n")
}

func TestLocalImportedFloatingCalls(t *testing.T) {
	checkImportedProgram(t, "import_float_calls", "2.250000\n16777216.000000\n")
}

func TestLocalImportedAggregateProgram(t *testing.T) {
	checkImportedProgram(t, "import_window", "38 4 4294967295\n38 4 0\n")
}

func TestLocalImportedBorrowedSlices(t *testing.T) {
	checkImportedProgram(t, "import_slice_borrow", "41 41 41\n0 41 0\n47\n-7 4294967295 -7 4294967295\n")
}

func checkImportedProgram(t *testing.T, example, output string, args ...string) {
	t.Helper()
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	src, err := filepath.Abs(filepath.Join("../../examples", example, "main.aev"))
	if err != nil {
		t.Fatal(err)
	}
	d := t.TempDir()
	exe := filepath.Join(d, "window")
	tools := filepath.Join(root, "backend", "build")
	if err := buildExecutable(filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema"), src, exe); err != nil {
		t.Fatal(err)
	}
	got, err := exec.Command(exe, args...).CombinedOutput()
	if err != nil {
		t.Fatalf("Forge: %v: %s", err, got)
	}
	referenceArgs := []string{"run", src}
	if len(args) != 0 {
		referenceArgs = append(append(referenceArgs, "--"), args...)
	}
	reference := exec.Command(filepath.Join(root, "aevix"), referenceArgs...)
	reference.Dir = d
	want, err := reference.CombinedOutput()
	if err != nil {
		t.Fatalf("LLVM reference: %v: %s", err, want)
	}
	if string(got) != output || !bytes.Equal(got, want) {
		t.Fatalf("Forge %q; LLVM %q", got, want)
	}
}

func TestLocalImportSnapshot(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	fe := filepath.Join(root, "backend", "build", "aevix-frontend")
	se := filepath.Join(root, "backend", "build", "aevix-sema")
	d := t.TempDir()
	exe := filepath.Join(d, "report")
	src, err := filepath.Abs("../../examples/import_report/main.aev")
	if err != nil {
		t.Fatal(err)
	}
	if err := buildExecutable(fe, se, src, exe); err != nil {
		t.Fatal(err)
	}
	got, err := exec.Command(exe).Output()
	if err != nil {
		t.Fatal(err)
	}
	reference := exec.Command(filepath.Join(root, "aevix"), "run", src)
	// Keep reference compiler's local build cache out of the examples tree.
	reference.Dir = d
	want, err := reference.Output()
	if err != nil {
		t.Fatalf("LLVM reference: %v", err)
	}
	if string(got) != "42 local modules\n" || !bytes.Equal(got, want) {
		t.Fatalf("Forge %q; LLVM %q", got, want)
	}
	write := func(name, text string) string {
		t.Helper()
		p := filepath.Join(d, name)
		if err := os.WriteFile(p, []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	outside := filepath.Join(t.TempDir(), "outside.aev")
	if err := os.WriteFile(outside, []byte("func outside(a: i64): i64 { return a; }"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(d, "escape.aev")); err != nil {
		t.Fatal(err)
	}
	for label, c := range map[string][2]string{
		"escape":  {`import "escape";`, "symlink"},
		"parent":  {`import "../secret";`, "nonlocal import"},
		"package": {`import "example:math";`, "unsupported local import"},
		"stdlib":  {`import "std:math";`, "unsupported local import"},
		"missing": {`import "notpresent";`, "missing beside"},
		"cycle":   {`import "probe";`, "cyclic local import"},
	} {
		t.Run(label, func(t *testing.T) {
			var asm bytes.Buffer
			if err := run(fe, se, "", write("probe.aev", c[0]), &asm); err == nil || !strings.Contains(err.Error(), c[1]) || asm.Len() != 0 {
				t.Fatalf("invalid source should fail: %v %q", err, asm.String())
			}
		})
	}
}
