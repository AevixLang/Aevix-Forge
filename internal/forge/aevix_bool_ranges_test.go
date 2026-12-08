package forge

import "testing"

func TestRangeInliningIsOptIn(t *testing.T) {
	source := []byte(`{"Type":"Program","SchemaVersion":7,"Body":[
        {"Type":"FuncDecl","Name":"test_range","return_type":"bool","Params":[{"Type":"Param","Name":"x","var_type":"i32"}],"Body":[{"Type":"Return","Value":{"Type":"Or","Left":{"Type":"And","Left":{"Type":"CmpOp","Op":">=","Left":{"Type":"Variable","Value":"x"},"Right":{"Type":"Number","Value":2}},"Right":{"Type":"CmpOp","Op":"<=","Left":{"Type":"Variable","Value":"x"},"Right":{"Type":"Number","Value":4}}},"Right":{"Type":"Or","Left":{"Type":"CmpOp","Op":"==","Left":{"Type":"Variable","Value":"x"},"Right":{"Type":"Number","Value":8}},"Right":{"Type":"CmpOp","Op":"==","Left":{"Type":"Variable","Value":"x"},"Right":{"Type":"Number","Value":9}}}}}]},
        {"Type":"Print","Args":[{"Type":"Call","callee":"test_range","Args":[{"Type":"Number","Value":4}]}]}
    ]}`)
	for _, enable := range []bool{false, true} {
		m, err := LowerCheckedAevixProgramWithOptions(source, AevixLowerOptions{EnableBoolRanges: enable})
		if err != nil {
			t.Fatal(err)
		}
		calls := 0
		for _, b := range m.Functions[m.Entry].Blocks {
			calls += len(b.Calls)
		}
		if (calls == 0) != enable {
			t.Fatalf("opt in=%t, emitted %d calls", enable, calls)
		}
	}
}
