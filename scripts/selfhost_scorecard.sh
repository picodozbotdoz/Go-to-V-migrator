#!/usr/bin/env bash
# Self-host scorecard (milestone-2 frontier tracker): go2v transpiles its own
# source, then V compiles the output. Run after every dev/zai sync; report
# transpile exit, V-compile exit, last error line and distinct error files.
# Usage: scripts/selfhost_scorecard.sh   (writes scratch under .tmp/, gitignored)
set -u
cd "$(dirname "$0")/.."
mkdir -p .tmp
V=${V:-v}

echo "== self-host scorecard =="
echo "   commit: $(git rev-parse --short HEAD 2>/dev/null || echo '?')"

if ! go build -o .tmp/go2v ./cmd/go2v; then
  echo "   go build: FAIL"
  exit 1
fi

transpile_rc=0
.tmp/go2v -q -o .tmp/selfout ./cmd/go2v >.tmp/self-transpile.log 2>&1 || transpile_rc=$?
if [ $transpile_rc -eq 0 ]; then
  echo "   transpile (go2v -> .tmp/selfout): OK"
else
  echo "   transpile (go2v -> .tmp/selfout): FAIL (exit $transpile_rc)"
  tail -3 .tmp/self-transpile.log | sed 's/^/     | /'
  exit 1
fi

vrc=0
( cd .tmp/selfout && "$V" -enable-globals . ) >.tmp/self-vbuild.log 2>&1 || vrc=$?
errlines=$(grep -E ': error:|cannot |unknown |not found ' .tmp/self-vbuild.log || true)
if [ $vrc -eq 0 ]; then
  echo "   V compile (.tmp/selfout): OK"
else
  echo "   V compile (.tmp/selfout): FAIL (exit $vrc)"
  last=$(echo "$errlines" | grep ': error:' | tail -1)
  [ -z "$last" ] && last=$(echo "$errlines" | tail -1)
  [ -z "$last" ] && last=$(tail -1 .tmp/self-vbuild.log)
  echo "   last error line: $last"
  echo "$errlines" | grep -oE '^[^ :]+\.v:[0-9]+' | cut -d: -f1 | sort -u > .tmp/self-errfiles.txt
  n=$(wc -l < .tmp/self-errfiles.txt)
  echo "   distinct error files: $n"
  sed 's/^/     /' .tmp/self-errfiles.txt
fi
exit $vrc
