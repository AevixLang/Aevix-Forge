# Linux x86-64 floating-point subset

Standalone programs can combine local f32 and f64 values with scalar
arithmetic, ordered comparisons, conversions between the two widths,
and printing. SSE rounds each operation at the selected width. Narrow
outputs are promoted to double when passed to the SysV variadic printf.
Checked conversions support signed/unsigned integer inputs to float and
truncating, range-checked conversion from float to i32/u32. Private Aevix calls
use independent SysV integer and f32/f64 argument registers and return
f32/f64 in xmm0. Exported C floating signatures and floating arrays are
not enabled by this change.

Run the shipped examples local_f64, local_f32 and linux_float_edges with
the native Forge and pinned Aevix/LLVM toolchains and compare stdout,
stderr and status. Run linux_float_edges both without arguments and
with two arguments to exercise runtime NaN and finite results.

The sign of a NaN isn't specified by IEEE arithmetic. Forge preserves
the sign from runtime SSE arithmetic and uses a positive quiet NaN for
invalid arithmetic it folds from known non-NaN literals in one block.
LLVM can instead fold more expressions across branches and print a
different sign for NaN in those cases. NaN ordered comparisons and the
observable sign of zero are unchanged.
