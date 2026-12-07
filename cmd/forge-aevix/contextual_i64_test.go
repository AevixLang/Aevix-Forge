package main

import "testing"

func TestContextualI64Literals(t *testing.T) {
	checkStandalone(t, "contextual_i64_literals.aev",
		"9223372036854775807 2147483648 3000000000 9223372036854775807\n6000000000\n")
}
