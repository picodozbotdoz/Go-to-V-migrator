#!/bin/bash
# yard.sh NAME [RUNS] : run one yardstick. Transpiles
# scripts/optimize/yardsticks/NAME (a Go program) with the go2v of this
# checkout, builds it exactly like picoclaw (scripts/gcc_build/build.sh:
# gcc -Os, GC closures), checks its stdout against `go run`, then runs it RUNS
# times (5) and prints the median CPU ms, peak RSS MB and max thread count.
# Score = CPU ms (lower is better), or peak RSS MB with SCORE=rss.
# Env: V, KEEP=1 reuses the last build.
set -e
S=$(cd "$(dirname "$0")" && pwd); REPO=$(cd $S/../.. && pwd)
NAME=$1; RUNS=${2:-5}; Y=$S/yardsticks/$NAME; W=${YWORK:-/home/user/yard}/$NAME
mkdir -p $W
if [ "$KEEP" != 1 ]; then
  (cd $REPO && go build -o $W/go2v ./cmd/go2v)
  rm -rf $W/out; (cd $Y && $W/go2v -q -o $W/out .)
  WORK=$W/gcc GC_INITIAL_HEAP_SIZE=100000000 JOBS=4 VJOBS=4 STRIP=0 $REPO/scripts/gcc_build/build.sh $W/out $W/bin > $W/build.log 2>&1 \
    || { tail -20 $W/build.log; exit 1; }
  (cd $Y && go run . > $W/go.txt)
fi
$W/bin > $W/v.txt
cmp -s $W/go.txt $W/v.txt || { echo "$NAME: OUTPUT DIFFERS from go run"; diff $W/go.txt $W/v.txt | head; exit 1; }
python3 - $RUNS $W/bin <<'PY'
import os, subprocess, sys, statistics, threading, time
n, b = int(sys.argv[1]), sys.argv[2]
cpu, rss, thr = [], 0, 0
for _ in range(n):
    p = subprocess.Popen([b], stdout=subprocess.DEVNULL)
    mt, done = [0], []
    def watch():
        while not done:
            try: mt[0] = max(mt[0], len(os.listdir(f'/proc/{p.pid}/task')))
            except OSError: pass
            time.sleep(0.005)
    t = threading.Thread(target=watch); t.start()
    _, st, ru = os.wait4(p.pid, 0); done.append(1); t.join()
    cpu.append((ru.ru_utime + ru.ru_stime) * 1000); rss = max(rss, ru.ru_maxrss); thr = max(thr, mt[0])
m = statistics.median(cpu); cv = statistics.pstdev(cpu) / m * 100 if m else 0
if os.environ.get('SCORE') == 'rss':
    print(f'score_rss_mb={rss/1024:.1f} cpu_ms={m:.1f} cv_pct={cv:.1f} max_threads={thr}')
else:
    print(f'score_cpu_ms={m:.1f} cv_pct={cv:.1f} peak_rss_mb={rss/1024:.1f} max_threads={thr}')
PY
