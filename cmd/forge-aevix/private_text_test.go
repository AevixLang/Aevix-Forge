package main

import "testing"

func TestPrivateTextLocals(t *testing.T) {
	checkStandalone(t, "private_text_locals.aev", "начало\nвода! 9\nвода\n7\nконец\n")
}
