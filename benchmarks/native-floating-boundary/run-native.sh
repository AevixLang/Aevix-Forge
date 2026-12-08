#!/bin/sh
set -eu
mode="$1"; fe="$2"; sa="$3"; forge="$4"; llvm="$5"
cc -std=c17 -Wall -Wextra -Werror -O2 -c boundary.c -o boundary.o
ar rcs libboundary.a boundary.o
AEVIX_OBJECT_CACHE=0 "$llvm" build --mode release -o "$(pwd)/llvm-run"
"$forge" -target "$mode" -program -frontend "$fe" -sema "$sa" -native-manifest "$(pwd)/aevix.toml" -o "$(pwd)/forge-run" main.aev
./forge-run > forge.out
./llvm-run > llvm.out
cmp forge.out llvm.out
cmp forge.out expected
cp forge-run previous-run
rm libboundary.a
printf '%s\n' invalid > libboundary.a
if "$forge" -target "$mode" -program -frontend "$fe" -sema "$sa" -native-manifest "$(pwd)/aevix.toml" -o "$(pwd)/forge-run" main.aev > rejected.log 2>&1; then
    echo 'invalid archive was accepted' >&2
    exit 1
fi
grep -q 'self-contained native archives' rejected.log
cmp forge-run previous-run
printf '%s\n' 'verified exact native floating outputs and failed-link preservation'
