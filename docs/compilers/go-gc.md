# Go gc

AOT для Go: берет знания языка из frontend и переносит в generic, затем machine-specific SSA.

## Инвентарь

- Escape analysis, ограниченный inlining и девиртуализация идут до низкоуровневой генерации.
- Реальные SSA passes: CSE, SCCP, DCE, DSE, nil-check elimination, prove и анализ индукции для проверок границ. Диагностический `check bce` не сам проход оптимизации.
- Переписывания разделены на generic и ARM64; дальше scheduling, register allocation и фазы, характерные для ABI Go.
- Stack growth, указатели GC, write barriers и runtime Go нельзя переносить как готовые предположения Aevix.

## Что это значит для Forge

Принять явные доказательства для диапазонов и разделение машинных правил. Для Aevix сохранять точный порядок ловушек и cleanup.

## Первоисточники

- [Обзор gc](https://go.dev/src/cmd/compile/README)
- [Реальный список SSA passes](https://go.dev/src/cmd/compile/internal/ssa/compile.go)
- [ARM64 rewrite rules](https://go.dev/src/cmd/compile/internal/ssa/_gen/ARM64.rules)
