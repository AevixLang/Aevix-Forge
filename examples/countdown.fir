forge-ir 1
# n, accumulator: add n + (n-1) + ... + 1 to the input accumulator.
block 0 2
jmp 1 %0 %1
block 1 2
%2 = const 0
%3 = eq %0 %2
br %3 2 %1 else 3 %0 %1
block 2 1
ret %0
block 3 2
%2 = const 1
%3 = sub %0 %2
%4 = add %1 %0
jmp 1 %3 %4
