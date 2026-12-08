package forge

import (
	"bytes"
	"strings"
	"testing"
)

func TestVerifiedNativeIntegerThunk(t *testing.T) {
	source := []byte(`{"Type":"Program","SchemaVersion":7,"Body":[{"Type":"Print","Args":[{"Type":"Call","Callee":"calibrate_adc","Args":[{"Type":"Number","Value":3},{"Type":"Number","Value":4},{"Type":"Number","Value":5}]}]}]}`)
	sig := NativeSignature{Params: []string{"i32", "i32", "i32"}, Result: "i32"}
	opts := AevixLowerOptions{NativeSignatures: map[string]NativeSignature{"calibrate_adc": sig}}
	m, err := LowerCheckedAevixProgramWithOptions(source, opts)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if err = EmitDarwinARM64Module(&out, m); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "bl _calibrate_adc\n\tsxtw x0, w0") {
		t.Fatal("missing canonical ARM64 return")
	}
	out.Reset()
	if err = EmitLinuxX8664Module(&out, m); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "subq $8, %rsp\n\tcall calibrate_adc@PLT\n\taddq $8, %rsp\n\tmovslq %eax, %rax") {
		t.Fatal("missing aligned SysV call or signed return")
	}
	for _, bad := range []string{"main", "_hidden", "aevix_internal", "jump;\n", "llvm_intrinsic", "printf"} {
		if ValidateNativeSignature(bad, sig) == nil {
			t.Fatal("allowed unsafe symbol", bad)
		}
	}
	m.Functions[0].Cells = 1
	if m.Verify() == nil {
		t.Fatal("unverified native adapter accepted")
	}
}
