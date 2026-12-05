#!/usr/bin/env python3
"""Append-only ledger of true evaluations and yardstick scores, plus the
Kendall tau fidelity test (docs/optimization-method.md).

  ledger.py add LEDGER LABEL SHA BENCH_FILE...   median of bench.sh runs -> true row
  ledger.py yard LEDGER LABEL YARDSTICK SCORE    yardstick score of a candidate
  ledger.py tau LEDGER YARDSTICK METRIC [NOISE]  fidelity of YARDSTICK vs METRIC

Rows are tab-separated: kind label sha_or_yardstick key=value...
"""
import re, statistics, sys, itertools, time

PATTERNS = {
    'startup_cpu_ms': r'startup \(version\):.*cpu_ms=([\d.]+)',
    'startup_rss_mb': r'startup \(version\):.*peak_rss_mb=([\d.]+)',
    'agent_cpu_ms': r'agent hi:.*cpu_ms=([\d.]+)',
    'agent_rss_mb': r'agent hi:.*peak_rss_mb=([\d.]+)',
    'idle_rss_mb': r'gateway idle rss_mb: ([\d.]+)',
    'ready_ms': r'gateway ready_ms: +(\d+)',
    'final_rss_mb': r'rss_mb after: +([\d.]+) +peak',
    'peak_rss_mb': r'peak_rss_mb: ([\d.]+) +threads',
    'threads': r'threads: (\d+)',
    'gw_cpu_s': r'cpu_s \(user\+sys\): +([\d.]+)',
}


def parse(path):
    txt = open(path).read()
    out = {}
    for k, p in PATTERNS.items():
        m = re.search(p, txt)
        if m:
            out[k] = float(m.group(1))
    return out


def rows(ledger):
    try:
        lines = open(ledger).read().splitlines()
    except FileNotFoundError:
        return []
    res = []
    for ln in lines:
        if not ln or ln.startswith('#'):
            continue
        f = ln.split('\t')
        kv = dict(x.split('=', 1) for x in f[3:])
        res.append((f[0], f[1], f[2], kv))
    return res


def append(ledger, fields):
    with open(ledger, 'a') as fh:
        fh.write('\t'.join(fields) + '\n')


def kendall(xs, ys):
    c = d = 0
    for (x1, y1), (x2, y2) in itertools.combinations(zip(xs, ys), 2):
        s = (x1 - x2) * (y1 - y2)
        c += s > 0
        d += s < 0
    return (c - d) / (c + d) if c + d else float('nan')


def main():
    cmd, ledger = sys.argv[1], sys.argv[2]
    if cmd == 'add':
        label, sha, files = sys.argv[3], sys.argv[4], sys.argv[5:]
        runs = [parse(f) for f in files]
        keys = sorted(set().union(*runs)) if runs else []
        med = {k: statistics.median([r[k] for r in runs if k in r]) for k in keys}
        fields = ['true', label, sha, 'time=' + time.strftime('%Y-%m-%dT%H:%MZ', time.gmtime()), 'runs=%d' % len(runs)]
        fields += ['%s=%g' % (k, v) for k, v in med.items()]
        append(ledger, fields)
        print('\t'.join(fields))
    elif cmd == 'yard':
        label, yard, score = sys.argv[3:6]
        append(ledger, ['yard', label, yard, 'score=' + score])
    elif cmd == 'tau':
        yard, metric = sys.argv[3], sys.argv[4]
        noise = float(sys.argv[5]) if len(sys.argv) > 5 else 0.0
        r = rows(ledger)
        true = {l: float(kv[metric]) for k, l, _, kv in r if k == 'true' and metric in kv}
        ys = {l: float(kv['score']) for k, l, y, kv in r if k == 'yard' and y == yard}
        # the Go build is the floor, not a candidate of this code base
        common = sorted(l for l in set(true) & set(ys) if not l.startswith('go-'))
        # drop pairs whose true difference is inside the noise floor
        c = d = blind = 0
        for a, b in itertools.combinations(common, 2):
            dt = true[a] - true[b]
            if abs(dt) <= noise:
                continue
            s = dt * (ys[a] - ys[b])
            c += s > 0
            d += s < 0
            blind += s == 0  # the yardstick does not see this change at all
        tau = (c - d) / (c + d) if c + d else float('nan')
        verdict = 'validated' if c + d >= 2 and tau >= 0.5 else ('too few pairs' if c + d < 2 else 'drifted')
        print(f'{yard} vs {metric}: n={len(common)} pairs={c + d} blind={blind} tau={tau:.2f} {verdict}')
        for l in common:
            print(f'  {l}: true={true[l]:g} yard={ys[l]:g}')


if __name__ == '__main__':
    main()
