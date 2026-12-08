# Catalog on Apple M5: correctness and speed

The unchanged Aevix 0.13 Catalog passed 17 black-box cases on macOS ARM64 and Linux x86-64.
Both backends produced the same stdout, stderr, status and index bytes. Independent expected
bytes covered Unicode, CRLF, missing final newline, 8,192 records in eight shuffled files,
and exact content preservation on duplicates, malformed input or exceeding the record limit.
The Linux run was local/emulated and was used for correctness only.

Performance on Apple M5 with Apple Clang 21.0.0, Forge `fece5d8`, Aevix `11fdf8b`:
two series of 11 randomized pairs per workload (seeds 27151 and 88113), one warmup, object
cache disabled, same process inputs and exact expected results checked before accepting samples.
Build timing includes both frontends, code generation, assembler/linker and process startup.
Runtime measurements start fresh processes against the same 8,192 rows (205,017 record bytes);
the import starts with no destination and excludes the independent output check and cleanup.
Search finds the last sorted key, and both search and statistics validate the whole index.
Medians below in milliseconds, Forge / Aevix LLVM:

| Workload | Wall, series 1 | Wall, series 2 | CPU, series 1 | CPU, series 2 |
| --- | ---: | ---: | ---: | ---: |
| Build | 106.41 / 97.84 | 100.95 / 89.71 | 125.39 / 124.57 | 130.00 / 122.59 |
| Import | 10.60 / 8.28 | 10.62 / 8.25 | 9.61 / 7.42 | 9.61 / 7.45 |
| Find | 5.70 / 5.25 | 5.70 / 5.49 | 4.68 / 4.30 | 4.83 / 4.46 |
| Stats | 5.69 / 5.40 | 6.08 / 5.35 | 4.74 / 4.47 | 5.13 / 4.40 |

Median paired wall ratios imply ~9–12% longer builds and ~25–27% longer imports
with Forge on this workload. The emitted binaries were 70,280 and 74,728 bytes
respectively. This is not a result about all workloads or compiler optimizations.

## Reproduce

Build the Forge driver at the same commit and build the pinned Aevix checkout
with both its native frontend and semantic checker. For a build from identical
sources, pass the path to the release checkout's `examples/aevix-catalog` as
SOURCE (its `table-format` dependency must still be a sibling).

    python3 benchmarks/check_catalog.py /path/to/forge-catalog /path/to/llvm-catalog
    python3 benchmarks/compare_catalog.py --driver /path/to/forge-aevix \
      --source "$SOURCE" --reference "$AEVIX" --forge-sha fece5d8 \
      --release-sha 11fdf8b --seed 27151 --out /tmp/forge-catalog-27151.json

Repeat with seed 88113 for a second series. Run competitors sequentially on
the same physical machine and avoid concurrent test load.
