package main

import "testing"

func TestByteExactStdout(t *testing.T) {
	checkStandalone(t, "byte_exact_stdout.aev", "данные:42\xc3%end")
}
