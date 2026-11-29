#!/usr/bin/env bash
# Fleet status one-pager — the orchestrator's standing per-merge-wave command.
#
# Fast suite signal: ONE forced `go test -count=1 -v ./transpiler/` run (unit
# tests + every golden subtest on the serial harness) with fail/skip summary.
# NOT the full two-run gate — `scripts/gate.sh` stays the deep pre-merge
# check; this is the quick per-wave verdict. Also runs the self-host
# scorecard for the milestone-2 frontier and its trend line.
#
# Budget: ~2.5 min (suite ~100s + scorecard ~30s). Exit non-zero only when
# the suite FAILs or any test SKIPs; the scorecard is informational while
# milestone 2 is in progress (its trend line carries the signal).
set -u
V=${V:-v}
export V
cd "$(dirname "$0")/.."
TMPBASE="$PWD/scripts/.tmp"
mkdir -p "$TMPBASE"

echo "== fleet status =="
echo "   commit:     $(git rev-parse --short HEAD) $(git log -1 --format=%s | cut -c1-70)"
echo "   last merge: $(git log -1 --format='%h %s' --merges | cut -c1-70)"
echo "   go: $(go version 2>/dev/null | awk '{print $3}')   V: $("$V" version 2>/dev/null || echo 'MISSING')"
echo "   golden programs: $(for d in testdata/golden/*; do [ -d "$d" ] && basename "$d"; done | wc -l | tr -d ' ')"

t0=$SECONDS
log="$TMPBASE/status-test.log"
verdict=PASS
if ! go test -count=1 -v ./transpiler/ >"$log" 2>&1; then
  verdict=FAIL
fi
fails=$(grep -c -- '--- FAIL' "$log")
skips=$(grep -c -- '--- SKIP' "$log")
echo "   suite (1 forced run, $((SECONDS - t0))s): $verdict  fails=$fails skips=$skips"
if [ "$fails" -gt 0 ]; then
  echo "   failing subtests:"
  grep -- '--- FAIL' "$log" | sed 's/.*--- FAIL: /     /; s/ ([0-9.]*s)$//' | sort -u | head -12
fi
if [ "$skips" -gt 0 ]; then
  echo "   SKIPPED (tests must run):"
  grep -- '--- SKIP' "$log" | sed 's/^/     /' | head -12
fi

echo "   -- self-host scorecard --"
scripts/selfhost_scorecard.sh | grep -E 'transpile \(go2v|V compile \(|last error line|distinct error files|trend:|prev round|^     [a-z]' | sed 's/^/   /'

rc=0
[ "$verdict" != PASS ] && rc=1
[ "$skips" -gt 0 ] && rc=1
exit $rc
