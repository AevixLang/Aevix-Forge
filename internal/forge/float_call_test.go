package forge

import (
	"strings"
	"testing"
)

func TestVerifiedFloatingCalls(t *testing.T) {
	fixture := func() Module {
		return Module{Functions: []Flow{
			{Blocks: []Block{{Values: []Inst{{Op: F32Const}, {Op: Call}, {Op: Const}},
				Calls: map[int]DirectCall{1: {Callee: 1, Args: []int{0}}}, End: Term{Op: Ret, Value: 2}}}},
			{F32Args: 1, FloatResult: 32, Blocks: []Block{{Params: 1, End: Term{Op: Ret, Value: 0}}}},
		}}
	}
	if err := fixture().Verify(); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, diagnostic string
		mutate           func(*Module)
	}{
		{"wrong width argument", "floating argument requires matching width", func(m *Module) { m.Functions[0].Blocks[0].Values[0].Op = F64Const }},
		{"wrong width result", "ret requires matching floating value", func(m *Module) { m.Functions[1].FloatResult = 64 }},
		{"float result read as word", "ret requires a word", func(m *Module) { m.Functions[0].Blocks[0].End.Value = 1 }},
		{"ref conflicts with f32", "invalid floating call boundary", func(m *Module) { m.Functions[1].RefMask = 1 }},
		{"exported ABI must not be private", "exported entry requires word", func(m *Module) { m.Entry = 1 }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := fixture()
			tc.mutate(&m)
			if err := m.Verify(); err == nil || !strings.Contains(err.Error(), tc.diagnostic) {
				t.Fatalf("want %q, got %v", tc.diagnostic, err)
			}
		})
	}
}
