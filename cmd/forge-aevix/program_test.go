package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestStandaloneScalarProgram(t *testing.T) {
	t.Run("signed-i64-negation", func(t *testing.T) {
		checkStandalone(t, "signed_i64_negation.aev", "-9223372036854775808 -1 -3000000000 -9223372036854775808 3000000000\n")
	})
	t.Run("signed-i32-negation", func(t *testing.T) {
		checkStandalone(t, "signed_i32_negation.aev", "-2147483648 -1 -2147483648 1\n0 -1 -1\n")
	})
	t.Run("text-byte-inspection", func(t *testing.T) {
		checkStandalone(t, "text_bytes.aev", "4 231 140 171 9 -1 -1\n")
	})
	t.Run("u64-calls", func(t *testing.T) {
		checkStandalone(t, "u64_calls.aev", "1 0 18446744073709551615\n")
	})
	t.Run("local-u64", func(t *testing.T) {
		checkStandalone(t, "local_u64.aev", "18446744073709551615 9223372036854775808 0 18446744073709551615 0\ntrue true true true true true\n9223372036854775807\n17 3\n")
	})
	t.Run("f32-hot-loop", func(t *testing.T) {
		checkStandalone(t, "f32_hot_loop.aev", "3.000000 4.500000\n")
	})
	t.Run("checked-float-to-integer", func(t *testing.T) {
		checkStandalone(t, "checked_float_to_int.aev", "0 2147483647 -2147483648\n0 2147483520 4294967040\n")
	})
	t.Run("float-conversions", func(t *testing.T) {
		checkStandalone(t, "float_conversions.aev", "16777216.000000 16777216.000000 4294967295.000000 4294967296.000000\n-7.000000 -7.000000 16777216.000000 16777217.000000 -0.000000\n")
	})
	t.Run("local-f32", func(t *testing.T) {
		checkStandalone(t, "local_f32.aev", "16777216.000000 16777216.000000 true false inf\n0.000000\n")
	})
	t.Run("local-f64", func(t *testing.T) {
		checkStandalone(t, "local_f64.aev", "4.000000 0.333333 -0.000000\ninf -inf nan\nfalse false false false false false true\n3.000000 true true true true\n")
	})
	t.Run("enum-match-initializers", func(t *testing.T) {
		checkStandalone(t, "enum_match_initializers.aev", "20\n30\n20 30 -7 4294967295\n")
	})
	t.Run("enum-match-cleanup", func(t *testing.T) {
		checkStandalone(t, "enum_match_cleanup.aev", "11\n22\nend\n")
	})
	t.Run("enum-match", func(t *testing.T) {
		checkStandalone(t, "enum_match.aev", "b\nother\n7\n")
	})
	t.Run("nominal-local-enums", func(t *testing.T) {
		checkStandalone(t, "local_enums.aev", "green blue red green\ntrue true\nequal\n")
	})
	t.Run("local-slice-alias", func(t *testing.T) {
		checkStandalone(t, "slice_alias.aev", "3 42\n4294967295\n42\n")
	})
	t.Run("narrow-slices", func(t *testing.T) {
		checkStandalone(t, "narrow_slices.aev", "2 2 -1 4294967295\n-2 0 -2\n")
	})
	t.Run("unsigned-index", func(t *testing.T) {
		checkStandalone(t, "unsigned_array_index.aev", "8 42\n")
	})
	t.Run("wide-runtime-slice-length", func(t *testing.T) {
		checkStandalone(t, "slice_wide_length.aev", "3 0 42\n")
	})
	t.Run("slice-in-repeated-epoch", func(t *testing.T) {
		checkStandalone(t, "slice_in_repeated_epoch.aev", "0 0\n42 42\n0 0\n42 42\n")
	})
	t.Run("root-slice-across-epochs", func(t *testing.T) {
		checkStandalone(t, "slice_across_epochs.aev", "slice alive 42\n2 42 7 0\n")
	})
	t.Run("i64-slice-after-control-flow", func(t *testing.T) {
		checkStandalone(t, "slice_after_control_flow.aev", "4 0 42\n")
	})
	t.Run("literal-i64-slice", func(t *testing.T) {
		checkStandalone(t, "literal_i64_slice.aev", "3 0 0\n17 0\n")
	})
	t.Run("dynamic-i64-slice", func(t *testing.T) {
		checkStandalone(t, "dynamic_i64_slice.aev", "3 0 0\n0 4 8 12\n")
	})
	t.Run("struct-bool-fields", func(t *testing.T) {
		checkStandalone(t, "flat_struct_bool.aev", "true 3 false 7\nfalse 7 true 3\ntrue false 7 3\n")
	})
	t.Run("struct-narrow-fields", func(t *testing.T) {
		checkStandalone(t, "flat_struct_narrow.aev", "-1 4294967295 20\n-2 0 -2\n")
	})
	t.Run("struct-copy", func(t *testing.T) {
		checkStandalone(t, "flat_struct_copy.aev", "7 3\n3 7 7 7\n3 7\n")
	})
	t.Run("flat-i64-structs", func(t *testing.T) {
		checkStandalone(t, "flat_i64_structs.aev", "10\n20\n10 3 5\n")
	})
	t.Run("fixed-array-length", func(t *testing.T) {
		checkStandalone(t, "fixed_array_len.aev", "3 3 2 3\n10\n")
	})
	t.Run("fixed-array-compound", func(t *testing.T) {
		checkStandalone(t, "fixed_array_compound.aev", "8 7\n12 7\n")
	})
	t.Run("fixed-array-copy", func(t *testing.T) {
		checkStandalone(t, "fixed_array_copy.aev", "99 3\n8 99\n8 5\n99 8 5\n")
	})
	t.Run("fixed-i64-arrays", func(t *testing.T) {
		checkStandalone(t, "fixed_i64_arrays.aev", "8 7\n18\n17\n")
	})
	t.Run("fixed-width-u32-calls", func(t *testing.T) {
		checkStandalone(t, "fixed_width_u32_calls.aev", "4294967294 -6442450932 4294967295 2147483647\n")
	})
	t.Run("fixed-width-u32-divrem", func(t *testing.T) {
		// Aevix 0.13 drops unsigned type metadata when printing a remainder.
		// Record that reference bug explicitly: the underlying u32 value is not negative.
		checkStandaloneAgainst(t, "fixed_width_u32_divrem.aev",
			"2147483647 1 4294967295\n1 2147483647 0 2147483648\n2147483647\n",
			"2147483647 1 4294967295\n1 2147483647 0 -2147483648\n2147483647\n")
	})
	t.Run("fixed-width-u32-locals", func(t *testing.T) {
		checkStandalone(t, "fixed_width_u32_locals.aev", "4294967295 true\n0\n4294967294 4294967294\n9 0\n")
	})
	t.Run("fixed-width-u32", func(t *testing.T) {
		checkStandalone(t, "fixed_width_u32.aev", "0 2147483648 4294967295\n0 4294967295\n4294967295\n")
	})
	t.Run("fixed-width-i32-calls", func(t *testing.T) {
		checkStandalone(t, "fixed_width_i32_calls.aev", "-2147483643 -2147483633 2147483647\n")
	})
	t.Run("fixed-width-i32-divrem", func(t *testing.T) {
		checkStandalone(t, "fixed_width_i32_divrem.aev", "-8 1 -8 -1\n-1073741824 0\n-8\n")
	})
	t.Run("fixed-width-i32-locals", func(t *testing.T) {
		checkStandalone(t, "fixed_width_i32_locals.aev", "-2147483648 true\n2147483647\n-2\n12 0\n")
	})
	t.Run("fixed-width-i32", func(t *testing.T) {
		checkStandalone(t, "fixed_width_i32.aev", "2147483647 -2147483648 0\n-2147483648 2147483647\n-1\n")
	})
	t.Run("i64", func(t *testing.T) { checkStandalone(t, "standalone_report.aev", "20 210 -210\n0\n") })
	t.Run("text-and-bool", func(t *testing.T) {
		checkStandalone(t, "standalone_labels.aev", "report 100%: 20 ready true\nquote \"ok\"\tutf8: \u041f\u0440\u0438\u0432\u0435\u0442 \u4e8c false \nescape\nline false report 100%:\n")
	})

	t.Run("string-variables", func(t *testing.T) {
		checkStandalone(t, "standalone_strings.aev", "ok 2 true false\n\u041f\u0440\u0438\u0432\u0435\u0442 \u4e8c% 17 true true\nok 2 true false\ntrue ok\n 0 false\n")
	})

	t.Run("concat", func(t *testing.T) {
		checkStandalone(t, "standalone_concat.aev", " \u4e8c% 4 true\n\u4e8c% \u4e8c%\u4e8c% 8 true\n\u4e8c%\u4e8c% \u4e8c%\u4e8c%\u4e8c% 12 true\ntrue true false\n>\u4e8c%\u4e8c%\u4e8c%<\n")
	})

	// Cumulative root-arena allocation is 64 * 1500 * 1501 / 2,
	// over the runtime's 64 MiB block size. Retain the first copy.
	t.Run("concat-arena-boundary", func(t *testing.T) {
		checkStandalone(t, "arena_concat_stress.aev", "96000 64 true true\n")
	})

	t.Run("epoch-cleanup", func(t *testing.T) {
		checkStandalone(t, "epoch_cleanup.aev", "rootok\n40012 root 1 0 3\n")
	})

	t.Run("epoch-strings", func(t *testing.T) {
		checkStandalone(t, "epoch_strings.aev", "before!\u4e8c\nbefore! before!?\nstatic after\n")
	})

	t.Run("defer", func(t *testing.T) {
		checkStandalone(t, "defer_cleanup.aev", "0\n1\n9\n1\n2\n3\n1\n0\n0\n11\n12\n11\n10\n9\n")
	})
}

func checkStandalone(t *testing.T, example, expected string) {
	t.Helper()
	checkStandaloneAgainst(t, example, expected, expected)
}

func checkStandaloneAgainst(t *testing.T, example, expected, expectedReference string) {
	t.Helper()
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	fe := filepath.Join(root, "backend", "build", "aevix-frontend")
	se := filepath.Join(root, "backend", "build", "aevix-sema")
	d := t.TempDir()
	write := func(name string, b []byte) string {
		t.Helper()
		p := filepath.Join(d, name)
		if err := os.WriteFile(p, b, 0600); err != nil {
			t.Fatal(err)
		}
		return p
	}
	src, err := os.ReadFile(filepath.Join("../../examples", example))
	if err != nil {
		t.Fatal(err)
	}
	file := write("report.aev", src)
	var out bytes.Buffer
	if err := run(fe, se, "", file, &out); err != nil {
		t.Fatal(err)
	}
	write("report.s", out.Bytes())
	call := func(exe string, args ...string) []byte {
		t.Helper()
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		cmd := exec.CommandContext(ctx, exe, args...)
		cmd.Dir = d
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		b, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s %v: %v\n%s", exe, args, err, stderr.Bytes())
		}
		return b
	}
	call("xcrun", "clang", "-arch", "arm64", "-Wl,-dead_strip", "report.s", filepath.Join(root, "backend", "build", "runtime.o"), "-lm", "-o", "report")
	got := call(filepath.Join(d, "report"))
	want := call(filepath.Join(root, "aevix"), "run", file)
	if string(got) != expected || string(want) != expectedReference {
		t.Fatalf("Forge %q; LLVM %q", got, want)
	}
}

func TestEpochStringEscape(t *testing.T) {
	root := os.Getenv("FORGE_AEVIX_REFERENCE")
	if root == "" || runtime.GOOS != "darwin" || runtime.GOARCH != "arm64" {
		t.Skip("requires Darwin ARM64 and built Aevix reference")
	}
	fe := filepath.Join(root, "backend", "build", "aevix-frontend")
	se := filepath.Join(root, "backend", "build", "aevix-sema")
	d := t.TempDir()
	file := filepath.Join(d, "escape.aev")
	source := `let outer: string = "base";
epoch {
    let inner: string = outer + " transient";
    outer = inner;
}
print outer;
`
	if err := os.WriteFile(file, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}
	var asm bytes.Buffer
	err := run(fe, se, "", file, &asm)
	if err == nil || asm.Len() != 0 {
		t.Fatalf("epoch escape produced output: %v %q", err, asm.String())
	}
	if !strings.Contains(err.Error(), "outlive its owner") && !strings.Contains(err.Error(), "native sema") {
		t.Fatalf("unexpected failure: %v", err)
	}
}
