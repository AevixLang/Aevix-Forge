package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNativeManifestLocalFiles(t *testing.T) {
	valid := []byte("[build]\nlink_files = [\"calibration.a\"]\n[native]\ncalibrate_adc = \"i32(i32, i32, i32)\"")
	specs, files, err := parseNativeBuild(valid)
	if err != nil || len(files) != 1 || len(specs["calibrate_adc"].Params) != 3 {
		t.Fatalf("bad parse: %v", err)
	}
	for _, path := range []string{"../outside.a", "/tmp/outside.a", "-flag.a", "link.txt"} {
		if _, _, err = parseNativeBuild([]byte(strings.ReplaceAll(string(valid), "calibration.a", path))); err == nil {
			t.Fatalf("unsafe link input: %q", path)
		}
	}
	base := t.TempDir()
	build := nativeBuild{root: base, objects: files, signatures: specs}
	if err := os.WriteFile(filepath.Join(base, "bad.a"), []byte("!<thin>\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("bad.a", filepath.Join(base, files[0])); err != nil {
		t.Fatal(err)
	}
	if _, err := build.stageObjects(t.TempDir()); err == nil {
		t.Fatal("symlink accepted")
	}
	build.objects = []string{"bad.a"}
	if _, err := build.stageObjects(t.TempDir()); err == nil {
		t.Fatal("external-member archive accepted")
	}
}
