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

const swapIR = `forge-ir 1
block 0 3
jmp 1 %0 %1 %2
block 1 3
%3 = const 0
%4 = eq %0 %3
br %4 2 %1 else 3 %0 %1 %2
block 2 1
ret %0
block 3 3
%3 = const 1
%4 = sub %0 %3
jmp 1 %4 %2 %1
`
const cmpIR = `forge-ir 1
block 0 2
%2 = slt %0 %1
br %2 1 %0 %1 else 2 %0 %1
block 1 2
%2 = ult %0 %1
br %2 3 else 4
block 2 2
%2 = ult %0 %1
br %2 5 else 6
block 3 0
%0 = const 3
ret %0
block 4 0
%0 = const 2
ret %0
block 5 0
%0 = const 1
ret %0
block 6 0
%0 = const 0
ret %0
`

func TestFlowNative(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64")
	}
	dir := t.TempDir()
	write := func(name, text string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(text), 0600); err != nil {
			t.Fatal(err)
		}
	}
	for name, src := range map[string]string{"loop": loopIR, "swap": swapIR, "cmp": cmpIR} {
		f, err := ParseFlow([]byte(src))
		if err != nil {
			t.Fatal(err)
		}
		var out bytes.Buffer
		if err := EmitDarwinARM64Flow(&out, f); err != nil {
			t.Fatal(err)
		}
		write(name+".s", strings.ReplaceAll(out.String(), "_aevix_forge_entry", "_"+name))
	}
	write("oracle.c", `#include <stdint.h>
extern uint64_t loop(uint64_t n, uint64_t seed);
extern uint64_t swap(uint64_t n, uint64_t a, uint64_t b);
extern uint64_t cmp(uint64_t a, uint64_t b);
int main(void) {
 uint64_t a=0, b=UINT64_MAX;
 for (uint64_t i=0;i<4096;i++){
  uint64_t n=i%128, expected=b, k=n;
  while(k) expected+=k--;
  if(loop(n,b)!=expected) return 1;
  if(swap(n,a,b)!=(n%2?b:a)) return 2;
  unsigned sign_a=a>>63, sign_b=b>>63;
  unsigned slt=sign_a!=sign_b?sign_a:a<b;
  if(cmp(a,b)!=(slt*2+(a<b))) return 3;
  a=a*6364136223846793005ULL+1;
  b=b*1442695040888963407ULL+3;
 }
 return 0;
}
`)
	c := exec.Command("xcrun", "clang", "-arch", "arm64", "-O2", "loop.s", "swap.s", "cmp.s", "oracle.c", "-o", "oracle")
	c.Dir = dir
	if data, e := c.CombinedOutput(); e != nil {
		t.Fatalf("build oracle: %v\n%s", e, data)
	}
	if data, e := exec.Command(filepath.Join(dir, "oracle")).CombinedOutput(); e != nil {
		t.Fatalf("native result mismatch: %v\n%s", e, data)
	}
}
