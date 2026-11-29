#!/usr/bin/env bash
# Self-host scorecard (milestone-2 frontier tracker): go2v transpiles its own
# source, then V compiles the output. Run after every dev/zai sync; report
# transpile exit, V-compile exit, last error line and distinct error files.
#
# Regression watcher: the previous round's fields are persisted under
# scripts/.tmp/ (gitignored) and diffed on each run, flagging both progress
# (frontier moved, errors resolved) and regressions (new error files, stage
# going OK -> FAIL), followed by a one-line trend. Delete
# scripts/.tmp/selfhost-prev.txt to re-baseline.
#
# Usage: scripts/selfhost_scorecard.sh   (scratch under .tmp/ and
#                                         scripts/.tmp/, both gitignored)
set -u
cd "$(dirname "$0")/.."
mkdir -p .tmp scripts/.tmp
# Keep V's transient build temp off the shared tmpfs (same hardening as
# gate.sh/golden.sh).
export TMPDIR="${TMPDIR:-$PWD/scripts/.tmp/tmp}"
mkdir -p "$TMPDIR"
V=${V:-v}
PREV=scripts/.tmp/selfhost-prev.txt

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
fi

vrc=0
( cd .tmp/selfout && "$V" -enable-globals . ) >.tmp/self-vbuild.log 2>&1 || vrc=$?
errlines=$(grep -E ': error:|cannot |unknown |not found ' .tmp/self-vbuild.log || true)
if [ $vrc -eq 0 ]; then
  echo "   V compile (.tmp/selfout): OK"
  lasterr=""
  errfiles_txt=""
else
  echo "   V compile (.tmp/selfout): FAIL (exit $vrc)"
  lasterr=$(echo "$errlines" | grep ': error:' | tail -1)
  # Normalize volatile temp paths in cc backend errors so the watcher compares
  # substance, not the randomly-named build dir.
  lasterr=$(echo "$lasterr" | sed 's#^\(cc\): .*/\(v_[0-9]*\)/#cc: <TMP>/\2/#; s#selfout\.[A-Z0-9]*\.tmp\.c#selfout.<HASH>.tmp.c#')
  [ -z "$lasterr" ] && lasterr=$(echo "$errlines" | grep ': error:' | tail -1)
  [ -z "$lasterr" ] && lasterr=$(tail -1 .tmp/self-vbuild.log)
  echo "   last error line: $lasterr"
  echo "$errlines" | grep -oE '^[^ :]+\.v:[0-9]+' | cut -d: -f1 | sort -u > .tmp/self-errfiles.txt
  errfiles_txt=$(tr '\n' ' ' < .tmp/self-errfiles.txt | sed 's/ $//')
  echo "   distinct error files: $(wc -l < .tmp/self-errfiles.txt)"
  sed 's/^/     /' .tmp/self-errfiles.txt
fi

# ---- regression watcher: diff against the previous round ----
cur_state="commit=$(git rev-parse --short HEAD 2>/dev/null || echo '?')
transpile=$([ $transpile_rc -eq 0 ] && echo OK || echo FAIL)
vcompile=$([ $vrc -eq 0 ] && echo OK || echo FAIL)
lasterr=$lasterr
errfiles=$errfiles_txt"

trend="trend: no previous state — baseline recorded"
if [ -f "$PREV" ]; then
  p_transpile=$(sed -n 's/^transpile=//p' "$PREV")
  p_vcompile=$(sed -n 's/^vcompile=//p' "$PREV")
  p_lasterr=$(sed -n 's/^lasterr=//p' "$PREV")
  p_files=$(sed -n 's/^errfiles=//p' "$PREV")
  c_status=$([ $vrc -eq 0 ] && echo OK || echo FAIL)
  new_files=$(comm -13 <(echo "$p_files" | tr ' ' '\n' | grep . | sort -u) \
                       <(echo "$errfiles_txt" | tr ' ' '\n' | grep . | sort -u))
  gone_files=$(comm -23 <(echo "$p_files" | tr ' ' '\n' | grep . | sort -u) \
                        <(echo "$errfiles_txt" | tr ' ' '\n' | grep . | sort -u))
  if [ "$p_transpile" = OK ] && [ $transpile_rc -ne 0 ]; then
    trend="trend: REGRESS — transpile went OK -> FAIL this round"
  elif [ "$p_transpile" = FAIL ] && [ $transpile_rc -eq 0 ]; then
    trend="trend: PROGRESS — transpile now succeeds"
  elif [ "$p_vcompile" = OK ] && [ $vrc -ne 0 ]; then
    trend="trend: REGRESS — V compile went OK -> FAIL this round"
  elif [ "$p_vcompile" = FAIL ] && [ $vrc -eq 0 ]; then
    trend="trend: PROGRESS — V compile of selfout now passes (milestone-2 step)"
  elif [ "$p_lasterr" = "$lasterr" ] && [ -z "$new_files" ] && [ -z "$gone_files" ]; then
    trend="trend: no change — frontier unchanged (${errfiles_txt:-none})"
  else
    parts=""
    [ -n "$gone_files" ] && parts+="resolved: $(echo $gone_files | tr '\n' ' ')"
    [ -n "$new_files" ] && parts+="${parts:+; }new: $(echo $new_files | tr '\n' ' ')"
    trend="trend: FRONTIER MOVED — ${parts:-last error changed}${lasterr:+; now: $lasterr}"
  fi
  echo "   prev round: commit $(sed -n 's/^commit=//p' "$PREV"), vcompile $p_vcompile, frontier: ${p_lasterr:-clean}"
fi
echo "   $trend"
echo "$cur_state" > "$PREV"
exit $vrc
