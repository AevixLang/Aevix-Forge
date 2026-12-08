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

func TestVoidModuleReturns(t *testing.T) {
	m := callFixture()
	m.Functions[0].Blocks[0].End.Value = 0
	m.Functions[1].Void = true
	m.Functions[1].Blocks[0].End.Value = -1
	if err := m.Verify(); err != nil {
		t.Fatal(err)
	}
	m.Functions[0].Blocks[0].End.Value = 1
	if err := m.Verify(); err == nil {
		t.Fatal("void result used as a value")
	}
	m.Functions[0].Blocks[0].End.Value = 0
	m.Functions[1].Blocks[0].End.Value = 0
	if err := m.Verify(); err == nil {
		t.Fatal("void procedure returned a value")
	}
}

func TestModuleVerifyIntegerABI(t *testing.T) {
	fixture := func() Module {
		return Module{Functions: []Flow{
			{Blocks: []Block{{Params: 1, Values: []Inst{{Op: Call}},
				Calls: map[int]DirectCall{0: {Callee: 1, Args: []int{0}}}, End: Term{Op: Ret, Value: 1}}}},
			{I32Args: 1, I32Result: true, Blocks: []Block{{Params: 1, End: Term{Op: Ret, Value: 0}}}},
		}}
	}
	if err := fixture().Verify(); err != nil {
		t.Fatal(err)
	}
	unsigned := fixture()
	unsigned.Functions[1].I32Args, unsigned.Functions[1].I32Result = 0, false
	unsigned.Functions[1].U32Args, unsigned.Functions[1].U32Result = 1, true
	if err := unsigned.Verify(); err != nil {
		t.Fatal(err)
	}
	wide := fixture()
	wide.Functions[1].I32Args, wide.Functions[1].I32Result = 0, false
	wide.Functions[1].U64Args, wide.Functions[1].U64Result = 1, true
	if err := wide.Verify(); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name string
		edit func(*Module)
	}{
		{"wide-beyond-arity", func(m *Module) { m.Functions[1].U64Args = 2 }},
		{"wide-overlap", func(m *Module) { m.Functions[1].U64Args = 1 }},
		{"wide-result-overlap", func(m *Module) { m.Functions[1].U64Result = true }},
		{"wide-entry-parameter", func(m *Module) { m.Functions[0].U64Args = 1 }},
		{"wide-entry-result", func(m *Module) { m.Functions[0].U64Result = true }},
		{"beyond-arity", func(m *Module) { m.Functions[1].I32Args = 2 }},
		{"unsigned-beyond-arity", func(m *Module) { m.Functions[1].U32Args = 2 }},
		{"overlapping-widths", func(m *Module) { m.Functions[1].U32Args = 1 }},
		{"overlapping-results", func(m *Module) { m.Functions[1].U32Result = true }},
		{"unsigned-ref", func(m *Module) { m.Functions[1].I32Args = 0; m.Functions[1].U32Args = 1; m.Functions[1].RefMask = 1 }},
		{"unsigned-void", func(m *Module) {
			m.Functions[1].I32Result = false
			m.Functions[1].U32Result = true
			m.Functions[1].Void = true
		}},
		{"exported-unsigned-parameter", func(m *Module) { m.Functions[0].U32Args = 1 }},
		{"exported-unsigned-result", func(m *Module) { m.Functions[0].U32Result = true }},
		{"also-ref", func(m *Module) { m.Functions[1].RefMask = 1 }},
		{"also-void", func(m *Module) { m.Functions[1].Void = true }},
		{"exported-parameter", func(m *Module) { m.Functions[0].I32Args = 1 }},
		{"exported-result", func(m *Module) { m.Functions[0].I32Result = true }},
	} {
		t.Run(test.name, func(t *testing.T) {
			m := fixture()
			test.edit(&m)
			if err := m.Verify(); err == nil {
				t.Fatal("accepted invalid integer boundary")
			}
		})
	}
}

func TestModuleFunctionBudget(t *testing.T) {
	m := callFixture()
	for len(m.Functions) < maxModuleFunctions {
		m.Functions = append(m.Functions, m.Functions[1])
	}
	m.Functions[0].Blocks[0].Calls[0] = DirectCall{Callee: maxModuleFunctions - 1, Args: []int{0}}
	if err := m.Verify(); err != nil {
		t.Fatalf("valid final function: %v", err)
	}
	m.Functions = append(m.Functions, m.Functions[1])
	if err := m.Verify(); err == nil {
		t.Fatal("accepted a module past the function budget")
	}
}
