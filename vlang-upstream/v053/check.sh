#!/bin/bash
# usage: check.sh <path-to-v> [NN]  -- runs the V 0.5.3 repros (all, or one by number)
V=${1:?usage: check.sh <v> [NN]}; only=$2
cd "$(dirname "$0")/repros" || exit 1
export V_C_ERROR_BUG_REPORT_DISABLED=1
run() { echo "=== $1"; shift; "$@" 2>&1 | grep -v '^\s*$' | head -8; }
for f in 0[1-6]-*.v; do
  n=${f:0:2}; [ -n "$only" ] && [ "$only" != "$n" ] && continue
  run "$f" "$V" -w run "$f"
done
if [ -z "$only" ] || [ "$only" = 07 ]; then
  echo "=== 07 (expect unit_N.c files listed)"
  (cd 07-parallel-cc-quoted-include && VJOBS=2 "$V" -w -parallel-cc -showcc -o /tmp/v053_07 . 2>&1 | grep -oE 'unit_[0-9]+\.c' | sort -u | tr '\n' ' '; echo)
fi
T=$(mktemp -d)
if [ -z "$only" ] || [ "$only" = 08 ]; then
  echo "=== 08 (interface == lowering vs nesting depth)"
  for k in 3 4 5 6; do (cd $T && python3 "$OLDPWD/08-iface-eq-gen.py" $k 4 && "$V" -w -o eq.c eq_$k.v && echo "depth $k: $(wc -c < eq.c) bytes of C, $(grep -c iface_eq_payload eq.c) iface_eq temps"); done
fi
if [ -z "$only" ] || [ "$only" = 09 ]; then
  echo "=== 09 (error types without str(), compile time)"
  for n in 400 800 1600; do (cd $T && python3 "$OLDPWD/09-ierror-str-gen.py" $n && s=$(date +%s.%N) && "$V" -w -o e.c e_$n.v && echo "$n error types: $(echo "$(date +%s.%N)-$s" | bc) s"); done
fi
rm -rf $T
