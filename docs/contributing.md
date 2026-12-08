# Testing and contributing

**English** · [Русский](ru/contributing.md) · [Documentation](README.md)

From the repository root:

```sh
go test ./...
go vet ./...
```

Some integration tests are skipped if their matching Aevix toolchain is missing. On macOS ARM64, set `FORGE_AEVIX_REFERENCE` to a built Aevix 0.13.0 source checkout before running them:

```sh
FORGE_AEVIX_REFERENCE=/absolute/path/to/built/aevix go test -count=1 -v ./...
```

On Linux x86-64, build Forge as shown in the [quick start](getting-started.md), then run a native comparison against the same Aevix bundle. These scripts require Python 3.

```sh
python3 benchmarks/check_linux_tsv.py \
  --forge "$PWD/build/forge-aevix" --reference "$AEVIX"
python3 benchmarks/check_linux_aggregates.py \
  --forge "$PWD/build/forge-aevix" --reference "$AEVIX"
```

For a change, add a small case that fails without the fix and a boundary or negative case if relevant. Compare the same program and inputs against Aevix/LLVM. Report the exact target and note any skipped or emulated tests; emulation does not establish hardware performance.

Start one feature branch per change from `dev`. Keep commits focused and integrate with `git merge --ff-only` after checks pass. Use `main` only for verified releases. Update both language versions when changing a user-facing guide; every translated guide links back to its English counterpart at the top.
