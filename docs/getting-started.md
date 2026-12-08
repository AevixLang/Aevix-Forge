# Getting started

**English** · [Русский](ru/getting-started.md) · [Documentation](README.md)

## Prerequisites

- Go 1.25 or newer.
- macOS on Apple Silicon with Xcode selected, or Linux x86-64 with `/usr/bin/cc`.
- Matching Aevix **0.13.0** frontend, semantic checker, and runtime. Use a built source checkout on macOS or the Linux distribution bundle in the example below. Forge is a separate driver, not a flag for `aevix build`.

Open a terminal at the root of this repository and run:

```sh
mkdir -p build
go build -o ./build/forge-aevix ./cmd/forge-aevix
```

## macOS ARM64

Set `AEVIX` to the absolute path of an already built Aevix source checkout.

```sh
AEVIX=/absolute/path/to/built/aevix
./build/forge-aevix -target darwin-arm64 -program \
  -frontend "$AEVIX/backend/build/aevix-frontend" \
  -sema "$AEVIX/backend/build/aevix-sema" \
  -o "$PWD/build/triangle" examples/linux_numeric_program.aev
./build/triangle
# 55 10
```

## Linux x86-64

Set `AEVIX` to the absolute path of the unpacked Aevix 0.13.0 Linux bundle.

```sh
AEVIX=/absolute/path/to/unpacked/linux/aevix
./build/forge-aevix -target linux-x86_64 -program \
  -frontend "$AEVIX/libexec/aevix/aevix-frontend" \
  -sema "$AEVIX/libexec/aevix/aevix-sema" \
  -o "$PWD/build/triangle" examples/linux_numeric_program.aev
./build/triangle
# 55 10
```

## Next steps

- Omit `-o` to write assembly to stdout instead of linking a binary. On a different host this can be used to inspect Linux assembly; it does not cross-link an executable.
- Use `-stdlib /absolute/path/to/stdlib` for supported standard-library imports. For locally pinned dependencies, use `-workspace /absolute/path/to/workspace`. Forge does not fetch packages.
- Use `-timings` for per-phase build timings on stderr. These are not timings of the generated program.
- If the driver cannot find a tool or runtime object, check the paths and use artifacts from the same Aevix build. If Forge reports an unsupported construct after semantic analysis succeeds, compare with the current LLVM backend and check [compatibility](compatibility.md).
