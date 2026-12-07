package forge

import (
	"fmt"
	"strings"
	"testing"
)

func TestEnumBridgeRejectsTypeConfusion(t *testing.T) {
	header := `{"schemaVersion":7,"type":"Program","body":[
{"type":"EnumDecl","name":"Color","variants":["red","blue"]},
{"type":"EnumDecl","name":"Status","variants":["ready","busy"]},
{"type":"Let","name":"c","var_type":"Color","value":{"type":"MemberAccess","object":{"type":"Variable","value":"Color"},"member":"red"}}`
	var n = `{"type":"Variable","value":"c"}`
	for _, tc := range []struct{ name, tail, diagnostic string }{
		{"mismatched assignment", fmt.Sprintf(`{"type":"Assign","op":"=","name":%s,"value":{"type":"MemberAccess","object":{"type":"Variable","value":"Status"},"member":"ready"}}`, n), "must have type"},
		{"mismatched comparison", fmt.Sprintf(`{"type":"Print","args":[{"type":"CmpOp","op":"==","left":%s,"right":{"type":"Number","value":0}}]}`, n), "matching enum types"},
		{"enum as integer", fmt.Sprintf(`{"type":"Let","name":"bad","var_type":"i64","value":%s}`, n), "not an i64 expression"},
		{"duplicate variant", `{"type":"EnumDecl","name":"Bad","variants":["same","same"]}`, "distinct named variants"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, err := LowerCheckedAevixProgram([]byte(header + ",\n" + tc.tail + "]}"))
			if err == nil || !strings.Contains(err.Error(), tc.diagnostic) {
				t.Fatalf("expected %q, got %v", tc.diagnostic, err)
			}
		})
	}
}
