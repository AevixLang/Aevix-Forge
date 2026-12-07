package main

import "testing"

func TestCheckedSubstring(t *testing.T) {
	checkStandalone(t, "checked_substring.aev", "あ\né 3 0 true\n71 71 !\néあ!\n")
}
