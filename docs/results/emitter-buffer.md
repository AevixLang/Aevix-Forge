# ARM64 emitter microbenchmark

Baseline: `32486d8`; candidate: buffered assembly emitter in this commit.
Machine: Apple M5, macOS ARM64; `go version go1.25.5 darwin/arm64`; GOMAXPROCS=1.
Seven paired trials, alternating execution order, 100 ms per sample. Medians:

| IR values | ns/op | B/op | Allocations/op |
|---:|---:|---:|---:|
| 16 | 13031 → 2010 | 4576 → 1536 | 21 → 1 |
| 64 | 62549 → 5939 | 18032 → 6144 | 138 → 1 |
| 256 | 277792 → 40883 | 90996 → 21760 | 719 → 1 |

[Raw trial data](emitter-buffer.tsv). Both CLI versions produced byte-identical
assembly for 30 deterministic inputs in plain and optimized modes. Native oracle
and Go tests passed. Reproduce each phase with the command in the
[benchmark protocol](../benchmark-protocol.md).

This measures emit + verify in-process, not the assembler, whole compiler, LLVM,
or speed of the resulting code. The resulting assembly did not change.
