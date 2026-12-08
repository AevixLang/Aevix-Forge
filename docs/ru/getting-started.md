# Быстрый старт

[English](../getting-started.md) · **Русский** · [Документация](README.md)

## Что понадобится

- Go 1.25 или новее.
- macOS на Apple Silicon с выбранным Xcode либо Linux x86-64 с `/usr/bin/cc`.
- Фронтенд, семантический анализатор и рантайм Aevix **0.13.0** из одной сборки. На macOS ниже используется собранная копия исходников Aevix, на Linux — распакованный дистрибутив. Forge пока запускается отдельной командой, а не через параметр `aevix build`.

В корне репозитория выполните:

```sh
mkdir -p build
go build -o ./build/forge-aevix ./cmd/forge-aevix
```

## macOS ARM64

Укажите в `AEVIX` абсолютный путь к уже собранной копии Aevix.

```sh
AEVIX=/absolute/path/to/built/aevix
./build/forge-aevix -target darwin-arm64 -program \
  -frontend "$AEVIX/backend/build/aevix-frontend" \
  -sema "$AEVIX/backend/build/aevix-sema" \
  -o "$PWD/build/triangle" examples/linux_numeric_program.aev
./build/triangle
# 55 10
```

## Linux x86-64

Укажите в `AEVIX` абсолютный путь к распакованному дистрибутиву Aevix 0.13.0 для Linux.

```sh
AEVIX=/absolute/path/to/unpacked/linux/aevix
./build/forge-aevix -target linux-x86_64 -program \
  -frontend "$AEVIX/libexec/aevix/aevix-frontend" \
  -sema "$AEVIX/libexec/aevix/aevix-sema" \
  -o "$PWD/build/triangle" examples/linux_numeric_program.aev
./build/triangle
# 55 10
```

## Что дальше

- Без `-o` Forge выведет ассемблер в stdout и не будет собирать бинарник. Так можно посмотреть ассемблер Linux на другой системе, но это не кросс-сборка.
- Для поддерживаемых импортов стандартной библиотеки передайте `-stdlib /absolute/path/to/stdlib`, для локально закреплённых пакетов — `-workspace /absolute/path/to/workspace`. Forge сам ничего не скачивает.
- `-timings` показывает длительность этапов сборки в stderr. Это не время работы полученной программы.
- Если Forge не находит инструмент или рантайм, проверьте пути и что артефакты взяты из одной сборки Aevix. Если семантическая проверка прошла, а Forge не поддерживает конструкцию, сравните с LLVM и проверьте [совместимость](compatibility.md).
