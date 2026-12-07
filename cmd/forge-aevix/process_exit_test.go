package main

import (
	"os"
	"runtime"
	"testing"
)

func TestProgramExitFromRegister(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	source := `let one: i32 = 1;
let code: i32 = argc() + one;
exit(code);
`
	checkProgramTrap(t, root, source, "_exit", "", "")
}

func TestProgramDiagnosticExit(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	source := `let one: i32 = 1;
let zero: i32 = 0;
print "before";
if (one != zero) {
    epoch {
        let diagnostic: string = "ошибка";
        stderr_line(diagnostic);
        exit(one);
    }
}
print "unreachable";
`
	checkProgramTrap(t, root, source, "_exit", "before\n", "ошибка\n")
}
