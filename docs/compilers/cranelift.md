# Cranelift

Нативный бэкенд для JIT/AOT, для которого важна быстрая генерация. Хороший ориентир структуры, не гарантия превосходства по скорости.

## Инвентарь

- Типизированный CLIF с block parameters вместо отдельной phi-инструкции и верификатором перед бэкендом.
- Функционально локальная работа; ISLE описывает переписывания и lowering. Оптимизатор использует ограниченные формы e-graph-переписываний; не считать исторические GVN/LICM отдельными текущими фазами без сверки.
- Alias/проверки последней записи и memory forwarding; для Forge память сначала требует собственного контракта эффектов.
- regalloc2: backtracking, live ranges, spills, встроенный checker; сложнее исходной схемы allocation Forge.

## Что это значит для Forge

Принять block parameters и верификацию. Сначала прямые правила ARM64 и измеримый бюджет, e-graphs только отдельным экспериментом.

## Первоисточники

- [CLIF](https://github.com/bytecodealliance/wasmtime/blob/main/cranelift/docs/ir.md)
- [Оптимизатор](https://github.com/bytecodealliance/wasmtime/blob/main/cranelift/codegen/src/opts.rs)
- [E-graph RFC](https://github.com/bytecodealliance/rfcs/blob/main/accepted/cranelift-egraph.md)
- [regalloc2](https://github.com/bytecodealliance/regalloc2)
