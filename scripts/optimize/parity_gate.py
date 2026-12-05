#!/usr/bin/env python3
"""parity_gate.py WORK... : pass/fail verdict on the Go-parity scripts'
normalized outputs (WORK/g.txt from Go, WORK/v.txt from V, as left by
scripts/picoclaw_{agent,gateway}/cmp.sh). Lines are compared as multisets, so
goroutine interleaving (message-tool notice vs tool_calls order) is not a
failure. The only other allowed difference is the known one: V has no
runtime.Caller, so a Go log line may carry one extra logger component word
after its level. Event ids are numbered in arrival order and are masked, and
so is the parent's iteration in agent.subturn.orphan events (the subagent
finishes during iteration 1 or 2 depending on timing, in Go as well).
Exit 1 and print the unexplained lines on any other difference."""
import collections, re, sys

LEVEL = re.compile(r'^(INF|ERR|WRN|DBG) [a-z_.]+ ')
EVT = re.compile(r'evt-\d+')


ORPHAN_ITER = re.compile(r'(agent\.subturn\.orphan.*) iteration=\d+')


def norm(l):
    l = EVT.sub('evt-N', l.rstrip('\n'))
    return ORPHAN_ITER.sub(r'\1 iteration=N', l)


def lines(p):
    return collections.Counter(norm(l) for l in open(p, errors='replace'))


bad = 0
for w in sys.argv[1:]:
    g, v = lines(w + '/g.txt'), lines(w + '/v.txt')
    go_only, v_only = g - v, v - g
    for l in list(go_only.elements()):
        short = LEVEL.sub(lambda m: m.group(1) + ' ', l, count=1)
        if short != l and v_only[short] > 0:
            v_only[short] -= 1
            go_only[l] -= 1
    left = [('go', l) for l in (+go_only).elements()] + [('v', l) for l in (+v_only).elements()]
    for side, l in left:
        print(f'{w}: only in {side}: {l[:200]}')
    bad += len(left)
print('PARITY OK' if bad == 0 else f'PARITY FAIL ({bad} lines)')
sys.exit(1 if bad else 0)
