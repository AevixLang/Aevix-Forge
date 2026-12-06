# GCC

AOT: GENERIC → GIMPLE/SSA → RTL. Отделяет преобразования значений и циклов от машинных решений.

## Инвентарь

- GIMPLE: CCP, copy/range/forward propagation, FRE/PRE, SRA, alias-based DSE и упрощение CFG.
- Циклы: канонизация, LICM, IVOPTs, loop/SLP SIMD, развертка и опциональный Graphite; выбор зависит от целей и профиля.
- IPA: распространение констант, клонирование, анализ эффектов, девиртуализация, объединение одинаковых функций; LTO может разбивать работу на части.
- RTL: combine, CSE/GCSE, if-conversion, scheduling, IRA/LRA, peephole и target reorganization.
- Для аудита конкретной сборки фиксировать `gcc -Q --help=optimizers -O2`, target, `-fopt-info` и `-ftime-report`.

## Что это значит для Forge

Принять границу среднего IR и низкого IR. PRE, сложная оптимизация циклов и IPA-клонирование остаются за пределами первого бэкенда.

## Первоисточники

- [Параметры оптимизации](https://gcc.gnu.org/onlinedocs/gcc/Optimize-Options.html)
- [GIMPLE/SSA passes](https://gcc.gnu.org/onlinedocs/gccint/Tree-SSA-passes.html)
- [RTL passes](https://gcc.gnu.org/onlinedocs/gccint/RTL-passes.html)
