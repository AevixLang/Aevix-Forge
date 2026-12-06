package forge

import "testing"

func callFixture() Module {
	return Module{Functions: []Flow{
		{Blocks: []Block{{Params: 1, Values: []Inst{{Op: Call}}, Calls: map[int]DirectCall{0: {Callee: 1, Args: []int{0}}}, End: Term{Op: Ret, Value: 1}}}},
		{Blocks: []Block{{Params: 1, End: Term{Op: Ret, Value: 0}}}},
	}}
}

func TestModuleVerifyCalls(t *testing.T) {
	valid := callFixture()
	if err := valid.Verify(); err != nil {
		t.Fatal(err)
	}
	if err := valid.Functions[0].Verify(); err == nil {
		t.Fatal("standalone function accepted a module call")
	}
	for name, edit := range map[string]func(*Module){
		"missing":     func(m *Module) { delete(m.Functions[0].Blocks[0].Calls, 0) },
		"extra":       func(m *Module) { m.Functions[0].Blocks[0].Calls[1] = DirectCall{} },
		"unknown":     func(m *Module) { m.Functions[0].Blocks[0].Calls[0] = DirectCall{Callee: 2, Args: []int{0}} },
		"arity":       func(m *Module) { m.Functions[0].Blocks[0].Calls[0] = DirectCall{Callee: 1} },
		"unavailable": func(m *Module) { m.Functions[0].Blocks[0].Calls[0] = DirectCall{Callee: 1, Args: []int{1}} },
		"entry":       func(m *Module) { m.Entry = 3 },
		"condition": func(m *Module) {
			b := &m.Functions[0].Blocks[0]
			b.Values = []Inst{{Op: Eq, A: 0, B: 0}, {Op: Call}}
			b.Calls = map[int]DirectCall{1: {Callee: 1, Args: []int{1}}}
			b.End.Value = 2
		},
	} {
		t.Run(name, func(t *testing.T) {
			m := callFixture()
			edit(&m)
			if err := m.Verify(); err == nil {
				t.Fatal("accepted invalid module")
			}
		})
	}
}
