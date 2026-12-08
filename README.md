# Aevix Forge

**English** · [Русский](README.ru.md)

Forge is an experimental native backend for the [Aevix programming language](https://github.com/AevixLang/Aevix). The goal is to compile existing Aevix programs without source changes on macOS ARM64 and Linux x86-64. Compatibility comes first; optimization comes after it.

Forge reuses Aevix's parser, semantic checker, and the matching runtime where needed. It lowers checked programs to its own verified intermediate representation, emits assembly, and uses the system toolchain to link Mach-O or ELF executables. It does not generate LLVM IR or run `opt` or `llc`. **LLVM remains the default backend in Aevix.**

## Start here

- [Build and run your first program](docs/getting-started.md), with commands for both platforms.
- [How Forge works](docs/architecture.md), including the source-to-executable pipeline.
- [What works today](docs/compatibility.md), with supported scenarios and known gaps.
- [Testing and contributing](docs/contributing.md), with verification commands and branch rules.
- [Documentation index](docs/README.md), including technical references and research notes.

The repository contains `cmd/` for CLI tools, `internal/forge/` for lowering, verification and code generation, [examples](examples/) for runnable programs, and [benchmarks](benchmarks/) for correctness and performance checks. The public development branch is `dev`. `main` is reserved for releases.
