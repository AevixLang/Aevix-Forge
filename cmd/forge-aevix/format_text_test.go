package main

import "testing"

func TestFormatIntegerText(t *testing.T) {
	checkStandalone(t, "format_integer_text.aev",
		"-9223372036854775808 18446744073709551615 4294967295 -12345 42 tag\ntag-12345 -12345 20\ntag\n")
}
