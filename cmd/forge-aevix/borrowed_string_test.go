package main

import "testing"

func TestBorrowedStringArguments(t *testing.T) {
	checkStandalone(t, "borrowed_string_arguments.aev", "helloあ 8 helloあ! 9\n4294967307\nhello\n")
}
