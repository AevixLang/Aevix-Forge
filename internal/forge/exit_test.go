package forge

import "testing"

func TestExitVerifier(t *testing.T) {
	f := Flow{Blocks: []Block{{Values: []Inst{{Op: Const, Imm: 2}}, End: Term{Op: Exit, Value: 0}}}}
	if err := f.Verify(); err == nil {
		t.Fatal("exported function accepted a program exit")
	}
	m := Module{Functions: []Flow{f}, Program: true}
	if err := m.Verify(); err != nil {
		t.Fatal(err)
	}
	for _, term := range []Term{
		{Op: Exit, Value: 1},
		{Op: Exit, Yes: Edge{To: 1}},
		{Op: Exit, No: Edge{Args: []int{0}}},
	} {
		f.Blocks[0].End = term
		if err := m.Verify(); err == nil {
			t.Fatalf("accepted invalid exit: %+v", term)
		}
	}
}
