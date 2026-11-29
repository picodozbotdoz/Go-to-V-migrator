#!/usr/bin/env bash
# Generation determinism audit: transpile every golden program N times into
# private temp dirs and diff the generated .v trees byte-for-byte.
#
# A diff means go2v output depends on process state (Go map iteration order or
# worse) — a fleet-level bug even when all tests pass, because the failing
# generation only appears under some schedulers. Keep or restore byte
# stability before adding more language features.
#
# Usage:
#   scripts/determinism.sh                     audit every golden program, 2 passes
#   scripts/determinism.sh [name...]           audit only the named programs
#   scripts/determinism.sh --passes 5 [name..] N independent passes (default 2;
#                                              each pass is a separate go2v
#                                              process, so map-order seeds differ)
# Exit non-zero if any program transpiles differently across passes.
set -u
cd "$(dirname "$0")/.."
TMPBASE="$PWD/scripts/.tmp"
mkdir -p "$TMPBASE/det"
BIN="$TMPBASE/go2v-bin"

all_names() {
  local d
  for d in testdata/golden/*; do
    [ -d "$d" ] && basename "$d"
  done
}

passes=2
names=()
while [ $# -gt 0 ]; do
  case "$1" in
    --passes)
      shift
      passes=${1:-}
      ;;
    --passes=*)
      passes=${1#*=}
      ;;
    -h|--help)
      grep '^#' "$0" | sed -n '2,18p' | sed 's/^# \{0,1\}//'
      exit 0
      ;;
    -*)
      echo "determinism.sh: unknown arg $1" >&2
      exit 2
      ;;
    *)
      names+=("$1")
      ;;
  esac
  shift
done
case "$passes" in
  ''|*[!0-9]*|0) echo "determinism.sh: --passes needs a number >= 1" >&2; exit 2 ;;
esac
[ ${#names[@]} -eq 0 ] && mapfile -t names < <(all_names)

go build -o "$BIN" ./cmd/go2v || exit 1

fail=0
bad=0
for name in "${names[@]}"; do
  d=testdata/golden/$name
  diffout="$TMPBASE/det/$name.diff"
  rm -rf "$diffout" "$TMPBASE/det/$name-p"*
  refdir=""
  refpass=0
  errpasses=0
  nondet=0
  for p in $(seq 1 "$passes"); do
    dir="$TMPBASE/det/$name-p$p"
    if ! "$BIN" -q -o "$dir" "$d" 2>"$TMPBASE/det/$name.err-p$p"; then
      errpasses=$((errpasses + 1))
      continue
    fi
    if [ -z "$refdir" ]; then
      refdir="$dir"
      refpass=$p
      continue
    fi
    if ! diff -r "$refdir" "$dir" > "$diffout" 2>&1; then
      echo "DIFF $name: pass $p differs from pass $refpass — full diff: $diffout"
      head -${LINES_MAX:-12} "$diffout"
      nondet=1
      break
    fi
  done
  if [ $nondet -eq 1 ]; then
    fail=1
    bad=$((bad + 1))
  elif [ $errpasses -eq "$passes" ]; then
    # deterministic failure is a coverage problem, not a determinism one;
    # the gate reports it — here just note it and move on.
    echo "note $name: transpile fails in all $passes passes (not a determinism issue)"
  elif [ $errpasses -gt 0 ]; then
    echo "DIFF $name: transpile failed in $errpasses of $passes passes (nondeterministic)"
    fail=1
    bad=$((bad + 1))
  else
    echo "ok   $name ($passes passes)"
  fi
  rm -rf "$TMPBASE/det/$name-p"*
done

echo "--- ${#names[@]} programs audited x$passes passes, $bad nondeterministic ---"
exit $fail
