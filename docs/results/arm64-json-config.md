# JSON Config on Apple ARM64

Forge builds the unmodified Aevix example, including its module and standard
library imports. This comparison is specific to that program and input. It
does not establish an overall advantage over LLVM or compare against C.

- Forge: `b320de24623314f4e4ca6f5e4af838f8a6e257b3`
- Aevix reference: `11fdf8bc70375bd9c9ad71bba933ccdffecde2b2`
  (Aevix 0.13.0 code); LLVM release mode with the Aevix object cache off.
- Apple M5, macOS 27.2.1 (26B131), ARM64, Apple clang 21.0.0
  (`clang-2100.4.1.1`).
- A generated 165,640-byte multiline configuration and the same data with an
  invalid trailing byte. Before timing, both executables agreed on stdout,
  stderr, and exit status. Builds include frontend, semantic checker, native
  code generation, assembly and link. Execution includes process startup.
- Two series of 11 paired rounds, independently shuffled within each pair.
  These values are separate backend medians, not medians of paired ratios.

| Seed | Scope | Forge wall (ms) | LLVM wall (ms) | Forge CPU (ms) | LLVM CPU (ms) |
| --- | --- | ---: | ---: | ---: | ---: |
| 48223 | Build | 223.67 | 265.74 | 263.69 | 306.48 |
| 31157 | Build | 244.45 | 309.84 | 283.36 | 336.18 |
| 48223 | Run, valid | 10.21 | 8.92 | 8.58 | 7.23 |
| 31157 | Run, valid | 17.07 | 16.08 | 14.09 | 13.13 |
| 48223 | Run, invalid | 10.36 | 9.91 | 8.57 | 8.02 |
| 31157 | Run, invalid | 16.39 | 14.92 | 13.74 | 12.54 |

The median build took 16–21% less wall time. The valid input took 6–14%
longer to run, and malformed input took 5–10% longer. CPU time confirms
that execution did more work in these runs. The large absolute runtime
difference between series is why both series are shown.

## Reproduce

Use a Forge executable built from the selected Forge commit and an Aevix
checkout built from the stated reference commit. Run on physical Darwin ARM64
with no concurrent builds. The script creates disposable inputs and outputs.

```sh
python3 benchmarks/compare_json_config.py \
  --forge /absolute/path/to/forge-aevix \
  --reference /absolute/path/to/Aevix \
  --ref-forge b320de24623314f4e4ca6f5e4af838f8a6e257b3 \
  --ref-aevix 11fdf8bc70375bd9c9ad71bba933ccdffecde2b2 \
  --seed 48223 --out /tmp/forge-json-config-first.json
```

Repeat with seed 31157 for the second series. Save timings and exact platform
and compiler versions when comparing newer changes.
