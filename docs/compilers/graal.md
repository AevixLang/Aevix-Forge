# Graal

Оптимизирующий компилятор для JVM с отдельным подходом AOT в Native Image.

## Инвентарь

- Graph IR, агрессивный и полиморфный inlining, частичный escape analysis: объект может быть виртуальным только на тех путях, где не покидает контекст.
- Специализация путей и векторизация допустимых циклов зависят от профиля, легальности и бюджета. Не переносить Truffle assumptions без механизма подтверждения.
- Native Image PGO: инструментальная сборка → репрезентативный прогон → оптимизированная сборка. Считать стоимость каждой стадии и проверять на других входах.

## Что это значит для Forge

Принять бюджет роста кода; ограниченные оптимизации proven nonescape начинать со строгих правил Aevix. Частичный escape и динамические допущения позже.

## Первоисточники

- [Graal Compiler](https://www.graalvm.org/latest/reference-manual/java/compiler/)
- [Релиз 25.3](https://www.graalvm.org/release-notes/25.3/)
- [Native Image PGO](https://www.graalvm.org/latest/reference-manual/native-image/optimizations-and-performance/PGO/)
