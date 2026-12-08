# Исследование компиляторов и архитектура Forge

Срез первоисточников на 6 декабря 2026 года. Покрываем ведущие универсальные AOT, компактные нативные бэкенды, компиляторы уровня языка, JIT и смежные подходы. Не выдаём изученные семьи за буквальный список каждого закрытого или экспериментального прохода; LLVM-производные не считаем заново.

- [Каталог семейств оптимизаций](optimization-catalog.md)
- [Выбранное для Forge и собственные идеи](forge-decisions.md)
- [Протокол измерения скорости сборки и качества кода](benchmark-protocol.md)

## Обзоры по системам

- [LLVM / Clang](compilers/llvm.md)
- [GCC](compilers/gcc.md)
- [Microsoft MSVC](compilers/msvc.md)
- [Cranelift](compilers/cranelift.md)
- [QBE](compilers/qbe.md)
- [Go gc](compilers/go-gc.md)
- [TinyCC](compilers/tinycc.md)
- [CompCert](compilers/compcert.md)
- [Rustc MIR](compilers/rustc.md)
- [Swift SIL](compilers/swift.md)
- [MLIR и BOLT](compilers/mlir-bolt.md)
- [OpenJDK HotSpot C1/C2](compilers/hotspot.md)
- [V8 Sparkplug / Maglev / Turboshaft](compilers/v8.md)
- [Graal](compilers/graal.md)
- [.NET RyuJIT](compilers/ryujit.md)
- [Intel oneAPI и AMD AOCC](compilers/vendor-llvm.md)

**Техника в обзоре ≠ решение её внедрить.** Спорные или дорогие проходы попадают в отдельный эксперимент. Пользовательские критерии остаются прежними: правильно компилировать реальные программы и доказывать качество отдельно от скорости компиляции.

[Forge IR v1 control-flow specification](docs/forge-ir-v1.md).

[Experimental checked Aevix bridge](aevix-bridge.md).

[Catalog correctness and Apple M5 measurements](results/arm64-catalog.md).
