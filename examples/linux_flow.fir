forge-ir 1
block 0 3
jmp 1 %0 %1 %2
block 1 3
%3 = const 0
%4 = eq %2 %3
br %4 2 %0 %1 else 3 %0 %1 %2
block 2 2
%2 = slt %0 %1
br %2 4 %0 %1 else 5 %0 %1
block 3 3
%3 = const 1
%4 = sub %2 %3
%5 = add %0 %1
jmp 1 %1 %5 %4
block 4 2
%2 = const 131
%3 = mul %0 %2
%4 = add %3 %1
ret %4
block 5 2
%2 = ult %0 %1
br %2 6 %0 %1 else 7 %0 %1
block 6 2
%2 = sub %0 %1
ret %2
block 7 2
%2 = sub %1 %0
ret %2
