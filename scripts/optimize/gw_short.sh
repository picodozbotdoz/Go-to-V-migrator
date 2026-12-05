#!/bin/bash
# gw_short.sh BIN [N] : reduced-load gateway yardstick (~30 s). Starts the
# gateway against the mock LLM, sends N sequential plus 4xN/4 concurrent
# pico messages and prints CPU ms per reply, final RSS and thread count.
[ -x "$1" ] || { echo "no binary $1"; exit 1; }
S=$(cd "$(dirname "$0")/.." && pwd); BIN=$1; N=${2:-120}; W=${YWORK:-/home/user/yard}/gw_short; mkdir -p $W
H=$W/home; rm -rf $H; mkdir -p $H/ws; sed "s|WS|$H/ws|" $S/picoclaw_gateway/config.json > $H/config.json
MOCK_THREADED=1 python3 $S/picoclaw_agent/mock.py 18080 /dev/null & MP=$!; sleep 0.5
PICOCLAW_HOME=$H $BIN gateway > $W/gw.log 2>&1 & GP=$!
for i in $(seq 1500); do curl -s -o /dev/null http://127.0.0.1:18790/health && break; kill -0 $GP 2>/dev/null || { echo "gateway died"; tail -5 $W/gw.log; kill $MP; exit 1; }; sleep 0.02; done; sleep 1
C0=$(awk '{print $14+$15}' /proc/$GP/stat)
node $S/picoclaw_bench/load.mjs 1 $N > /dev/null; node $S/picoclaw_bench/load.mjs 4 $((N/4)) > /dev/null
C1=$(awk '{print $14+$15}' /proc/$GP/stat)
awk -v c=$((C1-C0)) -v n=$((N*2)) -v r=$(awk '$1=="VmRSS:"{print $2}' /proc/$GP/status) -v t=$(ls /proc/$GP/task | wc -l) \
  'BEGIN{printf "score_cpu_ms_per_reply=%.2f rss_mb=%.1f threads=%d\n", c*10/n, r/1024, t}'
kill -INT $GP; sleep 1; kill -9 $GP $MP 2>/dev/null; wait 2>/dev/null
