# Как проверяем, что Forge быстрее и не портит код

Цель — сдвинуть границу «быстрота компиляции ↔ качество результата» на классе реальных задач Aevix. Не цель: на основании одного микробенчмарка назвать Forge быстрее LLVM везде.

## Три набора замеров

1. **Микрофазы Forge.** `go test ./internal/forge -run '^$' -bench BenchmarkScalarPipeline -benchmem -count=7`. Отдельно Parse+Verify, Optimize+Verify, Emit+Verify. Тестовые размеры 16/64/256 значений, input/IR готовятся до таймера. Здесь нет subprocess, компиляции Go-инструмента и ELF/Mach-O.
2. **Равный бэкенд.** Один семантический вход Aevix → типизированный lowering обеих веток; отдельно общее время frontend/sema и optimizer→object, отдельно запуск процессов/системный assembler. Не сравнивать чистый emit Forge с полноценным `clang -O2` от C. Базовые линии: текущий LLVM в Aevix, LLVM на той же версии с O0 и O2, профиль размера отдельно. Ручной C — ещё одна независимая проверка результата, не замена baseline на том же Aevix.
3. **Пользовательская сборка.** От исходников до запуска: пустой кеш, второй запуск с прогретым кешем, изменение одного модуля; одна машина, один target ABI, одинаковые флаги семантики и одинаковые критерии выхода. Linker, диагностика и проверка входа остаются в замере.

| Корпус | Что мерить и проверять |
|---|---|
| Скаляр, ветки, вызовы и тяжёлый spill | Эталон точных целых; случайные + граничные значения; branch density, code bytes, spills. |
| Numeric loops / arena scratch | Вывод, ноль итераций, nesting, очистка, ловушки; CPU, инструкции, аллокации. |
| Бинарные потоки / Report / Join / Catalog | Одинаковые входные файлы и stdout/stderr/exit, байтовое сравнение результатов. Без поддержки всего проекта отметка N/A, не подмена демонстрацией. |
| Маленькие и большие многомодульные сборки | CPU и wall на холодной/тёплой сборке, p95 задержки, пик RSS, кеш-статистика, размер объекта и .text. |

## Контроль справедливости и выпуск

- Фиксировать commit, версии LLVM/Forge, SDK, CPU/OS/target, affinity где доступно, исходный hash/seed, проверяемые флаги и границы сборки. Не считать, что целевой O2 сам по себе гарантирует качество.
- Не мерить через `go run`: сначала собрать CLI. Исключить фоновые бенчмарки, прогревать отдельно, запускать парно с чередующимся или случайным порядком. Не менее 7 независимых пар для длинного теста; для шумного расширять выборку. Публиковать медиану, p95 при достаточном числе точек, разброс и сырые данные, а не лучший запуск.
- Сначала gate корректности: IR verifier, раздельный oracle, дифференциальные входы, ловушки/порядок эффектов, несовместимый input должен отвергаться или маршрутизироваться в LLVM только в согласованном режиме. Падение корректности блокирует выпуск.
- Осмысленная **предварительная** цель на согласованных нагрузках: ≥20% ниже медианный cold backend wall против LLVM O2, при этом медианный runtime не хуже чем на 3%, ни одна репрезентативная нагрузка не хуже на 5% за пределами шума. Код ≤110% прежнего размера и peak RSS сборки ≤ прежнего +10%, если нет отдельно согласованного выигрыша. Это бюджеты для эксперимента, не результаты и не универсальные пороги. Для утверждения «и быстрее, и лучше» нужны значимое уменьшение времени сборки **и** ускорение выполнения на тех же программах при одинаковом выводе.
- В отчёте отмечать случаи, где LLVM уже сделал то же самое. Стабильная базовая сборка не меняет backend по умолчанию, пока критичные примеры не поддержаны и замеры не подтверждены на macOS ARM64 и Linux x86-64.

## Reproducible Forge / LLVM / C scalar baseline

`python3 benchmarks/compare_scalar.py --reference /absolute/path/to/built/aevix`
builds matched programs with Forge, release Aevix/LLVM, and C at `-O2`.
The same checked recurrence and iteration count are used; products stay
within signed i64. It verifies exact program stdout before and during timed
runs, alternates randomized execution order and reports CPU and wall time
separately, along with a single cold compile sample and executable sizes.
Use `--cc` to compare another suitable host compiler. One scalar workload
identifies opportunities; it cannot establish that Forge or Aevix generally
beats LLVM or C.

### Euclidean GCD batch

Run the same comparison with `--workload gcd_batch`. Two hundred thousand
deterministic pairs exercise signed i32 calls, a nested loop and varying
divisors instead of primarily constant division. Both languages compute
and print the same sum of Euclidean GCDs; the intermediate expressions
fit i32. There is no input I/O in this kernel. Report across workloads
rather than generalizing from the scalar recurrence.

### Mutable fixed-array ring

Use `--workload array_ring` to compare 1.6 million dependent updates
to a 16-element `i64` array. The index varies at runtime and each update
reads, changes, and writes one element. The harness independently
computes the expected checksum using an arithmetic series. This small
hot-array kernel does not exercise streaming I/O or large working sets.


### Dynamically allocated, strided i64 array

Use `--workload slice_stride` to sample allocation and zeroing followed by
2,097,152 dependent indexed updates to 32,768 lanes (256 KiB).
Stride 8,191 visits every lane once per cycle, so an independent arithmetic
sum checks the output. C uses `calloc`; Aevix uses arena allocation with
zeroing and checked indexes. Both visit the same data in the same order.
This is a compute-and-memory kernel, not an I/O benchmark.


### Small scratch slices in repeated epochs

Use `--workload epoch_scratch` to compare 250,000 fresh eight-element
buffers. Each iteration writes one lane and reads it and its still-zero
neighbor. The checksum is the arithmetic sum 1 through 250,000.
Aevix uses arena rollback and C uses automatic stack storage; optimizers
may remove some or all of these operations if they can prove the result.

### Borrowed scratch slices across calls

Use `--workload borrowed_epoch` for 600,000 fresh eight-element buffers
passed through one helper to another. The callee writes through the borrowed
slice and reads the value and a still-zero neighbor. The expected checksum is
the arithmetic sum 1 through 600,000. C uses an automatic zeroed buffer and
two noinline helpers with bounds checks; LLVM may inline the Aevix helper,
and Forge uses an ordinary private call with pointer and length. Results
test this call pattern only, not the general performance of the compilers.

### Floating recurrence

Use `--workload f64_smooth` for two million updates to a binary64
exponential smoother. Inputs alternate between 0.25 and 0.75; folding two
steps gives `x[2k] = x[2k-2]/4 + 7/8`. At this scale the final value
rounds to 7/6 and the sum to 2,000,000 minus 7/6 at six decimal places.
C is built with `-O2 -ffp-contract=off` so it uses the same separate
multiply and addition rather than fusing them. This measures a tight
scalar numeric loop, not general floating-point workloads.


## TSV: сборка, выполнение и взаимодействие оптимизаций

```sh
python3 benchmarks/compare_tsv.py --example tsv_modules \
  --reference /absolute/path/to/built/aevix --rows 1000000 --repeats 11
python3 benchmarks/compare_opt_matrix.py \
  --reference /absolute/path/to/built/aevix --rows 1000000 --repeats 11
```

Первый скрипт сравнивает одну и ту же двухмодульную программу Forge и
Aevix/LLVM Release, отдельно считает сборку и запуск, проверяет итог
независимым расчётом. Второй проверяет четыре сочетания двух регистровых
оптимизаций Forge на исходной одномодульной программе, включая случаи
ошибочного ввода. Разность эффектов в сочетании помогает увидеть, если
оптимизации дублируют друг друга или мешают друг другу.

Для профиля сборки отдельной программы включи `forge-aevix -timings`.
Строка `forge-timings:` на stderr содержит JSON в миллисекундах:
`snapshot` (включая проверку импортов), `frontend`, `semantic_check`,
`lower_ir`, `emit_assembly`, `assemble_link`, `verify_publish` и `total`.
`assemble_link` включает внешний драйвер и не разделяет ассемблер и линкер.

Когда машина загружена, одного сравнения медиан мало: сохраняй сырые пары,
проверяй медиану отношений внутри пар и число побед, затем повторяй новым
порядком. Нейтральная оптимизация не становится ускорением из-за одного
удачного прогона.

### ARM64: регистры и деление на константу

`python3 benchmarks/compare_reciprocal_matrix.py --reference /absolute/path/to/built/aevix`
проверяет 12 вариантов Forge на одной циклической задаче: обычное деление,
умножение на обратную константу внутри цикла и вынос этой константы из
цикла, каждое с четырьмя сочетаниями двух регистровых оптимизаций.
Каждый вариант сперва сверяется с независимым расчётом; оптимизированная
сборка Aevix/LLVM и C `-O2` измеряются рядом. Время сборки и запуска
разделено, сырые раунды сохраняются. Парные разницы показывают, как
выигрыш отдельной оптимизации меняется при включённых соседних проходах.
Повтори с другим `--seed` перед выводом об устойчивости результата.

[Две повторные серии на Apple M5](results/arm64-reciprocal-matrix.md).
