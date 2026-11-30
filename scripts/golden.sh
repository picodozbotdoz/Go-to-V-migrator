#!/usr/bin/env bash
# Golden-test loop: transpile testdata/golden/<name>, run the V output, diff against `go run`.
#
# Usage:
#   scripts/golden.sh [name...]     named programs, classic ok/FAIL output
#   scripts/golden.sh               no args: list all golden program names, run nothing
#   scripts/golden.sh --quick       every program: one build, PASS/FAIL table, non-zero exit on failure
#   scripts/golden.sh --quick a b   table over just the named programs
# Env:
#   V         path to the V compiler (default: `v` on PATH)
#   LINES_MAX diff/error lines shown per failure (default: 12)
#
# All scratch state (built binary, transpiler output, V cache) lives in
# scripts/.tmp/ of THIS worktree, so concurrent runs from different
# worktrees never clobber each other.
set -u
V=${V:-v}
cd "$(dirname "$0")/.."
TMPBASE="$PWD/scripts/.tmp"
mkdir -p "$TMPBASE/out"
BIN="$TMPBASE/go2v-bin"
ERR="$TMPBASE/go2v-err"
VERR="$TMPBASE/go2v-verr"
export VCACHE="${VCACHE:-$TMPBASE/vcache}"
# never let V upload generated C to bugs.vlang.io on a C compiler error
export V_C_ERROR_BUG_REPORT_DISABLED=1
# V's transient build temp follows TMPDIR — keep it on root disk, off the
# shared tmpfs (2GB /tmp overflowed under 10 concurrent agents).
export TMPDIR="${TMPDIR:-$TMPBASE/tmp}"
mkdir -p "$TMPDIR"

all_names() {
  local d
  for d in testdata/golden/*; do
    [ -d "$d" ] && basename "$d"
  done
}

case "${1-}" in
  -h|--help)
    grep '^#' "$0" | sed -n '2,12p' | sed 's/^# \{0,1\}//'
    exit 0
    ;;
esac

if [ $# -eq 0 ]; then
  all_names
  exit 0
fi

quick=0
names=("$@")
if [ "$1" = "--quick" ]; then
  quick=1
  shift
  if [ $# -gt 0 ]; then names=("$@"); else mapfile -t names < <(all_names); fi
fi

go build -o "$BIN" ./cmd/go2v || exit 1

# run_one <name>: transpile + run + diff. Sets REASON="" on pass, else the
# failure kind (transpile|v|output); diagnostics go to $DIAG (fd number).
REASON=""
DIAG=1
run_one() {
  local n=$1
  local d=testdata/golden/$n out="$TMPBASE/out/$n"
  REASON=""
  rm -rf "$out"; mkdir -p "$out"
  if ! "$BIN" -q -o "$out" "$d" 2>"$ERR"; then
    REASON=transpile
    echo "FAIL $n (transpile)" >&$DIAG
    head -5 "$ERR" >&$DIAG
    return
  fi
  local want got
  want=$(cd "$d" && go run . 2>&1)
  got=$(cd "$out" && "$V" -enable-globals -w run . 2>"$VERR")
  if [ $? -ne 0 ]; then
    REASON=v
    echo "FAIL $n (v)" >&$DIAG
    grep -E 'error:|^\s+[0-9]+ \|' "$VERR" | grep -A1 error: | head -${LINES_MAX:-12} >&$DIAG
    return
  fi
  if [ "$want" != "$got" ]; then
    REASON=output
    echo "FAIL $n (output)" >&$DIAG
    diff <(echo "$want") <(echo "$got") | head -${LINES_MAX:-12} >&$DIAG
  fi
}

fail=0
if [ $quick -eq 1 ]; then
  DIAG=2
  t0=$SECONDS
  rows=()
  for n in "${names[@]}"; do
    ts=$SECONDS
    run_one "$n"
    dt=$((SECONDS - ts))
    if [ -z "$REASON" ]; then
      rows+=("$(printf 'PASS  %5ds  %s' "$dt" "$n")")
    else
      rows+=("$(printf 'FAIL  %5ds  %s (%s)' "$dt" "$n" "$REASON")")
      fail=1
    fi
  done
  printf '%s\n' "${rows[@]}"
  pass=$((${#names[@]} - $(printf '%s\n' "${rows[@]}" | grep -c '^FAIL') ))
  echo "--- ${#names[@]} programs: $pass pass, $((${#names[@]} - pass)) fail, $((SECONDS - t0))s ---" >&2
else
  for n in "${names[@]}"; do
    run_one "$n"
    case "$REASON" in
      "")        echo "ok   $n" ;;
      transpile) fail=1 ;;
      v)         fail=1 ;;
      output)    fail=1 ;;
    esac
  done
fi
exit $fail
