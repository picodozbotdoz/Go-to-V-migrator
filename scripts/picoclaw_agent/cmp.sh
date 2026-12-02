#!/bin/bash
# cmp.sh GO_BIN V_BIN : run the agent scenarios with the Go and the V build of
# picoclaw and diff the outputs (timestamps and Go caller locations removed;
# V has no runtime.Caller).
S=$(cd "$(dirname "$0")" && pwd); W=${WORK:-/tmp/picoclaw_agent}; mkdir -p $W; export WORK=$W
GO=$1; VB=$2
MSGS=("hi there" "please USE_TOOL now" 'CALL read_file {"path":"a.txt"}' 'CALL write_file {"path":"b.txt","content":"new file\nline2\n"}' 'CALL edit_file {"path":"a.txt","old_text":"hello","new_text":"howdy"}' 'CALL append_file {"path":"a.txt","content":"more\n"}' 'CALL exec {"command":"echo hi; ls"}' 'CALL exec {"action":"run","command":"echo hi; ls | sort"}' 'CALL exec {"action":"run","command":"rm -rf /"}' 'CALL read_file {"path":"/etc/passwd"}' 'CALL nosuch {}' 'CALL read_file {bad json' 'CALL web_fetch {"url":"http://127.0.0.1:18080/page"}' 'CALL message {"content":"note to user"}' 'CALL load_image {"path":"nope.png"}' 'CALL send_file {"path":"a.txt"}' 'CALL spawn {"task":"say hi"}' 'CALL subagent {"task":"say hi"}' 'what did I ask first?')
$S/run.sh $GO go "${MSGS[@]}" > $W/out_go.txt 2>&1
$S/run.sh $VB v "${MSGS[@]}" > $W/out_v.txt 2>&1
# env overrides: list_dir disabled, so the model's list_dir call fails
PICOCLAW_TOOLS_LIST_DIR_ENABLED=false $S/run.sh $GO go "please USE_TOOL now" >> $W/out_go.txt 2>&1
PICOCLAW_TOOLS_LIST_DIR_ENABLED=false $S/run.sh $VB v "please USE_TOOL now" >> $W/out_v.txt 2>&1
norm() { sed -E 's/event_time=[^ ]*/event_time=T/g; s/duration_ms=[0-9]+/duration_ms=N/g; s/ duration=[0-9]+/ duration=N/g; s/^[0-9]{4}\/[0-9]{2}\/[0-9]{2} [0-9:]{8} //; s/\.\.\/[^ ]*\/(pkg\/[^ ]*)/\1/; s/(WRN|ERR|INF|DBG) ([a-z_.]+) pkg\/[^ ]* > /\1 \2 /' $1; }
norm $W/out_go.txt > $W/g.txt; norm $W/out_v.txt > $W/v.txt
if diff -q $W/g.txt $W/v.txt >/dev/null; then echo "AGENT SAME"; else diff $W/g.txt $W/v.txt | cut -c1-250 | head -40; fi
