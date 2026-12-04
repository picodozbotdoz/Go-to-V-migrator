#!/bin/bash
# bench.sh BIN NAME : speed and memory of one picoclaw build against the mock
# LLM (threaded ../picoclaw_agent/mock.py): CLI startup, one-shot agent runs,
# and the gateway (time to /health, RSS idle and after load, reply latency
# for one session in sequence and throughput for 8 concurrent sessions).
# Compare builds with: bench.sh GO_BIN go; bench.sh V_BIN v
S=$(cd "$(dirname "$0")" && pwd); W=${WORK:-/tmp/picoclaw_bench}; mkdir -p $W
BIN=$1; NAME=$2; SEQ=${SEQ:-200}; CONC=${CONC:-8}; PER=${PER:-50}
home() { H=$W/home_$NAME; rm -rf $H; mkdir -p $H/ws; sed "s|WS|$H/ws|" $S/../picoclaw_gateway/config.json > $H/config.json; echo hello > $H/ws/a.txt; }
rss() { awk -v k=$2 '$1==k":"{printf "%.1f", $2/1024}' /proc/$1/status; }
MOCK_THREADED=1 python3 $S/../picoclaw_agent/mock.py 18080 /dev/null & MP=$!; sleep 0.5
echo "== $NAME $(ls -la $BIN | awk '{printf "%.0f MB", $5/1048576}')"
echo "startup (version):   $(python3 $S/measure.py 20 $BIN version)"
home; echo "agent hi:            $(PICOCLAW_HOME=$H python3 $S/measure.py 10 $BIN agent -m 'hi there')"
home; echo "agent read_file:     $(PICOCLAW_HOME=$H python3 $S/measure.py 10 $BIN agent -m 'CALL read_file {"path":"a.txt"}')"
home; T0=$(date +%s%N)
PICOCLAW_HOME=$H $BIN gateway > $W/gw_$NAME.log 2>&1 & GP=$!
until curl -s -o /dev/null http://127.0.0.1:18790/health; do sleep 0.01; done
echo "gateway ready_ms:    $(( ($(date +%s%N) - T0) / 1000000 ))"
sleep 3; echo "gateway idle rss_mb: $(rss $GP VmRSS)"
echo "gateway seq x$SEQ:    $(node $S/load.mjs 1 $SEQ)"
echo "  rss_mb after:      $(rss $GP VmRSS)"
echo "gateway ${CONC}x$PER:      $(node $S/load.mjs $CONC $PER)"
echo "  rss_mb after:      $(rss $GP VmRSS)  peak_rss_mb: $(rss $GP VmHWM)  threads: $(ls /proc/$GP/task | wc -l)"
echo "  cpu_s (user+sys):  $(awk '{printf "%.2f", ($14+$15)/100}' /proc/$GP/stat)"
kill -INT $GP; sleep 2; kill -9 $GP 2>/dev/null; wait $GP 2>/dev/null
kill $MP
