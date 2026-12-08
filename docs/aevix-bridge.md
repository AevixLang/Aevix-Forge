# Experimental Aevix to Forge bridge

`forge-aevix -frontend /…/aevix-frontend -sema /…/aevix-sema -function choose examples/choose.aev`
runs the existing native parser and semantic checker on an isolated source
snapshot, then emits Darwin ARM64 assembly from Forge. Pass the matching tool
pair from an Aevix 0.13.0 toolchain. The existing stable Aevix CLI is not changed.

The accepted module is 1 to 128 functions (including the top-level program entry), each with at most 8 parameters. Checked modules support up to 256 blocks and 2048 lowered values per function, with at most 256 IDs per block. The published text IR v1 limits are unchanged.
The externally exposed function keeps the existing by-value `i64` ABI. Functions may contain explicit `i64` locals, assignments (`=`, `+=`, `-=`,
`*=`), `if/else`, `while` and numeric `for` with an explicit condition,
`break`, `continue` and `return`. Branches and loops pass visible bindings as
block parameters; initializer bindings exit scope after a `for`. The bridge
accepts small nonnegative integer literals in direct i64 destinations, not
general implicit-width literal expressions. No shadowing and at most eight
visible scalar bindings in this prototype. Expressions support references,
wrapping add/sub/mul over i64 values, signed comparisons, bool literals,
and short-circuit `&&`, `||`, `!` in conditions and local `bool`
initialization and reassignment. Bool storage is private; bool argument and
result ABI is not supported. Also supported are
direct calls (including recursion). Internal functions can take `ref i64`.
Modules with refs use zeroed private frame cells for ordinary variables;
callee borrows can only designate a local cell or an incoming ref. No ref
can become a word, be returned, or be stored. Passing the same cell to two
ref parameters of one call is rejected, matching Aevix. Entry arguments remain by value.
Function declarations only: no globals, imports, foreign or indirect calls.
Output exports the C-ABI symbol `aevix_forge_entry`. The prototype
does not invoke LLVM IR, opt or llc on the Forge path; it still depends on
Aevix's native frontend/sema and Xcode assembly/linking. The bridge rejects
unsupported constructs, producing no assembly; no partial compilation.

Next integration boundary: exchange a versioned typed IR preserving access
widths, source locations, arithmetic/trap policy, effect ordering and
epoch/defer cleanup. Add wider and aggregate call ABI, typed memory, globals and relocation,
float and aggregates, then Linux x86-64. Passing scalar examples or bounded
CFG does not authorize default replacement: validate the entire Aevix native,
stdlib, Family and release suites on both targets and compare all entry points
from actual source with LLVM as an independent baseline. See the
[performance gate](benchmark-protocol.md).

## Differential check

```sh
FORGE_AEVIX_REFERENCE=/absolute/path/to/built/aevix go test -count=1 -v ./cmd/forge-aevix
```

The test builds the Forge assembly, runs seven sets of 64 inputs (including both arms,
signed values, recursion, loop state, skips, early exits and forwarded references and self-mutation in a compound assignment, short-circuit effects and skipped zero division), compares stdout with the same function on the existing
Aevix/LLVM path, and checks that unsupported or invalid inputs emit nothing.
The eight-register scalar call path is verified separately against C. See the
[Apple ARM64 ABI](https://developer.apple.com/documentation/xcode/writing-arm64-code-for-apple-platforms)
and [AAPCS64](https://github.com/ARM-software/abi-aa/blob/main/aapcs64/aapcs64.rst).
The reference checkout is never modified. The test only runs on macOS ARM64
with an explicit reference checkout and the matching LLVM and Xcode tools.

Signed i64 division and remainder (including assignments) require linking the
Aevix `runtime.o` for arithmetic traps. Forge checks zero divisors and
`MIN/-1` before using ARM64 division; the runtime preserves Aevix diagnostics
and exit codes. The differential test compares successful output and exact
stderr/exit status on both invalid cases. The default Aevix backend is unchanged.

Explicit expressions such as
`to_i64(to_i32(a) + to_i32(b))` use the signed 32-bit lane in Forge.
Each conversion from a supported i64 expression checks its signed range
and traps on overflow, with the same diagnostic as Aevix. The resulting
i32 add/subtract/multiply wraps at 32 bits and widening sign-extends;
Forge must not perform these as unbounded i64 arithmetic. Typed `i32` locals also support scoped storage, direct small nonnegative
literals, assignments, `+=`, `-=`, `*=`, `/=`, signed same-type comparisons,
loop conditions and printing. Use `to_i64(local)` to widen. This is not
general i32 support: mixed-width arithmetic, exported i32 parameters and
results, and `ref i32` are not yet accepted. Internal calls support by-value
i32 arguments and results with sign-extended word boundaries. For same-width division
and remainder, zero divisors and `MIN_I32 / -1` (or remainder) use the
same arithmetic diagnostics as Aevix. Link the matching Aevix runtime
for conversion and arithmetic traps.

Explicit expressions such as
`to_i64(to_u32(a) - to_u32(b))` use the unsigned 32-bit lane.
Conversion from a supported i64 expression checks 0 through 4,294,967,295,
then u32 add/subtract/multiply wraps and widening zero-extends.
Scoped u32 locals support unsigned literals, assignments, `+=`, `-=`,
`*=`, `/=`, same-width comparison, loop conditions and printing. Unsigned
32-bit division and remainder diagnose zero divisors. In Aevix 0.13,
LLVM loses unsigned result type information for a `%` expression, so
printing a high-bit remainder directly can produce a negative number,
and assigning a remainder to a `u32` local can fail code generation.
Forge preserves the unsigned result. Private by-value
u32 parameters and results use zero-extended word boundaries. Exported
u32 signatures and `ref u32` are not supported.

Explicit `u64` locals support the entire unsigned literal range, assignment,
wrapping addition/subtraction/multiplication, checked division, unsigned
comparisons and decimal printing. Compound assignments support the same
arithmetic. Values must not mix with signed or narrower types. Remainder
(the reference backend rejects assignment of a `u64` remainder), casts,
arrays, and references are outside this subset. Private direct calls accept
and return by-value `u64` without changing the 64 bits, including nested
calls and calls in imported modules. `defer` capture of `u64` and exported
`u64` signatures are not supported.

In standalone programs, `argc()` returns the number of CLI arguments
excluding the executable name as an `i32`. It can also be called from
private functions. The program entry can read `arg(i32)` as an arena-owned
string, with zero-based indexing and an empty string on out-of-range access.
String bytes are preserved and copies obey the current epoch lifetime.
Text values in private functions and `std:args` are not yet supported.

Program entry supports `file_open`, `file_next`, `file_status` and
`file_close` using Aevix's native stream runtime. `file_next` returns an
arena-owned line with LF/CRLF removed. Status distinguishes a successful
blank line from EOF, failed reads and lines beyond the supplied limit.
File status and close also work in private program functions with a scalar
handle. File output and deferred file close are not supported.
`stderr_line` writes a newline-terminated diagnostic using the same runtime;
`exit(i32)` ends the program with that status without returning or falling
through to later statements. String `len` yields a byte count and
`byte_at` returns an unsigned byte as `i32`, or `-1` outside the string.
Explicit `i32` expressions accept signed literal indexes and unary
negation. `i64` likewise supports its full negative literal range and
unary negation of explicit signed values. Negating the minimum of either
signed width wraps to itself, as in Aevix.

Explicit fixed `i64[N]` local arrays support full literals, signed i32
or default integer indexes, element reads and assignments `=`, `+=`,
`-=`, `*=`, and checked `/=`.
Each function can reserve up to 64 array elements. Index checks run before
the right-hand side of indexed assignment and preserve Aevix's bounds
diagnostic and exit status. Whole-array initialization and assignment
copy by value between equally sized locals. Assigning a full array literal
evaluates all elements before replacing the destination. Other element
types, slices, nested arrays, parameters and references are not supported.
For a named local fixed array, `len(a)` is a compile-time signed i32 value.

A root-scope or direct epoch local `new T[n]` for i64, i32 or u32 accepts a positive integer literal or a runtime i32/u32/i64 count,
checks the full count against the arena byte limit, and zeroes the allocation.
An invalid literal is rejected at compile time. `len(a)` returns signed i32;
indexing and indexed assignments
accept checked i32 or u32 indexes, with the destination checked before RHS
effects. The pointer and length live in private frame slots. The verifier checks
that allocation precedes every access or call that borrows the slice. Root descriptors initialize once. An epoch-local
descriptor initializes once per activation and is invalidated on rollback;
a checked index cannot survive the descriptor's epoch. A root slice remains
valid after rollback. A second local name (`let b = a`) shares the
immutable descriptor and its mutable elements without copying.
A direct private call can borrow a named `i64[]`, `i32[]` or `u32[]`
parameter, including across local modules. The caller retains ownership;
mutations are visible through aliases, even when two parameters refer to
one slice. Each borrow consumes two of the eight private ARM64 argument
registers. Rebinding, returning, passing by `ref`, capture by `defer`, and
exposure through the C ABI are not supported.


Top-level flat structures with up to 16 `i64`, `i32`, `u32` or `bool` fields per
declaration support local positional or named construction and field
reads. Fields support plain assignment; 32-bit fields also support
compound arithmetic with the matching width and signedness. Named arguments follow field declaration order, like
the reference backend. Assigning a whole struct copies fields by value,
with no aliasing, and a replacement literal reads the old destination
until all of its values are evaluated. Parameters, references, nested
layouts and aggregate printing remain unsupported.
`examples/import_window` checks an imported record and helper with a
fixed-array traversal and an independent value copy.

Top-level enums support up to 16 distinct variants per type. Named
variants and local variables retain their nominal type; initialization
and reassignment accept matching enum values only. Program-level
printing uses variant names. Equality and inequality compare tags
within one type. Statement `match` supports distinct variants of one
enum, either exhaustive or with a default arm. Enum parameters, returns,
casts, and integer/range patterns remain outside the supported subset.
An enum `match` expression can initialize an explicitly typed `i64`, `i32`
or `u32` local. Only the selected expression evaluates. Use in other
expression positions or with other result types is not supported.

Explicit `f64` or `float` locals support IEEE 754 binary64
arithmetic `+`, `-`, `*`, `/`, unary negation and compound assignments
with matching operand types. All six comparisons are ordered, including
`!=`: comparing NaN with any value is false. Program-level printing uses
`%f`, preserving signed zero and the platform's NaN/infinity spelling.
Explicit `f32` locals support the same binary arithmetic, comparisons and
compound assignments at binary32 precision, widening only for printing.
A plain float literal can initialize a binary32 local, but float operands
in arithmetic and comparisons must have matching widths. No f32 unary
negation or floating remainder yet. Explicit `to_f32` and `to_f64`
can convert supported integers or floats, using the destination width
without double rounding. Explicit `to_i32` and `to_u32` from floating
inputs truncate toward zero before a range check. NaN, infinity, and
out-of-range truncations report the numeric conversion error.
Direct private calls may take and return `f32`/`f64` by value, including
across local modules. One argument uses one private register lane; the
bits travel in general registers, not the public C floating-point ABI.
Declared widths must match. Exported floating signatures, floating `ref`
parameters and capturing float parameters in `defer` are unsupported.

## Standalone scalar program

Run `forge-aevix -frontend /…/aevix-frontend -sema /…/aevix-sema -program examples/standalone_report.aev > report.s`,
then `xcrun clang -arch arm64 report.s -o report && ./report`. The bridge
generates `main` directly and macOS links it without a handwritten C
harness. Top-level scalar statements and `print` of the supported i64 and bool
expressions and string literals are available in this mode. Literal text is
UTF-8 data, never a format string. String locals in the entry may select or
copy literal-backed values at run time, with `==`, `!=`, `to_i64(len(s))`
(byte length) and `print`. Concatenation with `+` creates immutable bytes in the Aevix root arena,
using the existing runtime allocator. Inside an explicit epoch, concatenation uses that epoch's checkpoint.
Local string values carry a pointer and
length, never an escaping raw pointer; previous assigned values keep their
bytes. Dynamic print uses the exact byte length. Until the string ABI is modeled, strings cannot cross function boundaries.
String indexing and string `ref` remain unsupported. This is still not project mode:
imports, arbitrary print types, files, native link configuration and the
package toolchain are outside the subset. Link matching Aevix runtime.o for
checked division/remainder.

To link in one command on macOS ARM64:

```sh
forge-aevix -frontend /…/aevix-frontend -sema /…/aevix-sema \
  -program -o report examples/standalone_report.aev
./report
```

The driver links the `runtime.o` next to the resolved checker with Xcode,
verifies the resulting Mach-O and atomically installs it at the output path.
It rejects symlinks and unrelated non-executable outputs. A failed parse,
semantic check or link leaves the last executable intact. Omitting `-o`
still emits assembly for inspection. This does not enable Forge in the
regular Aevix CLI or add general project support.

## Local imports

`examples/import_report/main.aev` imports a module with an alias and a
transitive sibling module. The driver discovers imports from native
parse-only ASTs of the copied bytes, snapshots at most 24 local `.aev`
files under the entry's directory, then uses the existing Aevix resolver
and checker on the complete snapshot. The relative graph may contain
ordinary sibling paths, nested paths and `lib.aev` module directories.
It rejects missing modules, cycles, symlinks, parent or absolute paths,
and `std:` / package imports; it does not search the caller's environment
or project `lib/` fallback. This is a safe subset, not package support.

## Epoch cleanup

Forge can open nested `epoch` blocks and use the native Aevix checkpoints
on normal fall-through, scalar return, and loop transfers. It verifies
that active checkpoint stacks agree at CFG joins and rejects copies of
epoch-owned strings into longer-lived cells. Direct literal assignment
does not allocate in the epoch. Temporary string slots are reset on reentry.
The reference stress program crosses 5,000 loop iterations and checks nested
epoch cleanup on continue, break, return and normal exits. General epoch arrays and the string ABI are not part of this slice.

## Deferred calls

Internal void functions with by-value i64 parameters can be called or deferred.
Ordinary direct calls may ignore an i64 result.
The bridge captures arguments when the statement executes and invokes
calls in LIFO order when exiting their lexical block. It runs each
frame's deferred calls before restoring that frame's epoch. Continue,
break and return unwind only the frames they leave; a return expression
is calculated before cleanup. Deferred ref arguments and file_close,
along with bool and other parameter ABI types, remain unsupported.
