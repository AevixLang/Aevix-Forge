# Aevix Ledger on Apple ARM64

The unmodified Aevix 0.13.0 streaming Ledger and its pinned local package were
compiled by Forge and by the Aevix/LLVM toolchain. All 18 cases from
[check_ledger.py](../../benchmarks/check_ledger.py) passed on Apple ARM64 and in
an Ubuntu x86-64 container; native programs agreed with independently produced
stdout/stderr/status, not just with each other. Cases include integer extrema,
512/513 groups, invalid rows without partial output, and 8192 streamed rows.

## Timings: 100,000 rows

Apple M5 (Mac17,3), Apple clang 21.0.0, local Forge
`c4d6c3fadb99949da19726e506038be3b3bffd99`, Aevix reference
`11fdf8bc70375bd9c9ad71bba933ccdffecde2b2`, Aevix release build with its
object cache disabled. The input contains 100,000 rows, 161 first-seen
categories, and 1,102,440 bytes. Independent output SHA-256:
`25af566c3c4814824fdb89e79e86bdbb40f78f24150a18271fb717e277130c4d`.

Two independently seeded 11-round samples with one warmup per setting.
Within each round run order is shuffled; output and exit are checked each
time. End-to-end builds include assembly/linking, execution includes process
startup. Whole-program wall medians in milliseconds:

| Configuration | Build 73181 | Build 41791 | Run 73181 | Run 41791 |
| --- | ---: | ---: | ---: | ---: |
| Forge neither register pass | 89.51 | 82.52 | 50.76 | 49.99 |
| Forge cell registers only | 88.79 | 82.29 | 48.49 | 49.00 |
| Forge block temporaries only | 92.75 | 87.34 | 44.23 | 45.66 |
| Forge both (default) | 102.68 | 98.30 | 42.77 | 42.78 |
| Aevix/LLVM | 172.44 | 161.32 | 34.00 | 33.21 |

Default Forge's paired median build time was 38–39% lower, and its paired
median runtime 23–27% higher than LLVM. Both passes together reduced the
paired wall runtime 14–16% relative to disabling both, but raised build time.
This is one real workload, not a result for all Aevix programs or for C.
No performance comparison is made on the emulated Linux runner.

To reproduce, build `./cmd/forge-aevix`, use the pinned Aevix checkout with a
native frontend, checker and CLI, and run the following for each seed:

```sh
python3 benchmarks/compare_ledger.py --driver "$FORGE" --reference "$AEVIX" \
  --source "$AEVIX/examples/ledger-stream" --forge-sha "$FORGE_SHA" \
  --llvm-sha "$AEVIX_SHA" --seed 73181 --out ledger-73181.json
```
