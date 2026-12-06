package main

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestCheckedDivRemDifferential(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	fe := filepath.Join(root, "backend", "build", "aevix-frontend")
	se := filepath.Join(root, "backend", "build", "aevix-sema")
	rt := filepath.Join(root, "backend", "build", "runtime.o")
	aevix := filepath.Join(root, "aevix")
	d := t.TempDir()
	write := func(name, content string) string {
		t.Helper()
		p := filepath.Join(d, name)
		if err := os.WriteFile(p, []byte(content), 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	src := "../../examples/divrem.aev"
	aev, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	var asm bytes.Buffer
	if err := run(fe, se, "divide", src, &asm); err != nil {
		t.Fatal(err)
	}
	write("forge.s", asm.String())
	write("aevix.toml", "[package]\nname = \"divprobe\"\nversion = \"0.1.0\"\nentry = \"main.aev\"\n")
	write("main.c", `#include <stdint.h>
#include <stdio.h>
#include <stdlib.h>
#include <inttypes.h>
extern int64_t aevix_forge_entry(int64_t,int64_t,int64_t,int64_t);
int main(int argc, char **argv){
 if(argc!=4)return 99;
 puts("before");
 int64_t v=aevix_forge_entry(strtoll(argv[1],0,10),strtoll(argv[2],0,10),strtoll(argv[3],0,10),0);
 printf("%" PRId64 "\n",v);
 return 0;
}
`)
	invoke := func(exe string, args ...string) (string, string, int) {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, args...)
		cmd.Dir = d
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		stdout, err := cmd.Output()
		if ctx.Err() != nil {
			t.Fatalf("%s: %v", exe, ctx.Err())
		}
		code := 0
		if err != nil {
			e, ok := err.(*exec.ExitError)
			if !ok {
				t.Fatalf("%s: %v", exe, err)
			}
			code = e.ExitCode()
		}
		return string(stdout), stderr.String(), code
	}
	_, diag, code := invoke("xcrun", "clang", "-arch", "arm64", "forge.s", "main.c", rt, "-lm", "-o", "native")
	if code != 0 {
		t.Fatal(diag)
	}
	for _, test := range []struct {
		name, a, b, mode string
		exit             int
	}{
		{"quotient", "-17", "5", "0", 0},
		{"remainder", "-17", "5", "1", 0},
		{"negative-divisor", "17", "-5", "1", 0},
		{"minimum-valid", "-9223372036854775808", "2", "0", 0},
		{"zero-division", "1", "0", "0", 1},
		{"zero-remainder", "1", "0", "1", 1},
		{"overflow-division", "-9223372036854775808", "-1", "0", 1},
		{"overflow-remainder", "-9223372036854775808", "-1", "1", 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			source := fmt.Sprintf("%s\nlet a: i64 = %s; let b: i64 = %s; let mode: i64 = %s; let zero: i64 = 0; print \"before\"; print divide(a,b,mode,zero);\n", aev, test.a, test.b, test.mode)
			write("main.aev", source)
			// Build to a known path, then run that binary directly so only the
			// generated code's diagnostics and exit code enter the comparison.
			llvm := filepath.Join(d, "reference")
			_, diag, code := invoke(aevix, "build", "-o", llvm)
			if code != 0 {
				t.Fatalf("LLVM build: %s", diag)
			}
			wantOut, wantErr, wantCode := invoke(llvm)
			gotOut, gotErr, gotCode := invoke(filepath.Join(d, "native"), test.a, test.b, test.mode)
			if gotCode != test.exit || gotCode != wantCode || gotOut != wantOut || gotErr != wantErr || !strings.HasPrefix(gotOut, "before\n") {
				t.Fatalf("Forge %d %q %q; LLVM %d %q %q", gotCode, gotOut, gotErr, wantCode, wantOut, wantErr)
			}
		})
	}
}
