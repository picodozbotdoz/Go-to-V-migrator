#!/bin/bash
# run.sh BIN NAME MSG... : start `BIN gateway` with the pico channel against
# the mock LLM (../picoclaw_agent/mock.py), send MSGs over the pico
# websocket, then stop the gateway and print client, gateway and LLM logs.
S=$(cd "$(dirname "$0")" && pwd); W=${WORK:-/tmp/picoclaw_gateway}; mkdir -p $W
BIN=$1; NAME=$2; shift 2
H=$W/home_$NAME; rm -rf $H; mkdir -p $H/ws; sed "s|WS|$H/ws|" $S/config.json > $H/config.json
echo hello > $H/ws/a.txt
: > $W/req_$NAME.log
python3 $S/../picoclaw_agent/mock.py 18080 $W/req_$NAME.log & MP=$!
PICOCLAW_HOME=$H $BIN gateway > $W/gw_$NAME.log 2>&1 & GP=$!
for _ in $(seq 50); do curl -s -o /dev/null http://127.0.0.1:18790/health && break; sleep 0.2; done
echo "=== health"; curl -s http://127.0.0.1:18790/health | sed -E 's/"(uptime|pid)":[^,}]*/"\1":X/g'; echo
echo "=== client"; timeout 120 node $S/client.mjs "$@"
kill -INT $GP; sleep 2; kill -9 $GP 2>/dev/null; wait $GP 2>/dev/null; echo "gateway rc=$?"
kill $MP
echo "=== gateway log"; sed -E 's/^[0-9:]{8} //' $W/gw_$NAME.log
echo "=== requests"; cat $W/req_$NAME.log
