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

func TestDarwinPromotedCellsAcrossRefCall(t *testing.T) {
	m := Module{Functions: []Flow{
		{Cells: 2, Blocks: []Block{{Params: 1,
			Values: []Inst{{Op: StoreCell, A: 0}, {Op: StoreCell, A: 0}, {Op: Call},
				{Op: LoadCell}, {Op: LoadCell}, {Op: Add, A: 4, B: 5}},
			Memory: map[int]CellRef{0: {}, 1: {Index: 1}, 3: {}, 4: {Index: 1}},
			Calls:  map[int]DirectCall{2: {Callee: 1, Args: []int{-1}, Refs: map[int]CellRef{0: {}}}},
			End:    Term{Op: Ret, Value: 6},
		}}},
		{Cells: 1, RefMask: 1, Blocks: []Block{{Params: 1,
			Values: []Inst{{Op: Const, Imm: 123}, {Op: StoreCell, A: 1},
				{Op: LoadCell}, {Op: StoreCell, A: 3}},
			Memory: map[int]CellRef{1: {}, 2: {}, 3: {Incoming: true}},
			End:    Term{Op: Ret, Value: 3},
		}}},
	}}
	var out bytes.Buffer
	if err := EmitDarwinARM64Module(&out, m); err != nil {
		t.Fatal(err)
	}
	regs, _, count, _ := darwinCellRegisters(m.Functions[0], false)
	if count != 1 || regs[0] != 0 || regs[1] != 19 || strings.Count(out.String(), "mov x19, xzr") != 2 {
		t.Fatalf("expected both functions to promote but keep address-taken cell in memory:\n%s", out.String())
	}
	if runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		return
	}
	d := t.TempDir()
	write := func(name string, data []byte) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(d, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	write("forge.s", out.Bytes())
	write("oracle.c", []byte(`#include <stdint.h>
extern uint64_t aevix_forge_entry(uint64_t);
int main(void) {
 uint64_t x=UINT64_MAX;
 for (unsigned i=0;i<4096;i++){
  if (aevix_forge_entry(x)!=x+123) return 1;
  x=x*6364136223846793005ULL+1;
 }
 return 0;
}
`))
	c := exec.Command("xcrun", "clang", "-arch", "arm64", "-O2", "forge.s", "oracle.c", "-o", "oracle")
	c.Dir = d
	if b, err := c.CombinedOutput(); err != nil {
		t.Fatalf("compile oracle: %v\n%s", err, b)
	}
	if b, err := exec.Command(filepath.Join(d, "oracle")).CombinedOutput(); err != nil {
		t.Fatalf("promoted cell clobber or ref alias mismatch: %v\n%s", err, b)
	}
}
