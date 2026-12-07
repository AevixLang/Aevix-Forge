package main

import (
	"os"
	"runtime"
	"testing"
)

func TestRecursiveEpochDepthLimit(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	source := `func done(): i64 {
    epoch {
        let v: i64 = 7;
        return v;
    }
}
func dive(n: i32): i64 {
    let zero: i32 = 0;
    let one: i32 = 1;
    if (n == zero) {
        return done();
    }
    epoch {
        return dive(n - one);
    }
}
let count: i32 = 4095;
print "before";
epoch {
    print dive(count);
}
`
	checkProgramTrap(t, root, source, "___aevix_epoch_begin", "before\n", "arena out of memory\n")
}
