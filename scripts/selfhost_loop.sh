#!/usr/bin/env bash
# Self-hosting golden loop (not wired into any gate yet): byte-diff the V
# output of the self-hosted go2v against the reference (Go-built)
# go2v for golden programs.
#
# Usage:
#   scripts/selfhost_loop.sh SELFHOST_BIN                # all goldens
#   scripts/selfhost_loop.sh SELFHOST_BIN --only a b ... # named subset
# Env:
#   V         path to the V compiler (default: `v` on PATH)
#   LINES_MAX diff/error lines shown per failure (default: 12)
#
# Scratch state lives in scripts/.tmp/selfhost/ of this worktree; TMPDIR
# follows the root-disk default so V's transient build files stay off the shared
# tmpfs. Exits non-zero on any diff.
#
# The self-hosted binary resolves its go:embed tree from
# .go2v_data/transpiler/vlib relative to the CURRENT WORKING DIRECTORY
# (the reference binary materializes it into its output dir at transpile
# time). Set GO2V_DATA to a prepared .go2v_data directory (e.g. the one
# inside your self-transpile output) and the loop links it at the repo
# root for the duration of the run.
set -u
V=${V:-v}
cd "$(dirname "$0")/.."
TMPBASE="$PWD/scripts/.tmp/selfhost"
export VCACHE="${VCACHE:-$TMPBASE/vcache}"
# never let V upload generated C to bugs.vlang.io on a C compiler error
export V_C_ERROR_BUG_REPORT_DISABLED=1
export TMPDIR="${TMPDIR:-$TMPBASE/tmp}"
mkdir -p "$TMPBASE/out-self" "$TMPBASE/out-ref" "$TMPBASE/tmp"

DATA_LINK="$PWD/.go2v_data"
cleanup_data() {
  if [ -L "$DATA_LINK" ]; then
    rm -f "$DATA_LINK"
  fi
}
if [ -n "${GO2V_DATA:-}" ] && [ -d "${GO2V_DATA}" ] && [ ! -e "$DATA_LINK" ]; then
  ln -s "$(cd "$GO2V_DATA" && pwd)" "$DATA_LINK"
  trap cleanup_data EXIT
fi

SELF=${1:-}
case "$SELF" in ""|--only) echo "usage: $0 SELFHOST_BIN [--only name...]" >&2; exit 2 ;; esac
[ -x "$SELF" ] || { echo "not executable: $SELF" >&2; exit 2; }
shift
only=0
if [ "${1-}" = "--only" ]; then
  only=1
  shift
fi
names=("$@")
if [ $only -eq 1 ] && [ ${#names[@]} -eq 0 ]; then
  echo "--only needs at least one program name" >&2
  exit 2
fi
if [ ${#names[@]} -eq 0 ]; then
  names=()
  for d in testdata/golden/*; do
    [ -d "$d" ] && names+=("$(basename "$d")")
  done
fi

# Reference binary: fresh from source, so both sides track the same tip.
REF="$TMPBASE/go2v-ref"
go build -o "$REF" ./cmd/go2v || exit 1

transpile() { # transpile <bin> <golden-dir> <out-dir>
  rm -rf "$3"
  mkdir -p "$3"
  "$1" -q -o "$3" "$2" 2>"$TMPBASE/err"
}

fail=0
rows=()
t0=$SECONDS
for n in ${names[@]+"${names[@]}"}; do
  d="testdata/golden/$n"
  so="$TMPBASE/out-self/$n"
  ro="$TMPBASE/out-ref/$n"
  reason=""
  if [ ! -d "$d" ]; then
    reason="no such golden"
  elif ! transpile "$SELF" "$d" "$so"; then
    reason="self transpile"
  elif ! transpile "$REF" "$d" "$ro"; then
    reason="ref transpile"
  elif ! diff -r -q "$ro" "$so" >"$TMPBASE/diff" 2>&1; then
    reason="diff"
  fi
  if [ -n "$reason" ]; then
    fail=1
    rows+=("FAIL  $n ($reason)")
    echo "--- $n ($reason) ---" >&2
    head -"${LINES_MAX:-12}" "$TMPBASE/diff" 2>/dev/null >&2
    head -"${LINES_MAX:-12}" "$TMPBASE/err" 2>/dev/null >&2
  else
    rows+=("PASS  $n")
  fi
done

printf '%s\n' "${rows[@]}" | sort -k2
pass=$(printf '%s\n' "${rows[@]}" | grep -c '^PASS')
echo "--- selfhost loop: $(( ${#rows[@]} - pass ))/${#rows[@]} differ from reference, $(( SECONDS - t0 ))s ---" >&2
exit $fail
