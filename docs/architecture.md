# Architecture

**English** · [Русский](ru/architecture.md) · [Documentation](README.md)

```text
.aev files → Aevix frontend → checked AST → Forge IR → native assembly
                                                                       ↓
                                            Mach-O / ELF ← system linker
```

1. **Frontend and semantic analysis.** `forge-aevix` invokes the matching native Aevix tools. Local imports and explicit standard-library or workspace paths are resolved before lowering. Forge does not parse a separate dialect of Aevix.
2. **Lowering.** Forge translates the supported checked AST to typed values, local storage, blocks, and explicit control flow. Operations such as bounds checks and checked division retain their error behavior. Unsupported forms are rejected instead of silently translated.
3. **Verification and code generation.** The verifier checks operands, control-flow edges, and layout constraints before the target emitter writes ARM64 or x86-64 assembly. The generated instructions need not resemble LLVM's output; the program's observable behavior is what matters.
4. **Linking.** The system toolchain links the program and the matching runtime where required. Forge checks the resulting Mach-O or ELF before replacing an existing executable.

`cmd/forge-aevix` is the source driver. `cmd/forge` is a separate driver for the standalone IR demos. `internal/forge` contains shared lowering and verification alongside the platform emitters. See the [checked bridge](aevix-bridge.md) and [IR specification](forge-ir-v1.md) for lower-level details.
