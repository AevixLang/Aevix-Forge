# Microsoft MSVC

AOT: сильная референсная точка для Windows. Документируем наблюдаемые опции, а не угадываем закрытую реализацию.

## Инвентарь

- `/O1` ориентирован на размер, `/O2` на скорость, `/Ob` управляет inlining, `/Oi` разрешает intrinsics; `/GF` объединяет одинаковые строки, `/Gy` упаковывает функции для линкера.
- Автовекторизация и отчёт `/Qvec-report`; `/fp` задаёт семантический режим, а не бесплатное ускорение.
- `/GL` и `/LTCG` дают межмодульную видимость и позволяют cross-module inlining. PGO направляет inlining, специализацию по наблюдаемым значениям и hot/cold layout.
- `/OPT:REF` удаляет невостребованные COMDAT, `/OPT:ICF` объединяет одинаковые COMDAT. Это не то же самое, что DCE в SSA.

## Что это значит для Forge

Принять различимые цели размер/скорость и отдельный дорогой режим профилирования. Windows ABI и сравнение с MSVC пока не являются критериями Mac-прототипа.

## Первоисточники

- [Whole Program Optimization](https://learn.microsoft.com/en-us/cpp/build/reference/gl-whole-program-optimization)
- [LTCG](https://learn.microsoft.com/en-us/cpp/build/reference/ltcg-link-time-code-generation)
- [PGO](https://learn.microsoft.com/en-us/cpp/build/profile-guided-optimizations)
- [Linker /OPT](https://learn.microsoft.com/en-us/cpp/build/reference/opt-optimizations)
