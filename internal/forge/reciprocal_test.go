package forge

import (
	"fmt"
	"math"
	"math/bits"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestReciprocalI64(t *testing.T) {
	r := rand.New(rand.NewSource(47))
	for _, d := range []int64{math.MinInt64, -3, -1, 0, 1, 2, 4, 1 << 62} {
		if _, _, ok := reciprocalI64(d); ok {
			t.Fatalf("unsupported divisor %d selected", d)
		}
	}
	for i := 0; i < 2048; i++ {
		d := r.Int63() >> uint(i%63)
		m, s, ok := reciprocalI64(d)
		if !ok {
			if d > 1 && d&(d-1) != 0 {
				t.Fatalf("missing divisor %d", d)
			}
			continue
		}
		inputs := []int64{math.MinInt64, math.MinInt64 + 1, -d - 1, -d, -d + 1, -1, 0, 1, d - 1, d, d + 1, math.MaxInt64}
		for k := 0; k < 64; k++ {
			inputs = append(inputs, int64(r.Uint64()))
		}
		for _, x := range inputs {
			hi, _ := bits.Mul64(uint64(x), m)
			if x < 0 {
				hi -= m
			}
			got := (int64(hi) >> s) - (x >> 63)
			if want := x / d; got != want {
				t.Fatalf("%d / %d = %d, want %d", x, d, got, want)
			}
		}
	}
}

func TestDarwinReciprocalNative(t *testing.T) {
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
	var c strings.Builder
	c.WriteString("#include <stdint.h>\n#include <string.h>\n")
	args := []string{"clang", "-arch", "arm64", "-O2", "oracle.c", "-o", "oracle"}
	consts := []int64{3, 5, 6, 7, 10, 13, 257, 1000000007, (1 << 62) - 1, (1 << 62) + 1, math.MaxInt64 - 1, math.MaxInt64}
	for i, d := range consts {
		for _, item := range []struct {
			prefix string
			op     Op
		}{{"quot", SDiv}, {"rem", SRem}} {
			name := fmt.Sprintf("%s%d", item.prefix, i)
			var asm strings.Builder
			f := Flow{Blocks: []Block{{Params: 1, Values: []Inst{{Op: Const, Imm: d}, {Op: item.op, A: 0, B: 1}}, End: Term{Op: Ret, Value: 2}}}}
			if err := EmitDarwinARM64Flow(&asm, f); err != nil {
				t.Fatal(err)
			}
			body := asm.String()
			if !strings.Contains(body, "smulh") || strings.Contains(body, "sdiv") || strings.Contains(body, "invalid_integer_arithmetic") {
				t.Fatalf("bad emission for %d:\n%s", d, body)
			}
			write(name+".s", strings.ReplaceAll(body, "_aevix_forge_entry", "_"+name))
			args = append(args, name+".s")
			fmt.Fprintf(&c, "extern int64_t %s(int64_t);\n", name)
		}
	}
	c.WriteString("typedef int64_t (*fn)(int64_t);\nstruct pair { int64_t d; fn q; fn r; };\nstatic const struct pair pairs[] = {\n")
	for i, d := range consts {
		fmt.Fprintf(&c, "{%dLL,quot%d,rem%d},\n", d, i, i)
	}
	c.WriteString(`};
int main(void) {
 uint64_t rng=0x9aca351b7ec22057ULL;
 for (unsigned j=0;j<sizeof pairs/sizeof pairs[0];j++) {
  int64_t d=pairs[j].d;
  const int64_t edge[]={INT64_MIN,INT64_MIN+1,-d-1,-d,-d+1,-1,0,1,d-1,d,d < INT64_MAX ? d+1 : d,INT64_MAX};
  for (unsigned i=0;i<sizeof edge/sizeof edge[0]+4096;i++) {
   rng=rng*6364136223846793005ULL+1;
   int64_t x;
   if(i<sizeof edge/sizeof edge[0]) x=edge[i]; else memcpy(&x,&rng,8);
   if(pairs[j].q(x)!=x/d || pairs[j].r(x)!=x%d) return j+1;
  }
 }
 return 0;
}
`)
	write("oracle.c", c.String())
	cc := exec.Command("xcrun", args...)
	cc.Dir = dir
	if data, err := cc.CombinedOutput(); err != nil {
		t.Fatalf("assemble/link: %v\n%s", err, data)
	}
	if data, err := exec.Command(filepath.Join(dir, "oracle")).CombinedOutput(); err != nil {
		t.Fatalf("native division mismatch: %v\n%s", err, data)
	}
}

func TestDarwinLoopHoistsReciprocal(t *testing.T) {
	f := Flow{Blocks: []Block{
		{Params: 1, End: Term{Op: Jump, Yes: Edge{To: 1, Args: []int{0}}}},
		{Params: 1, Values: []Inst{
			{Op: Const, Imm: 3}, {Op: SRem, A: 0, B: 1}, {Op: Const},
			{Op: Eq, A: 0, B: 3}, {Op: Const, Imm: 1}, {Op: Sub, A: 0, B: 5},
		}, End: Term{Op: Branch, Value: 4, Yes: Edge{To: 2, Args: []int{2}}, No: Edge{To: 1, Args: []int{6}}}},
		{Params: 1, End: Term{Op: Ret, Value: 0}},
	}}
	var out strings.Builder
	if err := EmitDarwinARM64Flow(&out, f); err != nil {
		t.Fatal(err)
	}
	start, body, found := strings.Cut(out.String(), "Lforge_block_0_1:")
	if !found || !strings.Contains(start, "movk x19,") ||
		!strings.Contains(body, "smulh x11, x9, x19") ||
		strings.Contains(body, "movk x19,") ||
		!strings.Contains(start, "str x19,") || !strings.Contains(body, "ldr x19,") {
		t.Fatalf("reciprocal was not saved and materialized outside the loop:\n%s", out.String())
	}

	for _, tc := range []struct {
		name         string
		opts         DarwinOptions
		want, absent string
	}{
		{"hardware-divide", DarwinOptions{DisableReciprocalI64: true}, "sdiv ", "smulh "},
		{"local-reciprocal", DarwinOptions{DisableReciprocalHoisting: true}, "smulh x11, x9, x12", "smulh x11, x9, x19"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var asm strings.Builder
			if err := EmitDarwinARM64ModuleWithOptions(&asm, Module{Functions: []Flow{f}}, tc.opts); err != nil {
				t.Fatal(err)
			}
			code := asm.String()
			if !strings.Contains(code, tc.want) || strings.Contains(code, tc.absent) {
				t.Fatalf("wrong division strategy:\n%s", code)
			}
		})
	}
}
