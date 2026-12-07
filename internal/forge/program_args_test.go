package forge

import "testing"

func TestArgumentCountIsProgramOnly(t *testing.T) {
	f := Flow{Blocks: []Block{{Values: []Inst{{Op: ArgCount}}, End: Term{Op: Ret, Value: 0}}}}
	if err := f.Verify(); err == nil {
		t.Fatal("standalone exported function accepted argument access")
	}
	m := Module{Functions: []Flow{f}, Program: true}
	if err := m.Verify(); err != nil {
		t.Fatal(err)
	}
	for name, ins := range map[string]Inst{
		"extra-a":   {Op: ArgCount, A: 1},
		"extra-b":   {Op: ArgCount, B: 1},
		"extra-imm": {Op: ArgCount, Imm: 1},
	} {
		t.Run(name, func(t *testing.T) {
			f.Blocks[0].Values[0] = ins
			if err := m.Verify(); err == nil {
				t.Fatal("argument-count operation accepted an operand")
			}
		})
	}
}
