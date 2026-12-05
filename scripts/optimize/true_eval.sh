#!/bin/bash
# true_eval.sh REV LABEL : clean-room true evaluation of one go2v revision.
# Checks REV out into a fresh worktree, builds go2v there, re-transpiles the
# pico-only picoclaw, builds it with scripts/gcc_build/build.sh, runs
# scripts/picoclaw_bench/bench.sh RUNS times and appends the medians to
# $LEDGER (default docs/optimization-ledger.tsv in the main checkout).
# Env: PICOCLAW (clone at bbf6893), GO125 (go1.25 GOROOT), V, DROP (file with
# the comma-separated channel import paths to drop), RUNS (3), SKIP_BUILD=1
# (reuse $W/pc_v), W (work dir, /home/user/eval/LABEL), GO_BIN (Go build of
# the same pico-only picoclaw, for the parity gate).
# Correctness is part of the score: the goldens (go test ./transpiler/) and
# the agent and gateway Go-parity runs (parity_gate.py) must pass, or the
# ledger row gets correct=0 and counts as a failed candidate (score ⊥).
set -e
S=$(cd "$(dirname "$0")" && pwd); REPO=$(cd $S/../.. && pwd)
REV=$1; LABEL=$2; PARENT=${PARENT:-}; W=${W:-/home/user/eval/$LABEL}; RUNS=${RUNS:-3}
PICOCLAW=${PICOCLAW:-/home/user/picoclaw}
GO125=${GO125:-$(ls -d /root/go/pkg/mod/golang.org/toolchain@v0.0.1-go1.25.*.linux-amd64 | tail -1)}
V=${V:-v}; DROP=${DROP:-/home/user/tools/drop.txt}
LEDGER=${LEDGER:-$REPO/docs/optimization-ledger.tsv}
mkdir -p $W
if [ "$SKIP_BUILD" != 1 ]; then
  rm -rf $W/src $W/pc $W/gcc; git -C $REPO worktree add -f --detach $W/src $REV >/dev/null
  SHA=$(git -C $W/src rev-parse --short HEAD)
  (cd $W/src && go build -o $W/go2v ./cmd/go2v)
  (cd $PICOCLAW && GOROOT=$GO125 PATH=$GO125/bin:$PATH $W/go2v -q -tags goolm,stdjson,noasm,purego \
     -drop-blank "$(cat $DROP)" -o $W/pc ./cmd/picoclaw)
  # goldens of this revision (they need its go2v sources, so run them here)
  (cd $W/src && V=$V go test ./transpiler/ > $W/goldens.txt 2>&1) && echo goldens=ok > $W/correct.txt || echo goldens=FAIL > $W/correct.txt
  T0=$(date +%s)
  (ulimit -s unlimited; DROP_INIT=1 WORK=$W/gcc GC_INITIAL_HEAP_SIZE=${GC_INITIAL_HEAP_SIZE:-4000000000} JOBS=${JOBS:-2} \
     V=$V $W/src/scripts/gcc_build/build.sh $W/pc $W/pc_v)
  echo "build_s=$(( $(date +%s) - T0 ))" > $W/build.txt
  git -C $REPO worktree remove --force $W/src
  echo $SHA > $W/sha
fi
GO_BIN=${GO_BIN:-/home/user/tools/pc_go_pico}
WORK=$W/agcmp bash $S/../picoclaw_agent/cmp.sh $GO_BIN $W/pc_v > /dev/null 2>&1 || true
WORK=$W/gwcmp bash $S/../picoclaw_gateway/cmp.sh $GO_BIN $W/pc_v > /dev/null 2>&1 || true
python3 $S/parity_gate.py $W/agcmp $W/gwcmp > $W/parity.txt && P=ok || P=FAIL
grep -q goldens=ok $W/correct.txt 2>/dev/null && G=ok || G=FAIL
echo "goldens=$G parity=$P"; tail -1 $W/parity.txt
[ $G = ok ] && [ $P = ok ] && export CORRECT=1 || export CORRECT=0
for i in $(seq $RUNS); do WORK=$W/bench bash $S/../picoclaw_bench/bench.sh $W/pc_v v > $W/bench_$i.txt 2>&1; done
python3 $S/ledger.py add $LEDGER $LABEL $(cat $W/sha) $W/bench_*.txt
# PARENT=label VIA=yardstick: record which yardstick promoted this candidate
[ -z "$PARENT" ] || python3 $S/ledger.py lineage $LEDGER $LABEL $PARENT ${VIA:-none}
