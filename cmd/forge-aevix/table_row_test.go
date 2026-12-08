package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRealTableRowStringSliceResult(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	d := t.TempDir()
	write := func(name string, data []byte) string {
		t.Helper()
		path := filepath.Join(d, name)
		if err := os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
		return path
	}
	parser, err := os.ReadFile(filepath.Join(root, "examples", "table-format", "parse.aev"))
	if err != nil {
		t.Fatal(err)
	}
	write("parse.aev", parser)
	file := write("main.aev", []byte(`import "parse.aev" as table;
func scenario(input: string, columns: int, maximum: int) {
    let parsed = table.tsv_record(input, columns, maximum);
    print parsed.code, parsed.column, parsed.byte_offset;
    if (parsed.code == 0) {
        print len(parsed.cells), parsed.cells[0], parsed.cells[columns - 1];
        let copied = parsed;
        copied.cells[0] = "copy";
        copied.code = 7;
        print parsed.cells[0], parsed.code, copied.code;
    }
}
scenario("one\t雪", 2, 8);
scenario("\t", 2, 8);
scenario("one", 2, 8);
scenario("one\ttwo\tthree", 2, 8);
scenario("three\tx", 2, 3);
scenario("line\nbreak", 1, 16);
scenario("any", 0, 4);
`))
	bin := filepath.Join(d, "forge-test")
	tools := filepath.Join(root, "backend", "build")
	if err := buildExecutable(filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema"), file, bin); err != nil {
		t.Fatal(err)
	}
	got, err := exec.Command(bin).CombinedOutput()
	if err != nil {
		t.Fatalf("Forge: %v: %s", err, got)
	}
	cmd := exec.Command(filepath.Join(root, "aevix"), "run", file)
	cmd.Dir = d
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	want, err := cmd.Output()
	if err != nil {
		t.Fatalf("LLVM: %v: %s", err, stderr.Bytes())
	}
	const expected = "0 0 0\n2 one 雪\ncopy 0 7\n0 0 0\n2  \ncopy 0 7\n5 2 3\n4 3 7\n6 1 3\n3 1 4\n1 0 0\n"
	if string(got) != expected || !bytes.Equal(got, want) {
		t.Fatalf("Forge: %q, LLVM: %q", got, want)
	}
}
