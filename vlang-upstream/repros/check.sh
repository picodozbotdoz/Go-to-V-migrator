#!/bin/sh
# Runs every repro with the given V (default: v on PATH) and prints its output.
# Usage: ./check.sh [/path/to/v] [NN ...]
V=${1:-v}
[ $# -gt 0 ] && shift
export V_C_ERROR_BUG_REPORT_DISABLED=1
cd "$(dirname "$0")"
"$V" version
for r in [0-9][0-9]-*; do
	n=${r%%-*}
	if [ $# -gt 0 ]; then case " $* " in *" $n "*) ;; *) continue ;; esac; fi
	echo "=== $r"
	case "$r" in
	05-*) "$V" -o /tmp/vrepro05.c "$r" >/dev/null 2>&1 &&
		awk '/^struct (main__)?ReadCloser \{/,/^};/' /tmp/vrepro05.c ;;
	22-*) sh "$r/gen.sh" && { "$V" -o /tmp/vrepro22.c "$r/main.v" >/tmp/vrepro22.log 2>&1; echo "rc=$?"; head -1 /tmp/vrepro22.log; } ;;
	*) if [ -d "$r" ]; then (cd "$r" && "$V" -enable-globals run . 2>&1); else "$V" -enable-globals run "$r" 2>&1; fi | head -12 ;;
	esac
done
