# Compatibility

**English** · [Русский](ru/compatibility.md) · [Documentation](README.md)

Forge supports a tested subset of Aevix 0.13.0. It is not a drop-in replacement for LLVM yet.

| Area | Tested scope |
| --- | --- |
| Native targets | macOS ARM64 (Mach-O) and Linux x86-64 (ELF) |
| Language | Scalar arithmetic and conversions, branches, loops, local imports, fixed arrays and slices, selected struct shapes, and tested `epoch` and `defer` cases |
| Libraries | Selected string, stream, file and JSON operations; explicitly configured local packages; documented [C scalar calls](native-integer-calls.md) |
| Real programs | Tested scenarios from TSV, JSON Config, Catalog, Ledger, Report and Join; these do not cover every input or language feature |

## Known gaps

- Not all legal Aevix programs compile yet. In the small reference corpus, the fixed-array call/return form in `loops` and the floating-point struct case in `structs` still need work.
- Standard-library, package and Family coverage is incomplete. Native C calls accept the documented scalar signatures, not pointers, C structs, callbacks, or variadic functions.
- Forge remains an explicit opt-in driver. Passing a small corpus is not grounds for making it the default compiler.

A compatibility check uses unchanged sources on both backends and compares output bytes, error text and exit status under the same inputs. Compilation speed and runtime performance are separate checks; neither substitutes for correct results.
