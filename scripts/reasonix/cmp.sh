#!/bin/bash
# cmp.sh GO_BIN V_BIN : run reasonix CLI scenarios against a streaming mock
# OpenAI server with the Go and the V build, and diff the normalized output
# and the requests each build sent. Env: WORK (/tmp/reasonix_cmp), PORT.
S=$(cd "$(dirname "$0")" && pwd); W=${WORK:-/tmp/reasonix_cmp}; PORT=${PORT:-18191}
GO=$(realpath "$1"); VB=$(realpath "$2")
rm -rf $W; mkdir -p $W
python3 $S/mock_sse.py $PORT $W/req.log 2>$W/mock.err & MOCK=$!
trap 'kill $MOCK 2>/dev/null' EXIT
sleep 1
SCEN=(
  "version" "help" "nosuchcmd" "completion bash" "completion zsh" "completion fish"
  "mcp list" "subagent list" "hook list --json" "task list --json" "trust"
  "config telemetry" "report list" "init" "session list --json" "doctor --json"
)
PROMPTS=("hi there" 'CALL read_file {"path":"a.txt"}' 'CALL write_file {"path":"b.txt","content":"new file\nline2\n"}'
  'CALL edit_file {"path":"a.txt","old_string":"hello","new_string":"howdy"}' 'CALL read_file {"path":"nope.txt"}'
  'CALL nosuch {}' 'CALL read_file {bad json' 'CALL todo_write {"todos":[{"content":"a","status":"pending"}]}'
  'CALL bash {"command":"echo hi"}')
run() { # run BIN TAG
  local B=$1 T=$2 H=$W/$T/home WS=$W/$T/ws
  mkdir -p $H/.reasonix $WS
  cat > $H/.reasonix/config.toml <<EOT
default_model = "mock"
[[providers]]
name = "mock"
kind = "openai"
base_url = "http://127.0.0.1:$PORT"
models = ["mock-1"]
api_key_env = "MOCK_API_KEY"
EOT
  cd $WS
  export HOME=$H MOCK_API_KEY=x NO_COLOR=1 LANG=C.UTF-8
  for c in "${SCEN[@]}"; do echo "== $c"; timeout 30 $B $c 2>&1; echo "rc=$?"; done
  for m in "${PROMPTS[@]}"; do
    printf 'hello\nworld\n' > a.txt; rm -f b.txt
    echo "== -p $m"; timeout 60 $B -p "$m" 2>&1; echo "rc=$?"; cat a.txt b.txt 2>/dev/null
  done
  echo "== json"; timeout 60 $B -p --output-format json "hi there" 2>&1; echo "rc=$?"
  echo "== stream-json"; timeout 60 $B -p --output-format stream-json 'CALL read_file {"path":"a.txt"}' 2>&1; echo "rc=$?"
  echo "== events-jsonl"; timeout 60 $B run --events-jsonl "hi there" 2>&1; echo "rc=$?"
  echo "== session list after run"; timeout 30 $B session list --json 2>&1; echo "rc=$?"
}
: > $W/req.log; run $GO go > $W/out_go.txt 2>&1; mv $W/req.log $W/req_go.log
: > $W/req.log; run $VB v > $W/out_v.txt 2>&1; mv $W/req.log $W/req_v.log
norm() { sed -E "s#$W/(go|v)/#W/#g; s/\"(duration_ms|durationMs|startedAt|endedAt)\":[0-9]+/\"\1\":N/g; s/[0-9a-f]{32}/ID/g; s/turn_[0-9a-f]+/turn_ID/g; s/\b[0-9A-HJKMNP-TV-Z]{26}\b/ULID/g; s/[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9:.]+(Z|[+-][0-9:]+)/TS/g; s/\"(go|git_commit|build_target)\": \"[^\"]*\"/\"\1\": \"X\"/" $1; }
norm $W/out_go.txt > $W/g.txt; norm $W/out_v.txt > $W/v.txt
norm $W/req_go.log > $W/rg.txt; norm $W/req_v.log > $W/rv.txt
ok=1
if diff -q $W/g.txt $W/v.txt >/dev/null; then echo "OUTPUT SAME"; else ok=0; diff $W/g.txt $W/v.txt | cut -c1-250 | head -60; fi
if diff -q $W/rg.txt $W/rv.txt >/dev/null; then echo "REQUESTS SAME ($(wc -l < $W/rg.txt))"; else ok=0; diff $W/rg.txt $W/rv.txt | cut -c1-250 | head -20; fi
[ $ok = 1 ]
