#!/usr/bin/env python3
"""Append-only ledger of true evaluations and yardstick scores, plus the
Kendall tau fidelity test (docs/optimization-method.md).

  ledger.py add LEDGER LABEL SHA BENCH_FILE...   median of bench.sh runs -> true row
  ledger.py yard LEDGER LABEL YARDSTICK SCORE    yardstick score of a candidate
  ledger.py tau LEDGER YARDSTICK METRIC [NOISE] [YARD_NOISE_PCT]
                                                 fidelity of YARDSTICK vs METRIC (see tau_cmd)
  ledger.py verdict LEDGER LABEL 0|1 REASON...   retroactive correctness verdict
  ledger.py lineage LEDGER LABEL PARENT YARDSTICK candidate LABEL was derived
                                                 from PARENT and promoted to a
                                                 true eval on YARDSTICK's say-so
  ledger.py gains LEDGER METRIC [NOISE]          second fidelity view: share of
                                                 true evals that beat their parent

Rows are tab-separated: kind label sha_or_yardstick key=value...
"""
import collections, os, random, re, statistics, sys, itertools, time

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
        fields = ['true', label, sha, 'time=' + time.strftime('%Y-%m-%dT%H:%MZ', time.gmtime()), 'runs=%d' % len(runs),
                  'correct=' + os.environ.get('CORRECT', '?')]
        fields += ['%s=%g' % (k, v) for k, v in med.items()]
        append(ledger, fields)
        print('\t'.join(fields))
    elif cmd == 'yard':
        label, yard, score = sys.argv[3:6]
        append(ledger, ['yard', label, yard, 'score=' + score])
    elif cmd == 'verdict':
        # retroactive correctness verdict on a true row (append-only ledger)
        label, correct, reason = sys.argv[3], sys.argv[4], ' '.join(sys.argv[5:])
        append(ledger, ['verdict', label, '-', 'correct=' + correct, 'reason=' + reason.replace('\t', ' ')])
    elif cmd == 'lineage':
        label, parent, yard = sys.argv[3:6]
        append(ledger, ['lineage', label, yard, 'parent=' + parent])
    elif cmd == 'gains':
        gains_cmd(ledger, sys.argv[3], float(sys.argv[4]) if len(sys.argv) > 4 else 0.0)
    elif cmd == 'tau':
        tau_cmd(ledger, sys.argv[3:])


def tau_cmd(ledger, args):
    """tau YARDSTICK METRIC [NOISE] [YARD_NOISE_PCT]

    Fidelity of YARDSTICK against the true METRIC (lower is better for both).
    Candidates are the true rows of this code base (not the Go floor) that
    passed the correctness gate. A pair counts when its true difference is
    beyond NOISE. Validated needs all of:
      - at least 6 resolved pairs;
      - Kendall tau >= 0.5 with a one-sided permutation p < 0.05;
      - no false positive: a pair the yardstick scores as a gain larger than
        YARD_NOISE_PCT (default 5%) while the true difference is inside the
        noise. Such a pair is the proxy drift the test exists to catch, so it
        is counted, not skipped.
    Also printed: the gain rate, the share of truly evaluated candidates that
    beat every earlier candidate by more than NOISE."""
    yard, metric = args[0], args[1]
    noise = float(args[2]) if len(args) > 2 else 0.0
    ynoise = float(args[3]) / 100 if len(args) > 3 else 0.05
    r = rows(ledger)
    bad = {l for k, l, _, kv in r if k == 'verdict' and kv.get('correct') == '0'}
    bad |= {l for k, l, _, kv in r if k == 'true' and kv.get('correct') == '0'}
    order, true = [], {}
    for k, l, _, kv in r:
        if k == 'true' and metric in kv and not l.startswith('go-'):
            if l not in true:
                order.append(l)
            true[l] = float(kv[metric])
    ys = {l: float(kv['score']) for k, l, y, kv in r if k == 'yard' and y == yard}
    common = [l for l in order if l in ys and l not in bad]
    c = d = blind = fp = 0
    resolved = []
    for a, b in itertools.combinations(common, 2):
        dt, dy = true[a] - true[b], ys[a] - ys[b]
        claimed = abs(dy) > ynoise * max(abs(ys[a]), abs(ys[b]))
        if abs(dt) <= noise:
            if claimed:
                fp += 1
                print(f'  false positive: {a} vs {b}: yardstick {ys[a]:g} vs {ys[b]:g}, true {true[a]:g} vs {true[b]:g} (inside noise)')
            continue
        resolved.append((a, b))
        s = dt * dy
        c += s > 0
        d += s < 0
        blind += s == 0
    tau = (c - d) / len(resolved) if resolved else float('nan')
    p = perm_p(common, true, ys, resolved, tau) if resolved else float('nan')
    gains, best = 0, None
    for l in [l for l in order if l not in bad]:
        if best is not None and true[l] < best - noise:
            gains += 1
        best = true[l] if best is None else min(best, true[l])
    n_eval = max(len([l for l in order if l not in bad]) - 1, 0)
    ok = len(resolved) >= 6 and tau >= 0.5 and p < 0.05 and fp == 0
    why = [] if ok else [w for w, cond in (('fewer than 6 resolved pairs', len(resolved) < 6),
                                           ('tau < 0.5', not tau >= 0.5), ('p >= 0.05', not p < 0.05),
                                           (f'{fp} false positive(s)', fp > 0)) if cond]
    print(f'{yard} vs {metric}: n={len(common)} resolved={len(resolved)} blind={blind} false_pos={fp} '
          f'tau={tau:.2f} p={p:.3f} gain_rate={gains}/{n_eval} ' + ('validated' if ok else 'NOT validated: ' + ', '.join(why)))
    for l in common:
        print(f'  {l}: true={true[l]:g} yard={ys[l]:g}')
    for l in sorted(bad & set(ys)):
        print(f'  {l}: excluded (failed the correctness gate)')


def gains_cmd(ledger, metric, noise):
    """The paper's second view of proxy fidelity: of the candidates a
    yardstick promoted to a true eval, how many turned out to be real gains
    (true METRIC better than the parent's by more than NOISE). A candidate
    that failed the correctness gate counts as promoted and not a gain."""
    r = rows(ledger)
    bad = {l for k, l, _, kv in r if k in ('verdict', 'true') and kv.get('correct') == '0'}
    true = {l: float(kv[metric]) for k, l, _, kv in r if k == 'true' and metric in kv}
    per = collections.defaultdict(lambda: [0, 0])
    for k, l, y, kv in r:
        if k != 'lineage':
            continue
        p = kv['parent']
        per[y][0] += 1
        ok = l not in bad and l in true and p in true and true[l] < true[p] - noise
        per[y][1] += ok
        print(f'  {l} <- {p} via {y}: ' + ('gain' if ok else 'failed gate' if l in bad else 'no gain') +
              (f' ({true[p]:g} -> {true[l]:g})' if l in true and p in true else ''))
    tot = [sum(v[0] for v in per.values()), sum(v[1] for v in per.values())]
    for y, (n, g) in sorted(per.items()):
        print(f'{y}: {g}/{n} promoted candidates were gains')
    if tot[0]:
        print(f'all: {tot[1]}/{tot[0]} = {tot[1] / tot[0]:.0%} of true evals were gains')


def perm_p(cands, true, ys, resolved, tau_obs):
    """One-sided permutation p-value of tau over the resolved pairs: the
    yardstick scores are shuffled across candidates (exact up to 8)."""
    vals = [ys[l] for l in cands]
    idx = {l: i for i, l in enumerate(cands)}

    def tau_of(perm):
        c = d = 0
        for a, b in resolved:
            s = (true[a] - true[b]) * (perm[idx[a]] - perm[idx[b]])
            c += s > 0
            d += s < 0
        return (c - d) / len(resolved)
    if len(vals) <= 8:
        perms = list(itertools.permutations(vals))
    else:
        rnd = random.Random(1)
        perms = [rnd.sample(vals, len(vals)) for _ in range(20000)]
    return sum(tau_of(q) >= tau_obs - 1e-12 for q in perms) / len(perms)


if __name__ == '__main__':
    main()
