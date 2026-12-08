package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"aevixforge/internal/forge"
)

func TestLinuxScalarSourceBridge(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	tools := filepath.Join(root, "backend", "build")
	fe, sema := filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema")
	source := "../../examples/linux_score.aev"
	var out bytes.Buffer
	if err := runTargetProfile(fe, sema, "score", source, "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), ".type aevix_forge_entry,@function") ||
		!strings.Contains(out.String(), "jmp .Lforge_linux_block_") {
		t.Fatal("expected ELF scalar control flow")
	}
}

func TestLinuxPrivateSourceCalls(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	tools := filepath.Join(root, "backend", "build")
	fe, sema := filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema")
	var out bytes.Buffer
	if err := runTargetProfile(fe, sema, "route", "../../examples/linux_private_calls.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if n := strings.Count(out.String(), "call .Lforge_linux_func_0"); n != 2 {
		t.Fatalf("want two private calls; got %d", n)
	}
}

func TestLinuxNumericProgram(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	tools := filepath.Join(root, "backend", "build")
	fe, sema := filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema")
	source := "../../examples/linux_numeric_program.aev"
	var out bytes.Buffer
	if err := runTargetProfile(fe, sema, "", source, "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"main:", "call printf@PLT", "call putchar@PLT", "call .Lforge_linux_func_0"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing program assembly %q", want)
		}
	}
	out.Reset()
	if err := runTargetProfile(fe, sema, "edge_lane", "../../examples/import_slice_borrow/helpers.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil); err == nil || out.Len() != 0 {
		t.Fatal("exported Linux entry with a borrowed slice must not emit")
	}
	checkStandalone(t, "linux_numeric_program.aev", "55 10\n")
}

func TestLinuxExecutableValidationRejectsNonELF(t *testing.T) {
	bad := filepath.Join(t.TempDir(), "program")
	if err := os.WriteFile(bad, []byte("not an ELF"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := verifyLinuxExecutable(bad); err == nil {
		t.Fatal("non-ELF candidate passed executable verification")
	}
}

func TestLinuxLocalWordCells(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	tools := filepath.Join(root, "backend", "build")
	fe, sema := filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema")
	source := "../../examples/linux_mutable_flag.aev"
	var out bytes.Buffer
	if err := runTargetProfile(fe, sema, "", source, "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "movq $0, ") {
		t.Fatal("local word cell needs an initialized frame slot")
	}
	checkStandalone(t, "linux_mutable_flag.aev", "15\n")
}

func TestLinuxLocalNarrowArithmetic(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	source := "../../examples/linux_narrow_arithmetic.aev"
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", source, "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"movslq", "cmpl"} {
		if !strings.Contains(out.String(), s) {
			t.Fatalf("missing narrow operation %s", s)
		}
	}
	checkStandalone(t, "linux_narrow_arithmetic.aev", "-2147483648 4294967295 0 1\n")
}

func TestLinuxArgCount(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	source := "../../examples/linux_arg_count.aev"
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", source, "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), "movslq .Lforge_linux_arg_count(%rip)") != 2 ||
		strings.Count(out.String(), "movl %eax, .Lforge_linux_arg_count(%rip)") != 1 {
		t.Fatal("argument count should be captured once and read by both functions")
	}
	checkStandalone(t, "linux_arg_count.aev", "0 0\n")
}

func TestLinuxLocalText(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	source := "../../examples/linux_text.aev"
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", source, "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{".Lforge_linux_text_0_1:", ".Lforge_linux_text_1_1:", "jae .Lforge_linux_byte_"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("missing %s", want)
		}
	}
	checkStandalone(t, "linux_text.aev", "helper é! 3\nmain мир% 7 208 -1 -1 7\n")
}

func TestLinuxArgText(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	source := "../../examples/linux_arg_text.aev"
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", source, "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "call strlen@PLT") || !strings.Contains(out.String(), "jae .Lforge_linux_arg_") {
		t.Fatal("expected guarded argv data")
	}
	checkStandalone(t, "linux_arg_text.aev", "0 0 0 0 0\n \n")
}

func TestLinuxBorrowedText(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	source := "../../examples/linux_borrowed_text.aev"
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", source, "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "call .Lforge_linux_func_0") {
		t.Fatal("missing private text call")
	}
	checkStandalone(t, "linux_borrowed_text.aev", " 0\n23\n")
}

func TestLinuxParseTextLinkPlan(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	for _, tc := range []struct {
		file string
		want bool
	}{{"linux_parse_text.aev", true}, {"linux_numeric_program.aev", false}} {
		var out bytes.Buffer
		var plan linuxLinkPlan
		if err := runTargetWithLinkPlan(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
			"", "../../examples/"+tc.file, "linux-x86_64", &out, forge.DarwinOptions{}, nil, &plan); err != nil {
			t.Fatal(err)
		}
		if plan.requireRuntime != tc.want {
			t.Fatalf("%s runtime=%t", tc.file, plan.requireRuntime)
		}
	}
	checkStandalone(t, "linux_parse_text.aev", "0 -14\n")
}

func TestLinuxFileLineBridge(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	var plan linuxLinkPlan
	if err := runTargetWithLinkPlan(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/linux_read_line.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil, &plan); err != nil {
		t.Fatal(err)
	}
	if !plan.requireRuntime || !strings.Contains(out.String(), "call __aevix_file_next@PLT") {
		t.Fatal("expected runtime-backed file reading")
	}
}

func TestLinuxModularTSVEpochBridge(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	var plan linuxLinkPlan
	if err := runTargetWithLinkPlan(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/tsv_modules/main.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil, &plan); err != nil {
		t.Fatal(err)
	}
	for _, op := range []string{"__aevix_epoch_begin@PLT", "__aevix_epoch_end@PLT", "__aevix_file_next@PLT", "call .Lforge_linux_func_0"} {
		if !strings.Contains(out.String(), op) {
			t.Fatalf("missing %s", op)
		}
	}
	if !plan.requireRuntime {
		t.Fatal("streaming epoch requires runtime")
	}
}

func TestLinuxConcatText(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	source := "../../examples/linux_concat_text.aev"
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", source, "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "cmpq $2147483647") || !strings.Contains(out.String(), "call __aevix_alloc@PLT") {
		t.Fatal("expected guarded allocation")
	}
	checkStandalone(t, "linux_concat_text.aev", "pré雪 7\npré\npré\n")
}

func TestLinuxFormatIntegerText(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	source := "../../examples/format_integer_text.aev"
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", source, "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"__aevix_int_to_str", "__aevix_i64_to_str", "__aevix_u64_to_str"} {
		if !strings.Contains(out.String(), "call "+name+"@PLT") {
			t.Fatalf("missing %s", name)
		}
	}
}

func TestLinuxAtomicReportBridge(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	var plan linuxLinkPlan
	if err := runTargetWithLinkPlan(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/atomic_report_output.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil, &plan); err != nil {
		t.Fatal(err)
	}
	if !plan.requireRuntime || !strings.Contains(out.String(), "call __aevix_file_replace@PLT") {
		t.Fatal("expected runtime-backed atomic output")
	}
}

func TestLinuxCheckedDivisionBridge(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	var plan linuxLinkPlan
	if err := runTargetWithLinkPlan(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/linux_checked_division.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil, &plan); err != nil {
		t.Fatal(err)
	}
	if !plan.requireRuntime {
		t.Fatal("checked division must link the trap runtime")
	}
	for _, instruction := range []string{"\tidivl ", "\tidivq ", "\tdivl ", "\tdivq ", "\tcall __aevix_invalid_integer_arithmetic@PLT\n"} {
		if !strings.Contains(out.String(), instruction) {
			t.Fatalf("missing %q", instruction)
		}
	}
}

func TestLinuxTypedIntegerCalls(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	fe, sema := filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema")
	source := "../../examples/linux_typed_integer_calls.aev"
	if err := runTargetProfile(fe, sema, "", source, "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	for _, instruction := range []string{"movslq %edi, %rax", "movl %esi, %eax", "call .Lforge_linux_func_0", "call .Lforge_linux_func_1"} {
		if !strings.Contains(out.String(), instruction) {
			t.Fatalf("missing %q", instruction)
		}
	}
	out.Reset()
	if err := runTargetProfile(fe, sema, "signed_next", source, "linux-x86_64", &out, forge.DarwinOptions{}, nil); err == nil || out.Len() != 0 {
		t.Fatal("typed entry remains private; export should not emit")
	}
	checkStandalone(t, "linux_typed_integer_calls.aev", "-2147483631 17\n-2147483648 0 0 1 18446744073709551615\n")
}

func TestLinuxCheckedIntegerCasts(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	var plan linuxLinkPlan
	if err := runTargetWithLinkPlan(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/linux_checked_integer_casts.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil, &plan); err != nil {
		t.Fatal(err)
	}
	if !plan.requireRuntime || !strings.Contains(out.String(), "call __aevix_invalid_numeric_conversion@PLT") {
		t.Fatal("checked numeric conversion requires the matching trap runtime")
	}
	checkStandalone(t, "linux_checked_integer_casts.aev", "before\n-2147483648 2147483647 4294967295 9223372036854775807 18446744073709551615\n")
}

func TestLinuxUnsignedIntegerPrinting(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/u64_calls.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "leaq .Lforge_linux_print_u64(%rip), %rdi") {
		t.Fatal("unsigned integer output must not use the signed format")
	}
}

func TestLinuxTextEquality(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/linux_text_equality.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "call memcmp@PLT") {
		t.Fatal("expected byte-wise text comparison")
	}
}

func TestLinuxCheckedSubstring(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	var plan linuxLinkPlan
	if err := runTargetWithLinkPlan(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/checked_substring.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil, &plan); err != nil {
		t.Fatal(err)
	}
	if !plan.requireRuntime || !strings.Contains(out.String(), "call __aevix_substr@PLT") {
		t.Fatal("expected runtime-backed substring")
	}
}

func TestLinuxByteExactStdout(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	var plan linuxLinkPlan
	if err := runTargetWithLinkPlan(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/byte_exact_stdout.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil, &plan); err != nil {
		t.Fatal(err)
	}
	if !plan.requireRuntime || !strings.Contains(out.String(), "call __aevix_stdout_put@PLT") {
		t.Fatal("expected runtime-backed exact stdout bytes")
	}
}

func TestLinuxFixedArrays(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/linux_fixed_arrays.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	for _, instruction := range []string{"rep movsq", ".Lforge_linux_array_oob", "call exit@PLT"} {
		if !strings.Contains(out.String(), instruction) {
			t.Fatalf("missing %q", instruction)
		}
	}
	checkStandalone(t, "linux_fixed_arrays.aev", "before\n106 6\n53 106\n12 12\n")
}

func TestLinuxOwnedI64Slices(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	var plan linuxLinkPlan
	if err := runTargetWithLinkPlan(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/linux_local_i64_slices.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil, &plan); err != nil {
		t.Fatal(err)
	}
	if !plan.requireRuntime || !strings.Contains(out.String(), "call memset@PLT") ||
		!strings.Contains(out.String(), "call __aevix_invalid_array_length@PLT") {
		t.Fatal("expected runtime-backed zero-initialized checked slices")
	}
	checkStandalone(t, "linux_local_i64_slices.aev", "before\n4 0 0\n4 7 11 0\n")
}

func TestLinuxOwnedNarrowSlices(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/linux_local_narrow_slices.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	for _, instruction := range []string{"movslq (%rdx,%rcx,4), %rax", "movl (%rdx,%rcx,4), %eax", "movl %eax, (%rdx,%rcx,4)", "cmpq $536870911"} {
		if !strings.Contains(out.String(), instruction) {
			t.Fatalf("missing %q", instruction)
		}
	}
}

func TestLinuxBorrowedSliceCalls(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	for _, source := range []string{"import_slice_borrow/main.aev", "linux_borrowed_slice_bounds.aev"} {
		t.Run(source, func(t *testing.T) {
			var out bytes.Buffer
			if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
				"", filepath.Join("../../examples", source), "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
				t.Fatal(err)
			}
			for _, instruction := range []string{"(%rsp), %r9", "movq %rax, 0(%rsp)", "movq 8(%rax), %r11", "call .Lforge_linux_func_"} {
				if !strings.Contains(out.String(), instruction) {
					t.Fatalf("missing %q", instruction)
				}
			}
		})
	}
}

func TestLinuxPrivateI64References(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/linux_private_i64_refs.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	for _, instruction := range []string{"leaq ", "movq %rax, 0(%rsp)", "movq (%rdx), %rax", "movq %rax, (%rdx)"} {
		if !strings.Contains(out.String(), instruction) {
			t.Fatalf("missing %q", instruction)
		}
	}
	checkStandalone(t, "linux_private_i64_refs.aev", "44 19 25\n")
}

func TestLinuxDeferredCleanup(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	for _, source := range []string{"defer_cleanup.aev", "linux_defer_borrowed_text.aev"} {
		t.Run(source, func(t *testing.T) {
			var out bytes.Buffer
			if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
				"", filepath.Join("../../examples", source), "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
				t.Fatal(err)
			}
			for _, instruction := range []string{"call .Lforge_linux_func_", "call __aevix_epoch_end@PLT"} {
				if !strings.Contains(out.String(), instruction) {
					t.Fatalf("missing %q", instruction)
				}
			}
		})
	}
}

func TestDefaultIntAliasOnBothTargets(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/default_int_alias.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "movslq") {
		t.Fatal("missing signed integer canonicalization")
	}
	checkStandalone(t, "default_int_alias.aev", "-2147483648 -2147483647\n")
}

func TestInferredI32CopiesOnBothTargets(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/inferred_i32_gcd.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "idivl") {
		t.Fatal("expected 32-bit checked remainder")
	}
	checkStandalone(t, "inferred_i32_gcd.aev", "0\n")
}

func TestReachablePrivateProgram(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	input := "../../examples/reachable_private.aev"
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", input, "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if strings.Count(out.String(), ".type ") != 3 {
		t.Fatal("expected only main and two reachable private bodies")
	}
	source, err := os.ReadFile(input)
	if err != nil {
		t.Fatal(err)
	}
	fe, sema := filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema")
	needed := filepath.Join(t.TempDir(), "main.aev")
	if err := os.WriteFile(needed, append(bytes.Clone(source), []byte("\nprint unused(\"needed\");\n")...), 0600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := runTargetProfile(fe, sema, "", needed, "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil || strings.Count(out.String(), ".type ") != 4 {
		t.Fatalf("newly reachable string result body was not emitted: %v", err)
	}

	blocked := filepath.Join(t.TempDir(), "main.aev")
	if err := os.WriteFile(blocked, append(bytes.Clone(source), []byte("\nfunc blocked(value: string): string { return upper(value); }\nprint blocked(\"needed\");\n")...), 0600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := runTargetProfile(fe, sema, "", blocked, "linux-x86_64", &out, forge.DarwinOptions{}, nil); err == nil || out.Len() != 0 {
		t.Fatal("reachable unsupported operation must be rejected before assembly")
	}
	checkStandalone(t, "reachable_private.aev", "40\n42\n")
}

func TestLinuxPersistentReferences(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/linux_persistent_refs.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	checkStandalone(t, "linux_persistent_refs.aev", "64 12 52\n")
}

func TestPrivateFlatRecordReturns(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/private_record_returns.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "leaq ") || !strings.Contains(out.String(), "movq %rax, 8(%rsp)") {
		t.Fatal("expected caller-owned result cells, including a stack argument")
	}
	checkStandalone(t, "private_record_returns.aev", "7\ntrue -7 35\n2\ntrue -7 10\n3 0\n")
}

func TestContextualI32Arithmetic(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/contextual_i32_arithmetic.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "idivl") {
		t.Fatal("expected checked i32 division")
	}
	checkStandalone(t, "contextual_i32_arithmetic.aev", "-4 5 -2147483648 1073741823 -2147483648\n")
}

func TestPrivateBooleanResults(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/private_bool_results.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	checkStandalone(t, "private_bool_results.aev", "9\ntrue false false\nshort\n")
}

func TestPrivateLiteralStringResults(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/private_literal_string_results.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), ".Lforge_linux_text_choice_") {
		t.Fatal("missing literal string choice lowering")
	}
	checkStandalone(t, "private_literal_string_results.aev", "9\n雪 3\n9\n0\n9\n雪\n9\nmissing ready 雪\n")
}

func TestInferredTextLocalBindings(t *testing.T) {
	checkStandalone(t, "inferred_text_local_bindings.aev", "日本 日本語 日本語 日本\n")
}

func TestSmallIndexedStringArrays(t *testing.T) {
	checkStandalone(t, "small_indexed_string_arrays.aev", "4 0\n雪 雪雪 6\n0 雪雪\n")
}

func TestLinuxPrivateProcessExit(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/private_process_exit.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "call exit@PLT\n\tud2") {
		t.Fatal("private exit must call libc and not return to its caller")
	}
}

func TestLocalDynamicStringSlices(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	for _, target := range []string{"darwin-arm64", "linux-x86_64"} {
		var out bytes.Buffer
		if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
			"", "../../examples/local_dynamic_string_slices.aev", target, &out, forge.DarwinOptions{}, nil); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), "slice_alloc") && !strings.Contains(out.String(), "__aevix_alloc") {
			t.Fatalf("%s omitted the runtime allocation", target)
		}
	}
}

func TestReadonlyStringSliceParameters(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/readonly_string_slice_parameters.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "movq %rax, 0(%rsp)") || !strings.Contains(out.String(), "movq 8(%rax), %r11") {
		t.Fatal("stack descriptor argument and callee length snapshot missing")
	}
	checkStandalone(t, "readonly_string_slice_parameters.aev", "雪\n24\n")
}

func TestOwnedStringSliceResults(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	ref := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(ref, "aevix-frontend"), filepath.Join(ref, "aevix-sema"),
		"", "../../examples/owned_string_slice_results.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "movq %rdx,") {
		t.Fatal("returned length lane missing")
	}
	checkStandalone(t, "owned_string_slice_results.aev", "7\n3 猫! last\n7\n4 雪! last\n猫! 0\n")
}

func TestOrderedStringSliceRecordFields(t *testing.T) {
	checkStandalone(t, "ordered_string_slice_record_fields.aev", "1\n2\n3\n1 3 8 雪 2\n")
}

func TestPairedStringSliceRecordFields(t *testing.T) {
	checkStandalone(t, "paired_string_slice_record_fields.aev", "1\n2\n3\none 雪 two 1 3 2 8\nshared 7\none two\n")
}

func TestTypedOwnedSliceRecordFields(t *testing.T) {
	checkStandalone(t, "typed_owned_slice_record_fields.aev", "4 2 -2147483648 2147483647 -7 17\n雪 5000000000 true\n-2147483648 17\n")
}

func TestStringAffixPredicates(t *testing.T) {
	checkStandalone(t, "string_affix_predicates.aev", "true true true\ntrue true false false\ntrue false true\ntrue true false\n")
}

func TestByValueRecordArguments(t *testing.T) {
	checkStandalone(t, "by_value_record_arguments.aev", "4 雪 7 3 5000000000\n5000000000 9 -9 7 -9\n")
}

func TestInferredBooleanExpressions(t *testing.T) {
	checkStandalone(t, "inferred_boolean_expressions.aev", "true true true true 0\ntrue\nfalse false false true 1\nfalse\n")
}

func TestRebindNumericSliceFields(t *testing.T) {
	checkStandalone(t, "rebind_numeric_slice_fields.aev", "2 3 7 9\n3 2 9 7\n")
}

func TestBorrowRecordFields(t *testing.T) {
	checkStandalone(t, "borrow_record_fields.aev", "5000000100 5000000000\n10000000100 10000000000\n2 10000000000 key 雪 雪! key two two!\n")
}

func TestStreamingAtomicOutput(t *testing.T) {
	checkStandalone(t, "streaming_atomic_output.aev", "true\nold\nvalue\ntrue\nhead\n雪 TAIL\nfalse\n")
}

func TestPrivateBoolParameters(t *testing.T) {
	checkStandalone(t, "private_bool_parameters.aev", "11 22 31 42 51 61\n")
}

func TestLoopSliceResults(t *testing.T) {
	checkStandalone(t, "loop_slice_results.aev", "5 row0!\n4 row1!\n3 row2!\n2 row3!\n1 row4!\nrow0!\n")
}

func TestThreeSliceRecord(t *testing.T) {
	checkStandalone(t, "three_slice_record.aev", "2 3 4\n雪 -9 5000000000 7\n-8 -8\n")
}

func TestScalarTextRecords(t *testing.T) {
	checkStandalone(t, "scalar_text_records.aev", "data 雪\n0 data 雪 updated 7 false\n")
}

func TestNativeStringHash(t *testing.T) {
	checkStandalone(t, "string_hash.aev", "18652613 440920331 1347477477\n513665217 2057029407\n31\n")
}

func TestWiderRecordReturn(t *testing.T) {
	checkStandalone(t, "wider_record_return.aev", "0 3 5 9\n0 4 7 9\n")
}

func TestBorrowedNumericRebind(t *testing.T) {
	checkStandalone(t, "borrowed_numeric_rebind.aev", "4 42 2\n2 19 2\n2 19 7\n7 19 7\n42 4\n")
}

func TestBorrowedTextRebind(t *testing.T) {
	checkStandalone(t, "borrowed_text_rebind.aev", "雪 2 5 1\n雪! 8 12 1 5\n")
}

func TestNativeCharAt(t *testing.T) {
	checkStandalone(t, "native_char_at.aev", "e 0 0\n233 155 170\no 0\n")
}

func TestPackedSliceArguments(t *testing.T) {
	checkStandalone(t, "packed_slice_arguments.aev", "true 18 false 0\n")
}

func TestEmptySliceLiterals(t *testing.T) {
	checkStandalone(t, "empty_slice_literals.aev", "0 0 1 one\n")
}

func TestStringMatchExpressions(t *testing.T) {
	checkStandalone(t, "string_match_expr.aev", "1 2 0 -1 17 1\n")
}

func TestFiveWordConfigResult(t *testing.T) {
	checkStandalone(t, "five_word_config_result.aev", "true 20 200 5000000000 false x 雪\nfalse 0 0 0 true 0\n")
}

func TestPackedByteSlices(t *testing.T) {
	checkStandalone(t, "packed_byte_slices.aev", "-1 3 19 0 255\n0 0 201\n")
}

func TestCopyByteSliceToText(t *testing.T) {
	checkStandalone(t, "byte_to_text.aev", "Aé 3 195 169 90\n0 0 0 0\n2 0 255\n")
}

func TestBoundedStreamInput(t *testing.T) {
	checkStandalone(t, "stream_input.aev", "0 0 0 -1 -1 -1 true\ntrue true\n")
}

func TestPackedWideTextCall(t *testing.T) {
	checkStandalone(t, "packed_text_call.aev", "130 é 雪abc\n80 é雪abc\n")
}

func TestPackedWideRecordResult(t *testing.T) {
	checkStandalone(t, "packed_record_out.aev", "true 12 23 33 44 é雪\nfalse 11 21 33 44 aa\n")
}

func TestInferredIntegerCasts(t *testing.T) {
	checkStandalone(t, "inferred_integer.aev", "-2147483648 4294967297 4294967297 -2147483648 1 -41\n-1 70\n")
}

func TestNativeByteEquality(t *testing.T) {
	checkStandalone(t, "byte_equality.aev", "true false true\ntrue false true 6\ntrue false true 8\n")
}

func TestContextualI64LiteralComparisons(t *testing.T) {
	checkStandalone(t, "i64_literal_compare.aev", "true true false true true true\nfalse true true false\nfalse true true\n")
}

func TestNestedByteScratch(t *testing.T) {
	checkStandalone(t, "nested_byte_scratch.aev", "24 0 88 A\n")
}

func TestNativeByteOrdinalMatch(t *testing.T) {
	checkStandalone(t, "ordinal_byte_match.aev", "10 11 12 13 -1 -1 -1\n-1 -1 -1 4 -9\n")
}

func TestTextAssignmentScratch(t *testing.T) {
	checkStandalone(t, "text_assignment_scratch.aev", "82 p雪 雪 / p\nppp雪0\n82 p雪\n")
}

func TestPackedBooleanSlices(t *testing.T) {
	checkStandalone(t, "bool_slice.aev", "false true true é 3\nfalse true\n")
}

func TestMixedPrivateRecordResults(t *testing.T) {
	checkStandalone(t, "mixed_results.aev", "-19 @雪 雪! true 2 2 2 2\n-19 @雪 雪! true 2\n-19 @é é! true 3\n")
}

func TestPrivateArgumentReads(t *testing.T) {
	checkStandalone(t, "private_args.aev", "0 0 0 0 0\n")
}

func TestByteTextContains(t *testing.T) {
	checkStandalone(t, "text_contains.aev", "true true false false\ntrue true false true\n")
}

func TestInlineBooleanRanges(t *testing.T) {
	checkStandalone(t, "inline_bool_ranges.aev", "in 1\nfalse true true true false true false false 3\n")
}

func TestFourPrivateSliceResults(t *testing.T) {
	checkStandalone(t, "four_slice_results.aev", "3 2 1 4\nlast雪 true -51 231\n")
}

func TestNestedSliceRecord(t *testing.T) {
	checkStandalone(t, "nested_record.aev", "3 last雪 true 97 231\n46 46\n")
}

func TestPrivateSliceLiteralArguments(t *testing.T) {
	checkStandalone(t, "literal_slice_args.aev", "x 雪! false true\n2\nscope é true true\n2\n")
}

func TestFreshRecordSliceDescriptors(t *testing.T) {
	checkStandalone(t, "fresh_record_slices.aev", "before true -7 9 3 231\n")
}

func TestNativeConditionalEpochSlice(t *testing.T) {
	checkStandalone(t, "conditional_epoch_slice.aev", "first 1\n0\n1\n雪 1\n2\n雪 1\n3\n")
}

func TestFixedI32ArrayLiterals(t *testing.T) {
	checkStandalone(t, "fixed_i32_literal.aev", "-2147483648 2147483647 -2147483648 -3 3\n7 4\n")
}

func TestHotBlockCleanup(t *testing.T) {
	checkStandalone(t, "hot_blocks.aev", "15\n0\nloop\n1\n2\nfallthrough\n80\n90\n1\n80\n90\n9\n")
}

func TestForInArrayAndSliceSnapshot(t *testing.T) {
	checkStandalone(t, "for_in_snapshot.aev", "1\n2\n3\n3 90\n1\n8\n8\n3\n8 4\none\ntwo\ntwo\n")
}

func TestStringSplitOnBothBackends(t *testing.T) {
	checkStandalone(t, "string_split.aev", "5\n[a]\n[β]\n[]\n[z]\n[]\n1 abc\n1 0\n3 β\n3 β\nz\n3 0 0 a\n")
}

func TestStringJoinOnBothBackends(t *testing.T) {
	checkStandalone(t, "string_join.aev", "[x;β;;]\n[xβ]\n0\nx|y|z\nβ\n")
}

func TestInlineStringSplitOnBothBackends(t *testing.T) {
	checkStandalone(t, "inline_split.aev", "4\n[x]\n[β]\n[]\nγ//δ\n")
}

func TestTypedSignedSliceLiterals(t *testing.T) {
	checkStandalone(t, "typed_signed_slice_literal.aev", "3 1 9 -3 2\n4\n0\n9\n")
}

func TestLinuxLocalFloatAssembly(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	tools := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema"),
		"", "../../examples/linux_float_edges.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"addss ", "divsd ", "ucomisd ", "setnp %dl", "cvtss2sd ", "cvtsd2ss ", "movl $1, %eax\n\tcall printf@PLT"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing floating code %q", want)
		}
	}
}

func TestLinuxFloatCastAssembly(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	tools := filepath.Join(root, "backend", "build")
	for _, tc := range []struct{ file, op string }{
		{"checked_float_to_int.aev", "cvttsd2siq "}, {"float_conversions.aev", "cvtsi2ssq "}, {"linux_wide_float_cast.aev", "shrq $1, %rax"},
	} {
		var out bytes.Buffer
		if err := runTargetProfile(filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema"),
			"", "../../examples/"+tc.file, "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(out.String(), tc.op) {
			t.Errorf("%s missing %s", tc.file, tc.op)
		}
	}
}

func TestLinuxPrivateFloatLanes(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	tools := filepath.Join(root, "backend", "build")
	var out bytes.Buffer
	if err := runTargetProfile(filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema"),
		"", "../../examples/linux_float_private_lanes.aev", "linux-x86_64", &out, forge.DarwinOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"%xmm7", "movd %xmm0, %eax", "movq %xmm0, %rax", "movq %rax, 0(%rsp)"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("missing floating argument or return lane %q", want)
		}
	}
}

func TestInferredFloatLocals(t *testing.T) {
	checkStandalone(t, "inferred_float_locals.aev", "0.000000 16777216.000000\n6.000000 -0.000000 true\n")
}

func TestFloatingSqrt(t *testing.T) {
	checkStandalone(t, "float_sqrt.aev", "2.000000 3.000000 -0.000000 inf\nfalse false false\n")
}

func TestFloatingRounding(t *testing.T) {
	checkStandalone(t, "float_rounding.aev", "1.000000 2.000000 -3.000000 -2.000000\n-0.000000 -0.000000 0.000000 0.000000\n-1.000000 -0.000000 0.000000 1.000000\n4503599627370495.000000 4503599627370496.000000 -inf inf\nfalse false\n")
}

func TestLinuxFloatingRoundingLinkPlan(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" {
		t.Skip("requires built Aevix reference")
	}
	tools := filepath.Join(root, "backend", "build")
	for _, file := range []string{"float_rounding.aev", "float_sqrt.aev"} {
		var out bytes.Buffer
		var plan linuxLinkPlan
		if err := runTargetWithLinkPlan(filepath.Join(tools, "aevix-frontend"), filepath.Join(tools, "aevix-sema"), "", "../../examples/"+file, "linux-x86_64", &out, forge.DarwinOptions{}, nil, &plan); err != nil {
			t.Fatal(err)
		}
		rounding := file == "float_rounding.aev"
		if plan.requireRuntime || plan.requireMath != rounding || strings.Contains(out.String(), "call floor@PLT") != rounding || strings.Contains(out.String(), "call ceil@PLT") != rounding {
			t.Fatalf("%s: wrong plan %+v", file, plan)
		}
	}
}

func TestFloatingUnaryMath(t *testing.T) {
	checkStandalone(t, "float_unary_math.aev", "0.479426 0.877583 0.546302\n1.903311 0.693147 2.718282\n-0.000000 -0.000000 -inf 0.000000\nfalse false\n")
}

func TestFloatingPow(t *testing.T) {
	checkStandalone(t, "float_pow.aev", "2.000000 9.000000 27.000000\n-8.000000 16.000000 0.125000\n-0.000000 0.000000 -inf\n0.000000 1.000000 1.000000\nfalse false\n")
}

func TestDefaultIntegerLiteralPrint(t *testing.T) {
	checkStandalone(t, "default_integer_print.aev", "81\n5 2 -5\n-2147483648 -1073741824 1\n")
}

func TestCheckedStringIndexPrint(t *testing.T) {
	checkStandalone(t, "string_index_print.aev", "195 \xc3 \xa9 A\nA\n")
}

func TestFixedArraySliceArgumentCopies(t *testing.T) {
	checkStandalone(t, "fixed_array_slice_arg.aev", "4 -7 -1000000000 5000000000\n4 4\n")
}

func TestF64FixedArray(t *testing.T) {
	checkStandalone(t, "f64_fixed_array.aev", "0.500000 1.500000\n[2.500000, -2.000000]\n[3.000000, -0.000000]\n")
}
