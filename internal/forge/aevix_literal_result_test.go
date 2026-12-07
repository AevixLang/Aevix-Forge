package forge

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestLiteralResultTextTableGuards(t *testing.T) {
	var body []aevNode
	if err := json.Unmarshal([]byte(`[{"type":"Return","value":{"type":"Variable","value":"arena_value"}}]`), &body); err != nil {
		t.Fatal(err)
	}
	if _, err := literalResults(body, 0); err == nil || !strings.Contains(err.Error(), "only direct string literals") {
		t.Fatalf("dynamic return accepted: %v", err)
	}
	f := Flow{
		Texts: []string{"", "value"}, TextCells: 1, Cells: 1,
		TextChoiceTables: [][]int{{1}},
		Blocks:           []Block{{Values: []Inst{{Op: Const}, {Op: SelectTextLiteral, B: 0}, {Op: Const}}, End: Term{Op: Ret, Value: 2}}},
	}
	if err := (Module{Functions: []Flow{f}, Program: true}).Verify(); err != nil {
		t.Fatal(err)
	}
	f.TextChoiceTables = [][]int{{2}}
	if err := (Module{Functions: []Flow{f}, Program: true}).Verify(); err == nil {
		t.Fatal("out-of-bounds literal accepted")
	}
}
