# ARM64: Report and Ledger byte optimizations

All runs used the checked-out Aevix 0.13.0 source, Apple M5, Apple clang 21,
and two independent 11-round shuffled samples (warmups excluded). Aevix
object caching was disabled. The generated input has 100,000 rows and
161 groups; independent expectations were checked for every invocation.
These are workload-specific measurements, not comparisons with C.

Unchanged Report also passed all 16 cases against LLVM and an independent
oracle [in the black-box harness](../../benchmarks/check_report.py) on
macOS ARM64 and offline Linux x86-64, including stdin, error preservation,
and a 12,500-row input. Ledger retained 18/18 after the byte-equality patch.

## Ledger: byte equality

Forge `d82026e63f47dfac7c1a3e7cd0e7f5b59f206b00`, Aevix `11fdf8bc70375bd9c9ad71bba933ccdffecde2b2`.
Seeds: 23167, 77321. Expected output SHA-256:
`25af566c3c4814824fdb89e79e86bdbb40f78f24150a18271fb717e277130c4d`.

| Setting | Build wall, ms | Execution wall, ms | Paired execution vs LLVM |
| --- | ---: | ---: | ---: |
| none | 87.18 / 81.61 | 50.64 / 52.76 | 1.395× / 1.491× |
| registers | 104.80 / 97.75 | 42.71 / 42.14 | 1.233× / 1.265× |
| bytes | 88.39 / 81.30 | 45.00 / 45.51 | 1.248× / 1.269× |
| both | 104.59 / 98.22 | 34.54 / 37.61 | 0.986× / 1.066× |
| llvm | 170.96 / 159.62 | 34.81 / 34.90 | 1.000× / 1.000× |

Reproduction: use `benchmarks/compare_ledger.py --program ledger --matrix byte-equality` with the
pinned Forge driver, reference/source paths, and seeds listed above.

## Ledger: byte equality × ordinal match

Forge `36126dc6288364c3ec9b7e3fb590cc321225d80f`, Aevix `11fdf8bc70375bd9c9ad71bba933ccdffecde2b2`.
Seeds: 49871, 15973. Expected output SHA-256:
`25af566c3c4814824fdb89e79e86bdbb40f78f24150a18271fb717e277130c4d`.

| Setting | Build wall, ms | Execution wall, ms | Paired execution vs LLVM |
| --- | ---: | ---: | ---: |
| neither | 97.77 / 97.91 | 43.30 / 42.11 | 1.241× / 1.201× |
| compare | 97.21 / 97.71 | 36.48 / 35.65 | 1.013× / 1.048× |
| ordinal | 97.26 / 96.46 | 41.40 / 45.35 | 1.190× / 1.278× |
| both | 97.11 / 96.35 | 33.37 / 35.71 | 0.964× / 1.021× |
| llvm | 160.72 / 161.70 | 34.63 / 33.57 | 1.000× / 1.000× |

Reproduction: use `benchmarks/compare_ledger.py --program ledger --matrix byte-match` with the
pinned Forge driver, reference/source paths, and seeds listed above.

## Report: byte equality × ordinal match

Forge `d6a8a418aae62c26228996f4e986c1e9cb0cc902`, Aevix `11fdf8bc70375bd9c9ad71bba933ccdffecde2b2`.
Seeds: 65877, 31231. Expected output SHA-256:
`15fea5bb5ddc1458d57435d8956cf2cbeb795f6040d5145317b79c75615a1dde`.

| Setting | Build wall, ms | Execution wall, ms | Paired execution vs LLVM |
| --- | ---: | ---: | ---: |
| neither | 220.47 / 223.99 | 36.13 / 35.19 | 1.243× / 1.289× |
| compare | 217.83 / 221.45 | 34.71 / 35.03 | 1.228× / 1.238× |
| ordinal | 218.06 / 221.05 | 34.92 / 35.20 | 1.215× / 1.238× |
| both | 219.06 / 218.90 | 36.08 / 35.32 | 1.247× / 1.261× |
| llvm | 268.11 / 267.71 | 28.31 / 27.71 | 1.000× / 1.000× |

Reproduction: use `benchmarks/compare_ledger.py --program report --matrix byte-match` with the
pinned Forge driver, reference/source paths, and seeds listed above.

## Report: experimental signed range inlining

Forge `4fafd91`, Aevix `11fdf8bc70375bd9c9ad71bba933ccdffecde2b2`. Seeds 60479 and 99341.
The same Report input, process-level samples and output checks were used.

| Setting | Build wall, ms | Execution wall, ms |
| --- | ---: | ---: |
| neither | 218.65 / 223.29 | 35.78 / 34.09 |
| byte-equality | 219.34 / 222.42 | 33.92 / 36.61 |
| ranges | 219.57 / 222.42 | 38.41 / 37.87 |
| both | 221.34 / 218.79 | 37.82 / 38.80 |
| llvm | 267.24 / 267.95 | 30.05 / 29.56 |

Enabling range inlining with byte equality already on made Report take
9–11% longer to run in the paired samples. It is not enabled by default;
`-experimental-bool-ranges` allows further controlled experiments.
