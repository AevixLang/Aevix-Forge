# .NET RyuJIT

JIT-бэкенд .NET с отдельными фазами снижения, SSA и регистрового распределения.

## Инвентарь

- Flow/liveness, SSA, value numbering/CSE/copy propagation, LICM, bounds-check removal и loop cloning.
- Lowering и linear-scan register allocation учитывают машинные ограничения.
- Guarded devirtualization использует тест типа и горячую прямую ветку, оставляя исходный вызов для необычных входов. Dynamic PGO влияет на выбор.
- OSR и dynamic PGO отделены от AOT-стратегии Forge; офлайн профили должны быть версионированы и привязаны к входной сборке.

## Что это значит для Forge

Принять ограниченный linear scan и явные guards с тяжёлой исходной веткой только после проверки эффектов. Выход при исчерпании бюджета — обычный корректный код.

## Первоисточники

- [RyuJIT pipeline](https://github.com/dotnet/runtime/blob/main/docs/design/coreclr/jit/ryujit-overview.md)
- [Guarded devirtualization](https://github.com/dotnet/runtime/blob/main/docs/design/coreclr/jit/GuardedDevirtualization.md)
- [Dynamic PGO](https://github.com/dotnet/runtime/blob/main/docs/design/features/DynamicPgo.md)
