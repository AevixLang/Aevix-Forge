package forge

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDarwinCellsNative(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64")
	}
	m := refFixture()
	var out bytes.Buffer
	if err := EmitDarwinARM64Module(&out, m); err != nil {
		t.Fatal(err)
	}
	d := t.TempDir()
	write := func(name string, b []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(d, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("forge.s", out.Bytes())
	write("oracle.c", []byte(`#include <stdint.h>
extern uint64_t aevix_forge_entry(uint64_t);
int main(void){
 uint64_t x=UINT64_MAX;
 for(unsigned i=0;i<4096;i++){
  if(aevix_forge_entry(x)!=x+1)return 1;
  x=x*6364136223846793005ULL+1;
 }
 return 0;
}
`))
	c := exec.Command("xcrun", "clang", "-arch", "arm64", "-O2", "-Wl,-dead_strip", "forge.s", "oracle.c", "-o", "oracle")
	c.Dir = d
	if b, e := c.CombinedOutput(); e != nil {
		t.Fatalf("compile oracle: %v\n%s", e, b)
	}
	if b, e := exec.Command(filepath.Join(d, "oracle")).CombinedOutput(); e != nil {
		t.Fatalf("cell/call mismatch: %v\n%s", e, b)
	}
}
