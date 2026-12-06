package main

import (
	"bytes"
	"strings"
	"testing"
)

func TestVersions(t *testing.T) {
	for _, test := range []struct {
		source  string
		opt, ok bool
	}{
		{"forge-ir 0\nargs 0\n%0 = const 1\nret %0\n", true, true},
		{"# initial comment\n\nforge-ir 1 # version\nblock 0 1\nret %0\n", false, true},
		{"forge-ir 1\nblock 0 1\nret %0\n", true, false},
		{"forge-ir 1\nblock 0 1\njmp 5 %0\n", false, false},
		{strings.Repeat("x", 65537), false, false},
	} {
		var out bytes.Buffer
		err := compile(strings.NewReader(test.source), &out, test.opt)
		if (err == nil) != test.ok || (out.Len() > 0) != test.ok {
			t.Fatalf("opt=%t ok=%t: err %v, output size %d", test.opt, test.ok, err, out.Len())
		}
	}
}
