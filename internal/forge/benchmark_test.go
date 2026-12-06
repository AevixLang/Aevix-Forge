package forge

import (
	"fmt"
	"io"
	"strings"
	"testing"
)

// benchmarkScalarInput produces a bounded chain with a stable mix of
// constant operands and live arithmetic. It is not a runtime benchmark.
func benchmarkScalarInput(n int) string {
	var src strings.Builder
	fmt.Fprintln(&src, "forge-ir 0\nargs 1\n%0 = arg 0\n%1 = const 3")
	for i := 2; i < n; i++ {
		if i%3 == 0 {
			fmt.Fprintf(&src, "%%%d = mul %%%d %%1\n", i, i-1)
		} else {
			fmt.Fprintf(&src, "%%%d = add %%%d %%1\n", i, i-1)
		}
	}
	fmt.Fprintf(&src, "ret %%%d\n", n-1)
	return src.String()
}

func BenchmarkScalarPipeline(b *testing.B) {
	for _, n := range []int{16, 64, 256} {
		input := benchmarkScalarInput(n)
		program, err := Parse(strings.NewReader(input))
		if err != nil {
			b.Fatal(err)
		}
		b.Run(fmt.Sprintf("n=%d", n), func(b *testing.B) {
			b.Run("parse", func(b *testing.B) {
				b.ReportAllocs()
				b.SetBytes(int64(len(input)))
				for b.Loop() {
					if _, err := Parse(strings.NewReader(input)); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run("optimize", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if _, err := Optimize(program); err != nil {
						b.Fatal(err)
					}
				}
			})
			b.Run("emit", func(b *testing.B) {
				b.ReportAllocs()
				for b.Loop() {
					if err := EmitDarwinARM64(io.Discard, program); err != nil {
						b.Fatal(err)
					}
				}
			})
		})
	}
}
