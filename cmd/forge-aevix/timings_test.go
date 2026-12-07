package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"aevixforge/internal/forge"
)

func TestCompileStageTimings(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	p := make(compileTimings)
	src := filepath.Join("../../examples/tsv_modules", "main.aev")
	out := filepath.Join(t.TempDir(), "program")
	if err := buildExecutableProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		src, out, forge.DarwinOptions{}, p); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"snapshot", "frontend", "semantic_check", "lower_ir",
		"emit_assembly", "assemble_link", "verify_publish"} {
		if p[name] <= 0 {
			t.Fatalf("missing phase %s: %v", name, p)
		}
	}
	var buf bytes.Buffer
	p.write(&buf)
	line := bytes.TrimPrefix(buf.Bytes(), []byte("forge-timings: "))
	var decoded map[string]float64
	if err := json.Unmarshal(line, &decoded); err != nil || len(decoded) != 7 {
		t.Fatalf("invalid timings JSON: %s (%v)", buf.String(), err)
	}
}
