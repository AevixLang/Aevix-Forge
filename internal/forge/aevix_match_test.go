package forge

import (
	"fmt"
	"strings"
	"testing"
)

func TestEnumMatchBridgeRejectsInvalidArms(t *testing.T) {
	header := `{"schemaVersion":7,"type":"Program","body":[
{"type":"EnumDecl","name":"Color","variants":["red","blue"]},
{"type":"EnumDecl","name":"Status","variants":["red"]},`
	variant := func(typ, name string) string {
		return fmt.Sprintf(`{"type":"MemberAccess","object":{"type":"Variable","value":%q},"member":%q}`, typ, name)
	}
	for _, tc := range []struct{ name, arms, error string }{
		{"missing variant", `{"value":` + variant("Color", "red") + `,"body":[]}`, "must be exhaustive"},
		{"duplicated variant", `{"value":` + variant("Color", "red") + `,"body":[]},{"value":` + variant("Color", "red") + `,"body":[]}`, "distinct named variants"},
		{"wrong enum", `{"value":` + variant("Color", "red") + `,"body":[]},{"value":` + variant("Status", "red") + `,"body":[]}`, "distinct named variants"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := header + `{"type":"Match","scrutinee":` + variant("Color", "blue") + `,"cases":[` + tc.arms + `]}]}`
			_, err := LowerCheckedAevixProgram([]byte(data))
			if err == nil || !strings.Contains(err.Error(), tc.error) {
				t.Fatalf("want %q, got %v", tc.error, err)
			}
		})
	}
}
