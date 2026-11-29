#!/usr/bin/env bash
# Generation determinism audit: transpile every golden program twice into
# private temp dirs and diff the generated .v trees byte-for-byte.
#
# A diff means go2v output depends on process state (Go map iteration order or
# worse) — a fleet-level bug even when all tests pass, because the failing
# generation only appears under some schedulers. Keep or restore byte
# stability before adding more language features.
#
# Usage:
#   scripts/determinism.sh            audit every golden program
#   scripts/determinism.sh [name...]  audit only the named programs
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

case "${1-}" in
  -h|--help)
    grep '^#' "$0" | sed -n '2,14p' | sed 's/^# \{0,1\}//'
    exit 0
    ;;
esac

names=("$@")
[ ${#names[@]} -eq 0 ] && mapfile -t names < <(all_names)

go build -o "$BIN" ./cmd/go2v || exit 1

fail=0
n=0
for name in "${names[@]}"; do
  d=testdata/golden/$name
  a="$TMPBASE/det/$name-a"
  b="$TMPBASE/det/$name-b"
  diffout="$TMPBASE/det/$name.diff"
  rm -rf "$a" "$b" "$diffout"
  if ! "$BIN" -q -o "$a" "$d" 2>"$TMPBASE/det/$name.err-a"; then ea=1; else ea=0; fi
  if ! "$BIN" -q -o "$b" "$d" 2>"$TMPBASE/det/$name.err-b"; then eb=1; else eb=0; fi
  if [ $ea -eq 1 ] && [ $eb -eq 1 ]; then
    # deterministic failure is a coverage problem, not a determinism one;
    # the gate reports it — here just note it and move on.
    echo "note $name: transpile fails in both passes (not a determinism issue)"
    continue
  fi
  if [ $ea -ne $eb ]; then
    echo "DIFF $name: transpile succeeded in one pass, failed in the other (nondeterministic)"
    fail=1
    n=$((n + 1))
    continue
  fi
  if diff -r "$a" "$b" > "$diffout" 2>&1; then
    echo "ok   $name"
    rm -rf "$a" "$b"
  else
    echo "DIFF $name: generated trees differ between passes — full diff: $diffout"
    head -${LINES_MAX:-12} "$diffout"
    fail=1
    n=$((n + 1))
    rm -rf "$a" "$b"
  fi
done

echo "--- ${#names[@]} programs audited, $n nondeterministic ---"
exit $fail
