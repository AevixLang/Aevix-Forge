package forge

import (
	"strings"
	"testing"
)

func TestDarwinArrayBlockTemps(t *testing.T) {
	b := Block{Params: 1, Values: []Inst{
		{Op: CheckIndex, A: 0}, {Op: Const, Imm: 18},
		{Op: StoreElement, A: 1, B: 2}, {Op: LoadElement, A: 1},
	}, End: Term{Op: Ret, Value: 4}}
	regs := darwinBlockTemps(b, false)
	if regs[1] == 0 || regs[2] == 0 || regs[4] == 0 {
		t.Fatalf("array temporaries remained on stack: %v", regs[:5])
	}
	var out strings.Builder
	if err := EmitDarwinARM64Flow(&out, Flow{Arrays: []int{2}, Blocks: []Block{b}}); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"mov x13, x9", "mov x9, x13", "bl _exit", "str x11, [x10, x9, lsl #3]"} {
		if !strings.Contains(out.String(), part) {
			t.Fatalf("missing %q:\n%s", part, out.String())
		}
	}
	b.Values = append(b.Values, Inst{Op: Call})
	if got := darwinBlockTemps(b, false); got != ([256]int{}) {
		t.Fatalf("allocated across returning call: %v", got[:6])
	}
}

func TestDarwinBlockTempsPressureAndABI(t *testing.T) {
	b := Block{Params: 1, Values: []Inst{
		{Op: Const, Imm: 11}, {Op: Const, Imm: 12}, {Op: Const, Imm: 13}, {Op: Const, Imm: 14},
		{Op: Add, A: 1, B: 4}, {Op: Add, A: 2, B: 3}, {Op: Add, A: 5, B: 6},
	}, End: Term{Op: Ret, Value: 7}}
	regs := darwinBlockTemps(b, false)
	for i, want := range []int{0, 13, 14, 15, 0, 13, 14, 13} {
		if regs[i] != want {
			t.Fatalf("value %d: register %d, want %d", i, regs[i], want)
		}
	}
	var out strings.Builder
	if err := EmitDarwinARM64Flow(&out, Flow{Blocks: []Block{b}}); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"movz x13, #11", "str x9, [sp, #32]", "add x13, x13, x10", "add x14, x14, x15", "mov x0, x13"} {
		if !strings.Contains(out.String(), part) {
			t.Fatalf("missing %q:\n%s", part, out.String())
		}
	}
	b.Values = append(b.Values, Inst{Op: PrintWord, A: 7})
	if got := darwinBlockTemps(b, false); got != ([256]int{}) {
		t.Fatalf("allocated across print: %v", got[:9])
	}
}

func TestDarwinSliceBlockTemps(t *testing.T) {
	entry := Block{Params: 1, Values: []Inst{{Op: AllocSlice, A: 0}},
		End: Term{Op: Jump, Yes: Edge{To: 1, Args: []int{0}}}}
	b := Block{Params: 1, Values: []Inst{
		{Op: Const},
		{Op: CheckSliceIndex, A: 1},
		{Op: LenSlice},
		{Op: StoreSliceElement, A: 2, B: 3},
		{Op: LoadSliceElement, A: 2},
	}, End: Term{Op: Ret, Value: 5}}
	regs := darwinBlockTemps(b, false)
	for _, id := range []int{1, 2, 3, 5} {
		if regs[id] == 0 {
			t.Fatalf("slice value %d remained on stack: %v", id, regs[:6])
		}
	}
	var out strings.Builder
	if err := EmitDarwinARM64Flow(&out, Flow{Slices: 1, Blocks: []Block{entry, b}}); err != nil {
		t.Fatal(err)
	}
	for _, part := range []string{"bl _memset", "mov x13, x9", "bl _exit", "str x11, [x10, x9, lsl #3]"} {
		if !strings.Contains(out.String(), part) {
			t.Fatalf("missing %q:\n%s", part, out.String())
		}
	}
	b.Values = append(b.Values, Inst{Op: AllocSlice, A: 0})
	if got := darwinBlockTemps(b, false); got != ([256]int{}) {
		t.Fatalf("allocated across returning runtime allocation calls: %v", got[:7])
	}
}

func TestDarwinExactSmallSliceZeroing(t *testing.T) {
	f := Flow{Slices: 2, SliceNarrow: 3, Blocks: []Block{{Values: []Inst{
		{Op: Const, Imm: 3},
		{Op: AllocSlice, A: 0},
		{Op: Const, Imm: 8},
		{Op: AllocSlice, A: 2, Imm: 1},
	}, End: Term{Op: Ret, Value: 0}}}}
	var out strings.Builder
	if err := EmitDarwinARM64Flow(&out, f); err != nil {
		t.Fatal(err)
	}
	asm := out.String()
	if strings.Contains(asm, "bl _memset") || strings.Contains(asm, "str xzr, [x0, #8]") ||
		!strings.Contains(asm, "str xzr, [x0, #0]") || !strings.Contains(asm, "str wzr, [x0, #8]") ||
		!strings.Contains(asm, "stp xzr, xzr, [x0, #16]") {
		t.Fatalf("incorrect inline zeroing:\n%s", asm)
	}
}

func TestDarwinPromotesOnlyProvenSmallEpochSlice(t *testing.T) {
	f := Flow{Slices: 2, SliceNarrow: 3, Epochs: 1, SliceOwners: map[int]int{1: 1}, Blocks: []Block{{Values: []Inst{
		{Op: Const, Imm: 8},
		{Op: AllocSlice, A: 0},
		{Op: EpochBegin, Imm: 1},
		{Op: AllocSlice, A: 0, Imm: 1},
		{Op: EpochEnd, Imm: 1},
	}, End: Term{Op: Ret, Value: 0}}}}
	var out strings.Builder
	if err := EmitDarwinARM64Flow(&out, f); err != nil {
		t.Fatal(err)
	}
	asm := out.String()
	if strings.Count(asm, "bl ___aevix_alloc") != 1 || !strings.Contains(asm, "add x0, sp, #") ||
		strings.Count(asm, "stp xzr, xzr, [x0, #16]") != 2 || !strings.Contains(asm, "bl ___aevix_epoch_end") {
		t.Fatalf("incorrect promotion scope:\n%s", asm)
	}
}

func TestDarwinElidesOnlyAllocationFreeRuntimeEpoch(t *testing.T) {
	f := Flow{Slices: 1, SliceNarrow: 1, Epochs: 1, SliceOwners: map[int]int{0: 1}, Blocks: []Block{{Values: []Inst{
		{Op: Const, Imm: 8},
		{Op: EpochBegin, Imm: 1},
		{Op: AllocSlice, A: 0},
		{Op: EpochEnd, Imm: 1},
	}, End: Term{Op: Ret, Value: 0}}}}
	var out strings.Builder
	if err := EmitDarwinARM64Flow(&out, f); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "bl ___aevix_epoch") || strings.Contains(out.String(), "bl ___aevix_alloc") ||
		!strings.Contains(out.String(), "stp xzr, xzr, [x0, #16]") {
		t.Fatalf("frame-only epoch still calls runtime, or failed to initialize:\n%s", out.String())
	}
	out.Reset()
	b := &f.Blocks[0]
	b.Values[3] = Inst{Op: Call}
	b.Values = append(b.Values, Inst{Op: EpochEnd, Imm: 1})
	b.Calls = map[int]DirectCall{3: {Callee: 1}}
	helper := Flow{Blocks: []Block{{Values: []Inst{{Op: Const}}, End: Term{Op: Ret, Value: 0}}}}
	if err := EmitDarwinARM64Module(&out, Module{Functions: []Flow{f, helper}}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "bl ___aevix_epoch") || !strings.Contains(out.String(), "bl Lforge_function_1") {
		t.Fatalf("nonallocating call should not require runtime epoch marks:\n%s", out.String())
	}
	out.Reset()
	helper.Blocks[0] = Block{Values: []Inst{{Op: Call}}, Calls: map[int]DirectCall{0: {Callee: 2}}, End: Term{Op: Ret}}
	allocating := Flow{Slices: 1, Blocks: []Block{{Values: []Inst{{Op: Const, Imm: 8}, {Op: AllocSlice}},
		End: Term{Op: Ret, Value: 0}}}}
	if err := EmitDarwinARM64Module(&out, Module{Functions: []Flow{f, helper, allocating}}); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "bl ___aevix_epoch_begin") || !strings.Contains(out.String(), "bl ___aevix_epoch_end") {
		t.Fatalf("epoch incorrectly became silent across transitive allocation:\n%s", out.String())
	}
}

func TestDarwinSilentEpochStillClearsTextSlots(t *testing.T) {
	f := Flow{Cells: 1, TextCells: 1, Texts: []string{""}, Epochs: 1, TextOwners: map[int]int{0: 1},
		Blocks: []Block{{Values: []Inst{{Op: EpochBegin, Imm: 1}, {Op: LenText}, {Op: EpochEnd, Imm: 1}},
			End: Term{Op: Ret, Value: 1}}}}
	var out strings.Builder
	if err := EmitDarwinARM64Module(&out, Module{Program: true, Functions: []Flow{f}}); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out.String(), "bl ___aevix_epoch") ||
		strings.Count(out.String(), "adrp x9, Lforge_text_0@PAGE") != 2 {
		t.Fatalf("string lifetime reset was not preserved:\n%s", out.String())
	}
}

func TestDarwinRetainsEpochForDirectTextAllocation(t *testing.T) {
	for _, tc := range []struct {
		name, runtime string
		inst          Inst
	}{
		{"integer-format", "bl ___aevix_int_to_str", Inst{Op: FormatIntegerText, A: 1, B: 1, Imm: textSigned32}},
		{"substring", "bl ___aevix_substr", Inst{Op: SubstrText, A: 1, B: 0, Imm: int64(1<<8 | 2)}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := Flow{Cells: 2, TextCells: 3, Texts: []string{"", "source"}, Epochs: 1, TextOwners: map[int]int{1: 1},
				Blocks: []Block{{Values: []Inst{{Op: EpochBegin, Imm: 1}, {Op: Const}, {Op: Const, Imm: 1}, {Op: SetText, Imm: 1}, tc.inst,
					{Op: LenText, A: 1}, {Op: EpochEnd, Imm: 1}}, End: Term{Op: Ret, Value: 5}}}}
			var out strings.Builder
			if err := EmitDarwinARM64Module(&out, Module{Program: true, Functions: []Flow{f}}); err != nil {
				t.Fatal(err)
			}
			asm := out.String()
			begin, allocate, end := strings.Index(asm, "bl ___aevix_epoch_begin"), strings.Index(asm, tc.runtime), strings.Index(asm, "bl ___aevix_epoch_end")
			if begin < 0 || allocate <= begin || end <= allocate {
				t.Fatalf("allocation not inside runtime epoch: %s", asm)
			}
		})
	}
}
