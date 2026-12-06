# OpenJDK HotSpot C1/C2

JIT: политика уровня учитывает вызовы и обратные рёбра, чтобы тратить время анализа на горячий код.

## Инвентарь

- C1 поддерживает быстрое поуровневое компилирование, но не равен O0: есть слияние блоков и устранение лишних проверок null.
- C2: CCP/iGVN, escape analysis и scalar replacement, упрощение counted loops, peeling, unrolling, loop predication и доказательства границ.
- OSR заменяет код активного цикла во время выполнения. Профили JIT и деоптимизация зависят от рантайма и состояния выполнения.

## Что это значит для Forge

Принять дешёвые статические доказательства диапазона и worklist. В AOT предусмотреть исходную ветку вместо кода, требующего JVM deopt.

## Первоисточники

- [Политика уровней](https://github.com/openjdk/jdk/blob/master/src/hotspot/share/compiler/compilationPolicy.hpp)
- [C1 optimizer](https://github.com/openjdk/jdk/blob/master/src/hotspot/share/c1/c1_Optimizer.cpp)
- [C2 escape](https://github.com/openjdk/jdk/blob/master/src/hotspot/share/opto/escape.cpp)
- [C2 loops](https://wiki.openjdk.org/spaces/flyingpdf/pdfpageexport.action?pageId=20415918)
