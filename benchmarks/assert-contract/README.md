# Aevix assertion contract

Copy this directory into a scratch directory, copy
`examples/assert_cases.aev` there as `main.aev`, and run the test from
that scratch directory:

    sh run.sh /absolute/forge-aevix /absolute/aevix darwin-arm64 /absolute/aevix-tools

Use `linux-x86_64` with the Linux binaries and tools on Linux. The tool
directory must contain `aevix-frontend` and `aevix-sema`. Use a new
scratch directory for each run.

The compared cases check a mixed literal comparison at compile time,
the 64-bit condition 2^32 (which must not be truncated), the successful
short-circuit expression, and two runtime failures. On failure, earlier
stdout is preserved, stderr matches exactly, the status is 1, and
deferred calls do not execute.

Forge currently folds only boolean literals, signed i32 literals,
simple comparisons of signed i32 and/or f64 literals, and supported
negations; other purely literal arithmetic predicates are not yet
implemented. Dynamic conditions use the ordinary checked expression
lowering. This is not a claim of full constant evaluation parity.
