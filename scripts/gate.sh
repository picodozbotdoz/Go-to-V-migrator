#!/usr/bin/env bash
# Pre-merge integration gate.
#
# Usage: scripts/gate.sh [--light] [--race]
#
#   1. go vet ./...
#   2. go test -count=1 ./...      (forced run 1; the only run in --light)
#   3. default: go test -count=1 ./...      (forced run 2)
#   4. --race only: go test -count=1 -race ./...
#
# When to use which:
#   default (2 runs)  — CERT-WORTHY waves: changes to shared runtime
#                       (transpiler/vlib/**) or transpiler code; certification
#                       lineage for PR/bisect work is recorded from these.
#   --light (1 run)   — ordinary waves that touch neither (docs, goldens that
#                       don't change lowering, scripts, tooling).
#   --race            — flake/race triage on top of either mode (~2-3x slower).
#
# Prints a PASS/FAIL summary per run and, for failures, attributes each
# failing golden program to its stage (transpile|v|output|go) plus a
# flaky-vs-deterministic classification across runs. Skipped tests also fail
# the gate (golden tests must run, never silently skip). Exits non-zero if any
# step fails — a passing gate is a hard requirement, known flakes included.
#
# Full go test logs land in scripts/.tmp/ (worktree-private, gitignored).
# Env: V (V compiler, default `v`).
set -u
V=${V:-v}
export V
cd "$(dirname "$0")/.."
TMPBASE="$PWD/scripts/.tmp"
mkdir -p "$TMPBASE"
# Keep every temp write on the worktree's root disk, off the shared tmpfs:
# this also directs the child `go test` (golden_test.go's os.MkdirTemp V
# caches honor TMPDIR) away from /tmp, which 10 concurrent agents overflow.
export TMPDIR="${TMPDIR:-$TMPBASE/tmp}"
mkdir -p "$TMPDIR"

race=0
light=0
for a in "$@"; do
  case "$a" in
    --race) race=1 ;;
    --light) light=1 ;;
    -h|--help) grep '^#' "$0" | sed -n '2,22p' | sed 's/^# \{0,1\}//'; exit 0 ;;
    *) echo "gate.sh: unknown arg $a" >&2; exit 2 ;;
  esac
done

echo "== gate context =="
echo "   commit: $(git rev-parse --short HEAD 2>/dev/null || echo '?')"
echo "   go:     $(go version 2>/dev/null | awk '{print $3}')"
echo "   V:      $("$V" version 2>/dev/null || echo 'NOT FOUND — golden tests will SKIP and fail this gate')"
echo

fail=0
echo "== go vet ./... =="
if go vet ./... >"$TMPBASE/gate-vet.log" 2>&1; then
  echo "   PASS"
else
  echo "   FAIL — log: $TMPBASE/gate-vet.log"
  head -20 "$TMPBASE/gate-vet.log"
  fail=1
fi

runs=()
run_test() {
  local label=$1; shift
  local log="$TMPBASE/gate-$(echo "$label" | tr ' :/' '_').log"
  local t0=$SECONDS skipped=0
  echo "== $label =="
  if go test "$@" ./... >"$log" 2>&1; then
    echo "   PASS ($((SECONDS - t0))s)"
    runs+=("pass|$label|$log")
  else
    echo "   FAIL ($((SECONDS - t0))s) — log: $log"
    runs+=("fail|$label|$log")
    fail=1
  fi
  # Golden tests must RUN, never silently skip (they skip when V is missing).
  if grep -q -- '--- SKIP' "$log"; then
    echo "   SKIPS DETECTED — tests were skipped, results are not trustworthy:"
    grep -- '--- SKIP' "$log" | sed 's/^/     /'
    skipped=1
    fail=1
  fi
  return $skipped
}

run_test "run 1: go test -count=1 -v" -count=1 -v
if [ $light -eq 0 ]; then
  run_test "run 2: go test -count=1 -v" -count=1 -v
fi
if [ $race -eq 1 ]; then
  if [ $light -eq 1 ]; then
    run_test "run 2: go test -count=1 -race -v" -count=1 -race -v
  else
    run_test "run 3: go test -count=1 -race -v" -count=1 -race -v
  fi
fi

# attribute <log>: one line per failing test. Stage keywords in golden_test.go
# messages are keyed to subtests via their === RUN/NAME/CONT context lines, so
# attribution survives the interleaved output of parallel subtests.
declare -A stage_of
attribute() {
  local log=$1 cur="" what
  while IFS= read -r line; do
    if [[ $line =~ ^===\ (RUN|NAME|CONT)\ +TestGolden/([^[:space:]]+) ]]; then
      cur="${BASH_REMATCH[2]}"
    elif [[ $line == *golden_test.go:*"transpile:"* && -n $cur ]]; then stage_of[$cur]=transpile
    elif [[ $line == *golden_test.go:*"v run:"* && -n $cur ]]; then stage_of[$cur]=v
    elif [[ $line == *golden_test.go:*"go run:"* && -n $cur ]]; then stage_of[$cur]=go-input
    elif [[ $line == *golden_test.go:*"output mismatch"* && -n $cur ]]; then stage_of[$cur]=output
    elif [[ $line == *"race detected during execution of test"* && -n $cur ]]; then stage_of[$cur]=race-detector
    elif [[ $line == *"--- FAIL: TestGolden/"* ]]; then
      what=${line##*--- FAIL: TestGolden/}; what=${what%% (*}
      echo "     $what: ${stage_of[$what]:-unknown}"
    elif [[ $line == *"--- FAIL:"* && $line != *"--- FAIL: TestGolden "* ]]; then
      what=${line##*--- FAIL: }; what=${what%% (*}
      echo "     $what: unit-test"
    fi
  done < "$log"
}

echo
echo "== summary =="
namesfiles=()
anyfail=0
for r in "${runs[@]}"; do
  IFS='|' read -r st label log <<<"$r"
  grep -oE -- '--- FAIL: TestGolden/[^[:space:]]+' "$log" 2>/dev/null \
    | sed 's/.*TestGolden\///' | sort -u > "$log.names" || : > "$log.names"
  if [ "$st" = pass ]; then
    echo "   $label: PASS"
  else
    anyfail=1
    echo "   $label: FAIL — attributable failures:"
    attribute "$log"
  fi
  namesfiles+=("$log.names")
done

# flaky vs deterministic across runs
cat "${namesfiles[@]}" 2>/dev/null | sort -u > "$TMPBASE/gate-names-union"
intersection=$(cat "${namesfiles[0]}")
i=1
while [ $i -lt ${#namesfiles[@]} ]; do
  intersection=$(comm -12 <(echo "$intersection" | sort -u) "${namesfiles[$i]}")
  i=$((i + 1))
done
[ -n "$(cat "${namesfiles[@]}" 2>/dev/null)" ] && {
  echo
  echo "   deterministic (failed every run — real break, do not merge):"
  comm -12 <(echo "$intersection") "$TMPBASE/gate-names-union" | sed 's/^/     /'
  echo "   intermittent (failed some runs — flake candidates):"
  comm -23 "$TMPBASE/gate-names-union" <(echo "$intersection") | sed 's/^/     /'
}

# known-flake signature check (refMaps global reset under parallel goldens)
for r in "${runs[@]}"; do
  IFS='|' read -r st label log <<<"$r"
  if [ "$st" = fail ] \
     && grep -q -- '--- FAIL: TestGolden/typecheck' "$log" \
     && grep -q 'cannot copy map' "$log"; then
    echo "   note: $label — typecheck + 'cannot copy map' matches the known"
    echo "         refMaps-reset flake signature (TranspileDir resets the"
    echo "         package-global refMaps while parallel goldens translate;"
    echo "         fixed by per-Program state, W1 queue)."
  fi
done

echo
if [ $fail -eq 0 ]; then echo "GATE PASS"; else echo "GATE FAIL"; fi
exit $fail
