# Native scalar calls in Forge

The experimental driver can compile an Aevix program that explicitly uses
trusted local C objects or self-contained static libraries. Build the archive
with the matching platform C compiler first. The ordinary Aevix compiler
remains the default for Aevix users.

    forge-aevix -program -frontend /path/to/aevix-frontend \
      -sema /path/to/aevix-sema -native-manifest /absolute/project/aevix.toml \
      -o /absolute/project/program /absolute/project/main.aev

The manifest uses a single-line quoted list of relative `.o` or `.a` files
in `[build].link_files`, plus `[native]` signatures such as
`calibrate_adc = "i32(i32, i32, i32)"`. Files and signatures are explicitly
selected, not discovered implicitly. Forge snapshots trusted link inputs
from the project before linking; it rejects symlinks, directory escapes,
fake and thin archives. A failed link preserves the previous executable.

The verified subset is at most six arguments of `i32/u32/i64/u64/f32/f64`, with one
of those return types or `void`. No pointer, callback, variadic C call,
or C struct ABI is supported through this path. The current native targets
are macOS ARM64 and Linux x86-64 on their own execution environments.
The Aevix toolchain's front end and semantic checker are required.

The unchanged Aevix Calibration produced the same seven outputs as the
pinned Aevix/LLVM toolchain and a fixed-point integer oracle on both targets.
The independent `benchmarks/native-integer-boundary` fixture checks a
signed negative result, maximal unsigned returns, void state changes,
all six System V integer registers, and preservation on a bad archive.

The `benchmarks/native-floating-boundary` fixture checks mixed argument
register order, both float return widths, negative zero and signed returns.
