package forge

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"testing"
)

func TestDarwinModuleNative(t *testing.T) {
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64")
	}
	// Forward and reverse eight register arguments, then reuse the first return
	// value after the second call. Entry is deliberately not the first symbol.
	// Use a weighted checksum so all eight argument positions affect the oracle.
	var values []Inst
	result := 0
	for i := 1; i < 8; i++ {
		weight := 8 + len(values)
		values = append(values, Inst{Op: Const, Imm: int64(i + 1)}, Inst{Op: Mul, A: i, B: weight}, Inst{Op: Add, A: result, B: weight + 1})
		result = weight + 2
	}
	m := Module{Entry: 1, Functions: []Flow{
		{Blocks: []Block{{Params: 8, Values: values, End: Term{Op: Ret, Value: result}}}},
		{Blocks: []Block{{Params: 8, Values: []Inst{{Op: Call}, {Op: Call}, {Op: Sub, A: 8, B: 9}},
			Calls: map[int]DirectCall{0: {Callee: 0, Args: []int{0, 1, 2, 3, 4, 5, 6, 7}}, 1: {Callee: 0, Args: []int{7, 6, 5, 4, 3, 2, 1, 0}}},
			End:   Term{Op: Ret, Value: 10}}}},
	}}
	var assembly bytes.Buffer
	if err := EmitDarwinARM64Module(&assembly, m); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	write := func(name string, b []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("forge.s", assembly.Bytes())
	write("oracle.c", []byte(`#include <stdint.h>
extern uint64_t aevix_forge_entry(uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t,uint64_t);
int main(void) {
 uint64_t u=0, v=UINT64_MAX;
 for (unsigned i=0;i<4096;i++){
  uint64_t args[]={u,u+1,u+2,u+3,v+4,v+3,v+2,v}, want=0;
  for(unsigned j=0;j<8;j++) want+=(j+1)*(args[j]-args[7-j]);
  if(aevix_forge_entry(u,u+1,u+2,u+3,v+4,v+3,v+2,v)!=want)return 1;
  u=u*6364136223846793005ULL+1;
  v=v*1442695040888963407ULL+3;
 }
 return 0;
}
`))
	c := exec.Command("xcrun", "clang", "-arch", "arm64", "-O2", "-Wl,-dead_strip", "forge.s", "oracle.c", "-o", "oracle")
	c.Dir = dir
	if data, e := c.CombinedOutput(); e != nil {
		t.Fatalf("compile oracle: %v\n%s", e, data)
	}
	if data, e := exec.Command(filepath.Join(dir, "oracle")).CombinedOutput(); e != nil {
		t.Fatalf("ABI mismatch: %v\n%s", e, data)
	}
}
