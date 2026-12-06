# LLVM / Clang

AOT: от типизированного SSA до машинного IR. Широкое покрытие и сильная базовая линия, но цена анализа зависит от профиля и единицы компиляции.

## Инвентарь

- Скалярные: InstCombine/канонизация, SCCP, EarlyCSE/GVN, mem2reg/SROA, DCE/ADCE/DSE, SimplifyCFG и jump threading.
- Память: Alias Analysis и MemorySSA помогают определить, какие операции видят одну память; перестановка требует учитывать побочные эффекты.
- Циклы: SCEV и анализ индукции; LICM, ротация, peeling, unswitching, unroll и versioning. Loop vectorizer объединяет итерации, SLP объединяет соседние скалярные операции; оба нуждаются в проверке легальности и модели стоимости.
- Межпроцедурные: inlining, атрибуты функций, девиртуализация, инструментальный и sample PGO. ThinLTO хранит сводки, ограничивает импорт и позволяет параллельный бэкенд.
- Машинный код: легализация и отбор инструкций, SelectionDAG/GlobalISel, планирование, распределение регистров, spill, машинный peephole и раскладка кода.

## Что это значит для Forge

Принять явные инварианты и отчёт о причинах пропуска. Позже сравнивать с LLVM при одинаковых `-O2`, таргете и семантике. Не копировать всю систему проходов.

## Первоисточники

- [Каталог проходов](https://llvm.org/docs/Passes.html)
- [Кеш анализов и инвалидирование](https://llvm.org/docs/NewPassManager.html)
- [Векторизаторы](https://llvm.org/docs/Vectorizers.html)
- [Бэкенд](https://llvm.org/docs/CodeGenerator.html)
- [ThinLTO](https://clang.llvm.org/docs/ThinLTO.html)
- [Optimization remarks](https://llvm.org/docs/Remarks.html)
