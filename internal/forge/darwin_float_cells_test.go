package forge

import (
	"strings"
	"testing"
)

func TestDarwinFloatTemporariesStopAtCallAndReturn(t *testing.T) {
	b := Block{Values: []Inst{
		{Op: F32Const, Imm: 0x3f800000}, {Op: F32Const, Imm: 0x40000000},
		{Op: AddF32, A: 0, B: 1}, {Op: MulF32, A: 2, B: 1},
	}, End: Term{Op: Ret, Value: 3}}
	r := darwinFloatTemps(b, false)
	if r[0] == 0 || r[1] == 0 || r[0] == r[1] || r[2] == 0 || r[2] == r[1] || r[3] != 0 {
		t.Fatalf("invalid floating live ranges: %v", r[:4])
	}
	b.Values = append(b.Values[:2], Inst{Op: Call}, b.Values[2], b.Values[3])
	r = darwinFloatTemps(b, false)
	if r != [256]int{} {
		t.Fatalf("kept caller-saved values across a call: %v", r[:5])
	}
}

func TestDarwinFloatCellsUsePreservedRegisters(t *testing.T) {
	f := Flow{Cells: 2, F32Cells: 1, F64Cells: 2}
	f.Blocks = []Block{{Values: []Inst{
		{Op: F32Const, Imm: 0x3f800000}, {Op: StoreF32, A: 0, B: 0},
		{Op: F64Const, Imm: 0x3ff0000000000000}, {Op: StoreF64, A: 1, B: 2},
		{Op: LoadF32, A: 0}, {Op: LoadF64, A: 1}, {Op: Const},
	}, End: Term{Op: Ret, Value: 6}}}
	regs, _, count, _ := darwinCellRegisters(f, false)
	if count != 2 || regs[0] != 19 || regs[1] != 20 {
		t.Fatalf("want two preserved registers, got %v (%d)", regs[:2], count)
	}
	var out strings.Builder
	if err := EmitDarwinARM64Flow(&out, f); err != nil {
		t.Fatal(err)
	}
	asm := out.String()
	for _, op := range []string{"str x19, [sp, #72]", "ldr x19, [sp, #72]", "str x20, [sp, #80]", "ldr x20, [sp, #80]", "str x19, [sp, #32]", "str x20, [sp, #40]"} {
		if !strings.Contains(asm, op) {
			t.Fatalf("missing %q:\n%s", op, asm)
		}
	}

	for _, disabled := range []bool{false, true} {
		var out strings.Builder
		opts := DarwinOptions{EnableFloatCellRegisters: true, DisableCellRegisters: disabled}
		if err := EmitDarwinARM64ModuleWithOptions(&out, Module{Functions: []Flow{f}}, opts); err != nil {
			t.Fatal(err)
		}
		for _, op := range []string{"str d8, [sp, #72]", "ldr d8, [sp, #72]", "str d9, [sp, #80]", "ldr d9, [sp, #80]", "fmov w9, s8", "str d9, [sp, #40]"} {
			if strings.Contains(out.String(), op) == disabled {
				t.Fatalf("unexpected assembly for %q with options %+v:\n%s", op, opts, out.String())
			}
		}
	}
}

func TestDarwinFloatForwardingRespectsCellWritesAndEdges(t *testing.T) {
	b := Block{Values: []Inst{
		{Op: LoadF64, A: 0},
		{Op: F64Const, Imm: 0x3ff0000000000000},
		{Op: StoreF64, A: 0, B: 1},
		{Op: AddF64, A: 0, B: 1},
		{Op: LoadF64, A: 0},
		{Op: AddF64, A: 4, B: 3},
		{Op: StoreF64, A: 0, B: 5},
		{Op: LoadF64, A: 0},
		{Op: StoreF64, A: 0, B: 7},
	}, End: Term{Op: Ret, Value: 5}}
	regs := darwinFloatTemps(b, false)
	prior := regs[0]
	if prior == 0 || regs[4] == 0 || regs[7] == 0 {
		t.Fatal("test requires three ordinary temporaries")
	}
	cells := [64]int{8}
	darwinForwardFloatLoads(b, &regs, &cells)
	if regs[0] != prior || regs[4] != 8 || regs[7] != 8 {
		t.Fatalf("unexpected temporaries: %v", regs[:9])
	}
	b.End = Term{Op: Jump, Yes: Edge{Args: []int{4}}}
	regs = darwinFloatTemps(b, false)
	darwinForwardFloatLoads(b, &regs, &cells)
	if regs[4] == 8 {
		t.Fatal("edge operand must not alias a mutable register")
	}
}
