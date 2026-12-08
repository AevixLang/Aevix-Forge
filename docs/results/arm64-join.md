# Aevix Join on macOS ARM64

The unchanged Aevix Join has 22 black-box checks against LLVM and an independent
oracle on ARM64 macOS and offline Linux x86-64. The cases include stdin, flags,
an 8192-entry lookup, errors preserving the previous output, and 12,500 joins.

The benchmark used Apple M5, Apple clang 21, 100,000 input rows and 2048 lookup entries.
Eleven randomized paired rounds per seed, excluding warmup, object cache disabled.
Every timed execution is checked against an independently generated output file.

Forge `dec0bd69861f1e19567b69cb8e17d5d8056fc2b1`; Aevix `11fdf8bc70375bd9c9ad71bba933ccdffecde2b2`. Seeds 91733 and 61301.
Expected output SHA-256: `c027517c9dd3e50894902797fa30719326dda6f1beaad9cc95bcf5250296b3d1`.

| Compiler | Build wall, ms | Execution wall, ms |
| --- | ---: | ---: |
| forge | 134.33 / 128.08 | 50.81 / 48.62 |
| llvm | 176.67 / 173.25 | 39.82 / 43.29 |

Paired comparisons: Forge used 26–27% less build time and 16–28% more execution
time. This is only this workload; Linux was not used for performance timing.

Repeat with `benchmarks/check_join.py FORGE_BIN LLVM_BIN` and
`benchmarks/compare_ledger.py --program join --matrix default` plus the pinned
driver, source/reference paths, and seeds above.
