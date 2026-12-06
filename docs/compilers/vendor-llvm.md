# Intel oneAPI и AMD AOCC

Промышленные LLVM-производные. Не считаем их независимыми реализациями всех LLVM проходов.

## Инвентарь

- Intel документирует interprocedural optimization, преобразования циклов и диагностические отчёты по оптимизации.
- AOCC фокусируется на системах AMD и параметрах микроархитектуры; поддерживает меж- и внутрипроцедурную оптимизацию и векторизацию. Не экстраполировать настройки Zen на Apple ARM.
- Версии, ISA и флаги меняют результаты. Общий LLVM бэкенд не делает конкретные target cost models одинаковыми.

## Что это значит для Forge

Принять прозрачную модель стоимости под конкретный target и раздельный generic/CPU-tuned профиль. Вендорные сравнения проводить только на поддерживаемом оборудовании.

## Первоисточники

- [Intel IPO](https://www.intel.com/content/www/us/en/docs/dpcpp-cpp-compiler/developer-guide-reference/2025-1/interprocedural-optimization.html)
- [Intel optimization reports](https://www.intel.com/content/www/us/en/docs/dpcpp-cpp-compiler/developer-guide-reference/2025-1/optimization-reports.html)
- [AMD AOCC user guide](https://docs.amd.com/r/en-US/57222-AOCC-user-guide)
