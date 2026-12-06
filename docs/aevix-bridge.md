# Experimental Aevix to Forge bridge

`forge-aevix -frontend /…/aevix-frontend -sema /…/aevix-sema -function choose examples/choose.aev`
runs the existing native parser and semantic checker on an isolated source
snapshot, then emits Darwin ARM64 assembly from Forge. Pass the matching tool
pair from an Aevix 0.13.0 toolchain. The existing stable Aevix CLI is not changed.

The accepted module is exactly one function, 0 to 8 distinct by-value
`i64` parameters and an `i64` return. A function may return an expression or
use one explicit `if/else` with a return in each arm. Operators are parameter
references, wrapping add/sub/mul and signed less-than or equality for the
condition. Output exports the C-ABI symbol `aevix_forge_entry`. The prototype
does not invoke LLVM IR, opt or llc on the Forge path; it still depends on
Aevix's native frontend/sema and Xcode assembly/linking. The bridge rejects
unsupported constructs, producing no assembly; no partial compilation.

Next integration boundary: exchange a versioned typed IR preserving access
widths, source locations, arithmetic/trap policy, effect ordering and
epoch/defer cleanup. Add calls and ABI, typed memory, globals and relocation,
float and aggregates, then Linux x86-64. Passing scalar examples or bounded
CFG does not authorize default replacement: validate the entire Aevix native,
stdlib, Family and release suites on both targets and compare all entry points
from actual source with LLVM as an independent baseline. See the
[performance gate](benchmark-protocol.md).

## Differential check

```sh
FORGE_AEVIX_REFERENCE=/absolute/path/to/built/aevix go test -count=1 -v ./cmd/forge-aevix
```

The test builds the Forge assembly, runs 64 inputs (including both arms
and signed values), compares stdout with the same function on the existing
Aevix/LLVM path, and checks that unsupported or invalid inputs emit nothing.
The reference checkout is never modified. The test only runs on macOS ARM64
with an explicit reference checkout and the matching LLVM and Xcode tools.
