# TSV summary pilot

This standalone program totals integer prices (in cents) times quantities
from a two-column TSV file with no header. It prints a single space-separated
row count and total. Both fields must be ASCII decimal digits representing
values from 0 to 1,000,000. The program accepts at most 1,000,000 rows of
64 bytes each. LF, CRLF and an unterminated last row are accepted. Empty
input produces `0 0`; blank rows and malformed rows are rejected. On error
it exits with status 2 and does not print a partial report.

The pilot deliberately does not require the JSON configuration or package
dependencies of the separate Aevix Report application.

Run the paired native comparison from the Forge repository root with a built
Aevix checkout that includes the C++ frontend, sema and runtime:

```sh
python3 benchmarks/compare_tsv.py --reference /path/to/Aevix
```

The script generates synthetic input and checks both executable outputs
against an independent Python total. It reports end-to-end tool invocations with the object cache disabled separately from warm file execution rounds. The pinned checkout
and toolchain must be recorded with any results.

To isolate the two register-placement optimizations, run:

```sh
python3 -B benchmarks/compare_opt_matrix.py --reference /path/to/Aevix
```

The matrix measures all four combinations, with invalid input checked before
timing. Other optimizations remain at their defaults. An assembly hash shows
whether a switch actually changed this program. The interaction in each
round is `both - cells - temps + neither` in milliseconds; a negative
value means the combination saves more time than predicted by adding the
individual effects. Small values near the sample spread are inconclusive.
