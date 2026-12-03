#!/bin/bash
# cmp.sh GO_BIN V_BIN : run the gateway scenario (pico websocket channel,
# mock LLM) with the Go and the V build of picoclaw and diff the outputs
# (timestamps, ids and Go caller locations removed; V has no runtime.Caller).
# Both runs use equal-length names: paths enter the prompt token estimate.
S=$(cd "$(dirname "$0")" && pwd); W=${WORK:-/tmp/picoclaw_gateway}; mkdir -p $W; export WORK=$W
MSGS=("hi there" 'CALL read_file {"path":"a.txt"}' 'CALL write_file {"path":"b.txt","content":"x\n"}' 'CALL exec {"command":"echo hi"}' 'CALL nosuch {}' 'CALL message {"content":"note to user"}' "/help" 'what did I ask first?')
$S/run.sh $1 go "${MSGS[@]}" > $W/out_go.txt 2>&1
$S/run.sh $2 vl "${MSGS[@]}" > $W/out_v.txt 2>&1
norm() { sed -E 's/event_time=[^ ]*/event_time=T/g; s/duration_ms=[0-9]+/duration_ms=N/g; s/ duration=[0-9]+/ duration=N/g; s/conn_id=[0-9a-f-]+/conn_id=X/g; s/event_id=evt-[0-9]+/event_id=evt-N/g; s/home_(go|vl)/home_X/g; s/req_(go|vl)/req_X/g; s/\.\.\/[^ ]*\/(pkg\/[^ ]*)/\1/; s/(WRN|ERR|INF|DBG) ([a-z_.]+) pkg\/[^ ]* > /\1 \2 /; s/(WRN|ERR|INF|DBG) <unknown> /\1 /; s/(WRN|ERR|INF|DBG) ([a-z_.]+) <unknown> /\1 \2 /' $1; }
# goroutines interleave log lines differently from run to run: the client
# transcript and the LLM requests compare in order, the gateway log sorted
split() { norm $1 | awk '/^=== gateway log/{s=1; print; next} /^=== requests/{s=0} s{print | "sort"; next} {print}'; }
split $W/out_go.txt > $W/g.txt; split $W/out_v.txt > $W/v.txt
if diff -q $W/g.txt $W/v.txt >/dev/null; then echo "GATEWAY SAME"; else diff $W/g.txt $W/v.txt | cut -c1-250 | head -60; fi
