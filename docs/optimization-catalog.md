# Каталог оптимизаций

Это каталог **семейств**, а не обещание перечислить каждый внутренний rewrite всех версий. Конкретный проход и флаги зависят от релиза, семантики, таргета и профиля. Идентификаторы ниже стабильны для обсуждений Forge. Выбор записан отдельно в [решениях](forge-decisions.md). Конкретные первоисточники приведены в [обзорах](README.md).

| ID и семейство | Техники | Когда легально и что может стоить дорого |
|---|---|---|
| S1 Скалярные правила | Constant folding, algebraic simplification, bit/range facts, SCCP, copy/forward propagation, reassociation, strength reduction | Нужен контракт переполнения, сдвигов, NaN, signed zero, ловушек. SCCP совмещает константы и достижимость, простой folding этого не делает. |
| S2 Общие вычисления | Local CSE, GVN, PRE, redundant load elimination, code motion | Нельзя смешивать инструкции с разными эффектами. PRE вставляет вычисления, может растягивать live ranges и давать лишние spills. |
| S3 Удаление | DCE, ADCE, DSE, dead args/functions, linker GC, identical code folding | DCE удаляет бесполезные значения, DSE — не наблюдаемые записи, linker GC работает на другом уровне. Волатильность, trap, cleanup и идентичность адресов могут запретить преобразование. |
| C1 CFG | SimplifyCFG, block merging, unreachable elimination, jump threading, if-conversion, tail duplication | Предсказуемая ветка может быть дешевле предиката; дублирование увеличивает код. При преобразовании сохранять порядок проверок. |
| M1 Память | Alias/effects analysis, MemorySSA, load forwarding, mem2reg/SROA, scalar replacement, store combining, stack-slot reuse | Требуются границы эффектов, алиасы, ABI, alignment, escape и lifetime. Call/volatile/atomic не считать обычным чтением. |
| M2 Lifetime | Escape analysis, region promotion, stack promotion, partial escape, copy elision | Проверять возврат, захват, вложенные регионы, ref, defer, zero-init и исключения. Сценарий «не сбежало сейчас» не доказывает lifetime во всех ветках. |
| L1 Циклы | Natural loops, canonical induction variables, LICM, induction simplification, loop strength reduction, bounds-check elimination | Trip count и шаг могут зависеть от переполнения. Hoisting должен учитывать ноль итераций и порядок ошибок. |
| L2 Преобразования циклов | Unroll, peel, rotate, unswitch, strip-mine, interchange, fusion/fission, tiling, versioning, prefetch | Проверять зависимость между итерациями; развертка и versioning тратят code-size/регистры. Prefetch требует замеров кешей и имеет target cost. |
| V1 SIMD | Loop/SLP vectorization, reduction idioms, gather/scatter, predication, masks, tail scalar epilogue | Проверять алиасы и доступы; нельзя менять порядок FP без разрешения. Векторная версия с guard сохраняет исходную для неподходящих данных. |
| I1 Межфункциональные | Inlining, devirtualization, IPSCCP, cloning, specialization, function attrs, tail calls, global DCE | Эффекты, ABI, рост кода, recursion, дедупликация инстансов; косвенные предположения требуют guard по тем же условиям. |
| P1 Межмодульные | Full LTO, ThinLTO/partitioning, summary import, cache, parallel backends | Полная видимость дороже. AOT профиль должен валидировать версию, build ID и происхождение; отделять cold/warm и стоимость training. |
| P2 Профиль и layout | Instrumentation/sample PGO, value profiles, branch weights, block/function layout, hot/cold splitting, post-link BOLT | Профиль может переобучиться; тестировать на отложенных входах. Post-link инструменты отдельно по платформам. |
| T1 Selection | Pattern matching, legalization, addressing modes, shifted operands, ARM64 madd/msub/csel, constant materialization, late peepholes | Учитывать флаги, ловушки, ABI, signedness. Например, madd для целых modulo, а не неявное FP FMA. |
| T2 Регистры и scheduling | Linear scan, graph coloring, backtracking, live-range splitting, coalescing, spill/rematerialization, scheduling и register pressure | Дешёвый allocator может проигрывать на тяжёлых joins. Учитывать clobbers, фиксированные регистры, выравнивание стека. |
| B1 Издержки сборки | Анализ по требованию, worklists, инвалидирование, кеш по содержимому, параллелизм функций, прямой object writer | Это ускорение компилятора, не оптимизация программы. Измерять startup, frontend, optimizer, emitter, assembler и linker раздельно. |
| J1 JIT | Tiering, inline caches, speculative guards, OSR, deoptimization, dynamic PGO | Не переносим рантайм JIT в AOT. Перенос идеи возможен через офлайн-профиль или явный guard+fallback; для динамического deopt нужен отдельный дизайн. |
| E1 Поиск правил | Declarative rewrites, cost-based DAG selection, equality saturation/e-graphs, autotuning | Ограничивать число узлов, итерации и время. Извлечение «лучшего» дерева зависит от модели цены, а исчерпание бюджета не должно ломать сборку. |

### Условия включения

Каждая новая техника получает: входной контракт, что она меняет в IR, отказ/фолбэк, стоимость CPU/RSS и предел роста кода, тест на корректное преобразование, контрпример, дифференциальную проверку и измерение на корпусе. Для источников с открытым кодом привязываем спорные детали к конкретной версии; закрытые системы описываем через публичный контракт.
