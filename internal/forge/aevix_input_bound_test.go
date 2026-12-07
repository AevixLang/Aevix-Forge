package forge

import (
	"bytes"
	"strings"
	"testing"
)

func TestCheckedAevixMergedASTBound(t *testing.T) {
	base := []byte("{\"schemaVersion\":7,\"type\":\"Program\",\"body\":[{\"type\":\"Print\",\"args\":[{\"type\":\"String\",\"value\":\"answer\"}]}]}")
	for _, size := range []int{256<<10 + 1, MaxCheckedAevixBytes} {
		input := append(append([]byte(nil), base...), bytes.Repeat([]byte{' '}, size-len(base))...)
		if _, err := LowerCheckedAevixProgram(input); err != nil {
			t.Fatalf("%d bytes: %v", size, err)
		}
	}
	oversize := append(append([]byte(nil), base...), bytes.Repeat([]byte{' '}, MaxCheckedAevixBytes+1-len(base))...)
	if _, err := LowerCheckedAevixProgram(oversize); err == nil || !strings.Contains(err.Error(), "checked AST exceeds") {
		t.Fatalf("expected size rejection, got %v", err)
	}
}
