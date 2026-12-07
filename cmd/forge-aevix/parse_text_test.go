package main

import "testing"

func TestParseIntegerText(t *testing.T) {
	checkStandalone(t, "parse_integer_text.aev", "0 0 -2048 2147483647 81 0\n75 75\n")
}
