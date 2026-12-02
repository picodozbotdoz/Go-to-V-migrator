#!/bin/bash
# run.sh BIN NAME MSG... : run `BIN agent -m MSG` for each message in a fresh
# PICOCLAW_HOME against the mock LLM (mock.py), then print the request log.
S=$(cd "$(dirname "$0")" && pwd); W=${WORK:-/tmp/picoclaw_agent}; mkdir -p $W
BIN=$1; NAME=$2; shift 2
H=$W/home_$NAME; rm -rf $H; mkdir -p $H/ws; sed "s|WS|$H/ws|" $S/config.json > $H/config.json
echo hello > $H/ws/a.txt
: > $W/req_$NAME.log
python3 $S/mock.py 18080 $W/req_$NAME.log & MP=$!; sleep 0.5
for m in "$@"; do
  echo "=== $m"; PICOCLAW_HOME=$H timeout 60 $BIN agent -m "$m" 2>&1 | sed -E 's/^[0-9:]{8} //'; echo "rc=$?"
done
kill $MP; echo "=== requests"; cat $W/req_$NAME.log
