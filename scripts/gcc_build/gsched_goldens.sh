#!/bin/bash
# gsched_goldens.sh [RUNS] [NAME...] : differential test of the M:N goroutine
# scheduler (gsched.c). Builds the concurrency goldens with build.sh exactly
# like picoclaw (gcc, GSCHED=1) and checks every run's stdout against
# `go run`, RUNS times each (3), to catch lost wake-ups and races. The plain
# golden suite builds with V's default compiler (tcc), where go2v.v leaves
# the scheduler out (go2v.go_spawn falls back to V's spawn).
# Env: V, GO2V (default: build from this checkout), WORK (/tmp/gsched_goldens).
set -e
S=$(cd "$(dirname "$0")" && pwd); REPO=$(cd $S/../.. && pwd)
RUNS=${1:-3}; shift || true
W=${WORK:-/tmp/gsched_goldens}; mkdir -p $W
NAMES=${*:-"chan_atomic2 chan_basic chan_close chan_cond chan_context chan_onceval chan_pool chan_select chan_select2 chan_spawn chan_stress chan_sync chan_sync2 chan_syncmap chan_time nil_chan sel_park_wakeups select_generic_local timer_heap go_mut_iface_arg std3_nettcp std3_http http_hijack"}
G=${GO2V:-$W/go2v}; [ -n "$GO2V" ] || (cd $REPO && go build -o $G ./cmd/go2v)
pass=0; fail=0
for n in $NAMES; do
  D=$REPO/testdata/golden/$n; [ -d $D ] || { echo "$n: no such golden"; fail=$((fail+1)); continue; }
  rm -rf $W/$n; mkdir -p $W/$n
  (cd $D && go run . > $W/$n/go.txt 2>/dev/null) || true
  (cd $D && $G -q -o $W/$n/out .) > $W/$n/transpile.log 2>&1 || { echo "$n: transpile FAIL"; fail=$((fail+1)); continue; }
  WORK=$W/$n/gcc GC_INITIAL_HEAP_SIZE=100000000 JOBS=2 VJOBS=2 STRIP=0 GSCHED=1 \
    $S/build.sh $W/$n/out $W/$n/bin > $W/$n/build.log 2>&1 || { echo "$n: build FAIL (see $W/$n/build.log)"; fail=$((fail+1)); continue; }
  grep -rq "go2v.go_spawn" $W/$n/out --include=*.v --exclude-dir=go2v || echo "$n: note: no goroutine spawn sites"
  bad=0
  for i in $(seq $RUNS); do
    (cd $W/$n/out && timeout 60 $W/$n/bin > $W/$n/v_$i.txt 2>/dev/null) || true
    cmp -s $W/$n/go.txt $W/$n/v_$i.txt || bad=$((bad+1))
  done
  if [ $bad = 0 ]; then echo "$n: ok ($RUNS runs)"; pass=$((pass+1)); else echo "$n: DIFF in $bad/$RUNS runs"; diff $W/$n/go.txt $W/$n/v_1.txt | head -5; fail=$((fail+1)); fi
done
echo "gsched goldens: $pass ok, $fail failed"
[ $fail = 0 ]
