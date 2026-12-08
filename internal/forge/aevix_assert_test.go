package forge

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestAssertConstantPolicy(t *testing.T) {
	for _, tc := range []struct {
		source string
		known  bool
		value  bool
		err    string
	}{
		{`{"type":"Bool","value":false}`, true, false, ""},
		{`{"type":"Number","value":8}`, true, true, ""},
		{`{"type":"CmpOp","op":"==","left":{"type":"Number","value":1},"right":{"type":"Float","value":2.0}}`, true, false, ""},
		{`{"type":"CmpOp","op":"!=","left":{"type":"Number","value":1},"right":{"type":"Float","value":2.0}}`, true, true, ""},
		{`{"type":"Add","left":{"type":"Number","value":1},"right":{"type":"Number","value":2}}`, false, false, "unsupported compile-time"},
		{`{"type":"Variable","value":"example"}`, false, false, ""},
	} {
		var n aevNode
		if err := json.Unmarshal([]byte(tc.source), &n); err != nil {
			t.Fatal(err)
		}
		known, value, err := assertConstant(&n, 0)
		if known != tc.known || value != tc.value || (tc.err == "" && err != nil) || (tc.err != "" && (err == nil || !strings.Contains(err.Error(), tc.err))) {
			t.Errorf("%s: got (%v, %v, %v)", tc.source, known, value, err)
		}
	}
}
