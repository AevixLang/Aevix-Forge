# MLIR и BOLT

Это не альтернативные универсальные компиляторы. MLIR — инфраструктура IR/проходов, BOLT — оптимизация после линковки.

## Инвентарь

- MLIR: несколько уровней диалектов, canonicalization/CSE, ограниченные rewrite patterns и явное сохранение анализов.
- Affine loop tiling, unroll и vectorization используют сведения о зависимостях. Tile/fuse над тензорами выполняют до bufferization, когда больше структуры.
- BOLT использует профиль для расположения блоков и функций в готовом коде; отделяйте его от замеров O2 без PGO. Поддержку таргета подтверждать отдельно.

## Что это значит для Forge

Для Forge принять принцип «оптимизировать пока структура ещё видна». Тензорные диалекты и post-link optimization не входят в ближайший релиз.

## Первоисточники

- [MLIR pass management](https://mlir.llvm.org/docs/PassManagement/)
- [Affine и другие passes](https://mlir.llvm.org/docs/Passes/)
- [Bufferization](https://mlir.llvm.org/docs/Bufferization/)
- [BOLT](https://github.com/llvm/llvm-project/tree/main/bolt)
