set -eu
forge=$1; llvm=$2; target=$3; tools=$4
"$forge" -target "$target" -program -frontend "$tools/aevix-frontend" -sema "$tools/aevix-sema" -o "$PWD/forge-bin" "$PWD/main.aev"
AEVIX_OBJECT_CACHE=0 "$llvm" build --mode release -o "$PWD/llvm-bin"
printf '%s\n' before after 88 > expected.success
printf '%s\n' before > expected.failure
printf '%s\n' 'Assertion failed' > expected.err
for binary in ./forge-bin ./llvm-bin; do
  "$binary" ok > got.out 2> got.err
  cmp got.out expected.success
  test ! -s got.err
  status=0
  "$binary" > got.out 2> got.err || status=$?
  test "$status" = 1
  cmp got.out expected.failure
  cmp got.err expected.err
  status=0
  "$binary" wrong > got.out 2> got.err || status=$?
  test "$status" = 1
  cmp got.out expected.failure
  cmp got.err expected.err
done
mkdir rejected
cp constant.aev rejected/main.aev
cp aevix.toml rejected/
cd rejected
if "$forge" -target "$target" -program -frontend "$tools/aevix-frontend" -sema "$tools/aevix-sema" -o "$PWD/rejected-forge" "$PWD/main.aev" >forge.log 2>&1; then exit 1; fi
if AEVIX_OBJECT_CACHE=0 "$llvm" build --mode release -o "$PWD/rejected-llvm" >llvm.log 2>&1; then exit 1; fi
grep -F 'assertion failed at compile time' forge.log
grep -F 'assertion failed at compile time' llvm.log
test ! -e rejected-forge
test ! -e rejected-llvm
echo 'Assert: exact success, two exact runtime failures and compile-time rejection'
