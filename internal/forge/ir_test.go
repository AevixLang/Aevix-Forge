package forge

import (
	"strings"
	"testing"
)

func TestParse(t *testing.T) {
	valid := "forge-ir 0\nargs 2\n%0 = arg 0\n%1 = arg 1\n%2 = add %0 %1\nret %2\n"
	p, err := Parse(strings.NewReader(valid))
	if err != nil || p.Arity != 2 || p.Result != 2 || len(p.Values) != 3 {
		t.Fatalf("%+v %v", p, err)
	}
	for _, s := range []string{
		strings.Replace(valid, "forge-ir 0", "forge-ir 1", 1),
		strings.Replace(valid, "arg 1", "arg 2", 1),
		strings.Replace(valid, "add %0", "add %2", 1),
		strings.Replace(valid, "ret %2", "ret %3", 1),
		strings.Replace(valid, "%1 =", "%0 =", 1),
		valid + "ret %0\n", strings.Repeat("x", 65537),
	} {
		if _, err := Parse(strings.NewReader(s)); err == nil {
			t.Errorf("accepted malformed IR: %q", s[:min(len(s), 70)])
		}
	}
}
