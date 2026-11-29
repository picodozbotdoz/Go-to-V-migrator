#!/usr/bin/env bash
# Usage: scripts/golden.sh [name...]  — transpile testdata/golden/<name>, run with V, diff against Go.
set -u
V=${V:-v}
cd "$(dirname "$0")/.."
go build -o /tmp/go2v-bin ./cmd/go2v || exit 1
names=("$@")
[ ${#names[@]} -eq 0 ] && names=($(ls testdata/golden))
fail=0
for n in "${names[@]}"; do
  d=testdata/golden/$n; out=/tmp/go2v-out/$n
  rm -rf "$out"; mkdir -p "$out"
  if ! /tmp/go2v-bin -q -o "$out" "$d" 2>/tmp/go2v-err; then echo "FAIL $n (transpile)"; head -5 /tmp/go2v-err; fail=1; continue; fi
  want=$(cd "$d" && go run . 2>&1)
  got=$(cd "$out" && "$V" -enable-globals -w run . 2>/tmp/go2v-verr)
  if [ $? -ne 0 ]; then echo "FAIL $n (v)"; grep -E 'error:|^\s+[0-9]+ \|' /tmp/go2v-verr | grep -A1 error: | head -${LINES_MAX:-12}; fail=1; continue; fi
  if [ "$want" != "$got" ]; then echo "FAIL $n (output)"; diff <(echo "$want") <(echo "$got") | head -${LINES_MAX:-12}; fail=1; else echo "ok   $n"; fi
done
exit $fail
