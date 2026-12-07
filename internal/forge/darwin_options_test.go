package forge

import (
	"strings"
	"testing"
)

func TestDarwinRegisterOptionsAreIndependent(t *testing.T) {
	m := Module{Functions: []Flow{{Cells: 1, Blocks: []Block{{
		Values: []Inst{
			{Op: Const, Imm: 1}, {Op: StoreCell, A: 0}, {Op: LoadCell},
			{Op: Const, Imm: 7}, {Op: Add, A: 2, B: 3},
		},
		Memory: map[int]CellRef{1: {}, 2: {}},
		End:    Term{Op: Ret, Value: 4},
	}}}}}
	for _, opts := range []DarwinOptions{{}, {DisableCellRegisters: true}, {DisableWordTemps: true},
		{DisableCellRegisters: true, DisableWordTemps: true}} {
		var out strings.Builder
		if err := EmitDarwinARM64ModuleWithOptions(&out, m, opts); err != nil {
			t.Fatal(err)
		}
		if strings.Contains(out.String(), "x19") == opts.DisableCellRegisters {
			t.Fatalf("unexpected x19 allocation with %+v:\n%s", opts, out.String())
		}
		if strings.Contains(out.String(), "x13") == opts.DisableWordTemps {
			t.Fatalf("unexpected x13 allocation with %+v:\n%s", opts, out.String())
		}
		var normal strings.Builder
		if opts == (DarwinOptions{}) {
			if err := EmitDarwinARM64Module(&normal, m); err != nil || normal.String() != out.String() {
				t.Fatalf("public default differs: %v", err)
			}
		}
	}
}
