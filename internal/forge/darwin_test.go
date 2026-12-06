package forge

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestRejectInvalidBeforeWriting(t *testing.T) {
	var out bytes.Buffer
	if err := EmitDarwinARM64(&out, Program{Result: 0}); err == nil || out.Len() != 0 {
		t.Fatal("invalid IR must not emit anything")
	}
}

func TestDarwinARM64NativeOracle(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64")
	}
	p, err := Parse(strings.NewReader("forge-ir 0\nargs 2\n%0 = arg 0\n%1 = arg 1\n%2 = const -81985529216486896\n%3 = mul %0 %2\n%4 = add %3 %1\n%5 = sub %4 %0\nret %5\n"))
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err = EmitDarwinARM64(&out, p); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name string, b []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("forge.s", out.Bytes())
	write("oracle.c", []byte(`#include <stdint.h>
extern uint64_t aevix_forge_entry(uint64_t a, uint64_t b);
int main(void) {
 uint64_t a = 0, b = UINT64_MAX;
 for (unsigned i=0; i<4096; ++i) {
   uint64_t expected = a * ((uint64_t)-81985529216486896LL) + b - a;
   if (aevix_forge_entry(a,b) != expected) return 1;
   a = a * 6364136223846793005ULL + 1;
   b = b * 1442695040888963407ULL + 3;
 }
 return 0;
}
`))
	c := exec.Command("xcrun", "clang", "-arch", "arm64", "-O2", "forge.s", "oracle.c", "-o", "oracle")
	c.Dir = dir
	if data, e := c.CombinedOutput(); e != nil {
		t.Fatalf("compile oracle: %v\n%s", e, data)
	}
	if data, e := exec.Command(filepath.Join(dir, "oracle")).CombinedOutput(); e != nil {
		t.Fatalf("oracle mismatch: %v\n%s", e, data)
	}
}
