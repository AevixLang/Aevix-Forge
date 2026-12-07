# Forge IR v1: verified scalar control flow

Single scalar leaf function on Darwin ARM64 or Linux x86-64, word result,
0 to 8 word arguments. Entry
block 0 gets ABI arguments as parameters. Other blocks receive values via edges.
Names `%0`, `%1`, etc. restart in every block. Parameters come first, then
ordered definitions. A cross-block use must be written as an edge argument.

```text
forge-ir 1
block 0 2
%2 = slt %0 %1
br %2 1 %0 else 1 %1
block 1 1
ret %0
```

- Blocks numbered 0..N-1; explicit `ret %v`, `jmp target [args...]` or
  `br %condition yes [args...] else no [args...]`; branches have no implicit fall-through.
- Words are 64 bits. `const` takes a signed base-10 literal describing its bits;
  `add/sub/mul` wrap modulo 2^64. `eq`, `ult` and `slt` compare bit patterns,
  unsigned words and signed words respectively. Comparisons are typed as
  conditions, not passed as words or silently converted.
- Edge arguments are parallel assignments. For example, swapping two
  parameters across a loop edge must not overwrite an unread source.
- All blocks reachable from entry; entry cannot be targeted. The verifier
  checks reference order and types, targets, edge arity and termination syntax.
  It does not claim that every program terminates.
- Input ≤64 KiB, blocks ≤64, ≤256 instructions across blocks,
  ≤256 values per block including params. These are prototype bounds.
- `forge examples/countdown.fir` emits assembly; the existing v0 format remains
  supported. `--opt` is v0-only until CFG passes have independent coverage.

Use `forge --target linux-x86_64 examples/linux_flow.fir` to emit assembly
for a System V ELF function. The textual v1 format covers word arithmetic,
comparisons and CFG edges; privately called functions, typed memory,
runtime operations and Aevix cleanup are not features of this format.
See the README for the separate checked Aevix source bridge.
