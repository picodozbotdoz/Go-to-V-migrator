# Autonomous optimization method for go2v

This is how we optimize the code that go2v generates. It is adapted from
DuoDiscover ("autonomous codebase optimization", arXiv 2610.17184, and the
Antigravity blog post about it). The core idea stays the same. Edits are
scored by a fast local proxy (a *yardstick*) that is built together with the
*target* it measures. Every milestone is confirmed by a slow clean-room
evaluation, and each yardstick is re-tested for rank fidelity against that
evaluation so a drifting proxy cannot leak a false win.

## Why this repo needs it

The true objective is the picoclaw V-vs-Go benchmark
(`scripts/picoclaw_bench/bench.sh`). One true evaluation costs:

- re-transpiling picoclaw: ~3 min
- the pico-only gcc build (`scripts/gcc_build/build.sh`): ~35 min on a 4-core, 15 GB machine, with swap
- running the bench: ~3 min

That is about 40 minutes per data point, so blind edit-and-measure gets only a
few iterations per session. Correctness gates (goldens, Go parity, self-host)
cost another 3 to 60 minutes.

## Roles and how we map them

| DuoDiscover role | Here |
|---|---|
| Sentinel (contract, baseline, noise) | This document: the objective is gateway CPU and RSS of the pico-only picoclaw build, the noise floors are 0.5 s CPU and 1 thread, and the baseline is `main` built from scratch. |
| Workers (own branch, profile, own yardstick) | One target per work item, on its own git branch. Run one after another, not in parallel: a single 15 GB machine cannot hold two picoclaw builds at once (V check alone takes 11 GB). |
| Orchestrator / Combiner | The thread's main session: picks the next target from the headroom table, merges confirmed wins that compose, and re-checks the combination with the true eval. |
| Critic (anti-gaming) | Review of each diff before the true eval. It must not special-case the bench (for example the mock LLM, the `bench message` text, or the session ids), and the goldens and parity checks must stay unchanged. A self-review adds little; the guarantee is the correctness gate inside the true eval. |
| Evaluator (sole ledger writer) | `scripts/optimize/true_eval.sh`: a clean worktree at the candidate commit, a fresh go2v build, a full re-transpile, a gcc build, the goldens of that revision, the agent and gateway Go-parity runs (`parity_gate.py`), then bench.sh repeated 3 times. It reports the median, appended to `docs/optimization-ledger.tsv` with `correct=1`, or `correct=0` when a gate failed: such a candidate scores ⊥ and is left out of fidelity tests. Workers never edit the ledger by hand. |
| Victory auditor | Before the PR: goldens (`go test ./transpiler/`), agent and gateway parity (`scripts/picoclaw_agent/cmp.sh`, `scripts/picoclaw_gateway/cmp.sh`), and one more true eval from scratch. |

## Targets: profile, then headroom

1. Profile the V gateway under bench load: gdb stack sampling (poor man's
   profiler), callgrind on short runs, and thread and allocation counts.
2. For each hot region, estimate its share of the cost and its *headroom*: the
   gap to Go's cost for the same work. Go is our analytical floor, the
   counterpart of the roofline in the paper.
3. Pick a target only if a faithful yardstick can be built for it. A target
   the yardstick cannot see is not worth climbing.

## Yardsticks

A yardstick is a small Go program in `scripts/optimize/yardsticks/<name>/`.
It reproduces one hot path (for example timers, JSON message encode/decode,
fmt, channels with select, or goroutine spawn). It is transpiled with the
current go2v and built with the same gcc flags and GC-closure patch as the
real build. Its output is checked against `go run` (the local correctness
check), and it prints CPU ms, RSS and thread count. It must:

- build and run in under 2 minutes, at least 20x faster than a true eval;
- have a measured noise floor: 5 runs on the unchanged baseline, reported as the coefficient of variation;
- rank candidates in the same order as the true eval. Absolute scale does not matter.

## Fidelity tests

Each time a true eval lands, we pair it with the yardstick score of the same
candidate (`scripts/optimize/ledger.py tau`). Only candidates that passed the
correctness gate count, and the yardstick is tested against the objective it
is meant to move, never a side metric it happens to see. A pair is resolved
when its true difference is beyond the noise floor. The yardstick is
*validated* only when all of these hold:

- at least 6 resolved pairs;
- Kendall tau of 0.5 or more, with a one-sided permutation test p < 0.05
  (yardstick scores shuffled across candidates);
- no false positive: a pair where the yardstick claims a gain beyond its own
  noise (5% by default) while the true difference is inside the noise. Such
  a pair is counted, not skipped: it is the drift the test exists to catch.

Tied yardstick scores on a resolved pair count against tau (blind). The tool
also prints the gain rate, the share of true evals that beat every earlier
candidate. A drifted yardstick is rebuilt in place (keeping the branch and its
lessons), or the target is narrowed.

## Loop

```
profile -> pick target + build yardstick -> fast loop (edit go2v/vlib, run
yardstick + affected goldens, keep wins above noise, revert losses)
-> milestone -> critic review -> clean-room true eval -> fidelity test
-> promote (combine with earlier wins) or rebuild yardstick -> next target
```

Pacing: after each milestone (a confirmed true eval, a PR), pause for 2
minutes before resuming.

## What we change from the paper

- **Sequential workers.** Memory, not agent count, is the bottleneck.
  The paper also finds that fast feedback matters more than the number of agents.
- **Go is the floor.** Every target's headroom is measured against the Go
  build of the same picoclaw commit (bbf6893).
- **Correctness is part of the score.** A candidate that changes any golden
  output or Go-parity transcript scores zero, whatever its speed.
- **Small fidelity sets.** We have only a few true evals per session, so tau
  is computed over all ledger points of a yardstick, including deliberately
  reverted (negative) variants, to give enough pairs.

## First run (2026-12-05)

Every number below comes from a clean-room true eval in
`docs/optimization-ledger.tsv`: the median of 3 bench runs of the pico-only
build. c1 and c6 reuse an earlier build's C, changed only by a C post-pass or
a relinked object.

| | base | c1 | c2 | c4 | c6-fixed (final) | Go |
|---|---|---|---|---|---|---|
| gateway CPU, 600 replies (s) | 29.5 | 15.0 | 15.2 | 14.0 | **11.8** | 11.8 |
| gateway idle RSS (MB) | 59 | 59 | 60 | 52.5 | **36.2** | 24.8 |
| gateway RSS after load (MB) | 110 | 111 | 111 | 106 | **89** | 29 |
| threads | 40 | 40 | 27 | 27 | **27** | 11 |
| agent one-shot CPU (ms) | 80 | 48 | 50 | 54 | **52** | 27 |
| `version` CPU (ms) | 32 | 32 | 29 | 33 | **30** | 10 |

The final audit, the Go-parity scripts (`scripts/picoclaw_gateway/cmp.sh`
and `scripts/picoclaw_agent/cmp.sh`), caught a bug in the first version of
`typeidx.py`. V's chain for `any` tests `int` twice (returning 8, then 28),
and the first match wins. The table had kept the last match, so picoclaw
loaded 0 tools. c1 to c6 carry that bug. c6-fixed is the same build with the
duplicate dropped: parity is back to the known diffs, and the numbers barely
moved (the bench's mock turns do not call tools). This is the case the
clean-room gate exists for: no yardstick looked at outputs beyond its own
program.

Targets, in the order the profile ranked them:

1. **c1: type-index tables** (`scripts/gcc_build/typeidx.py`). V lowers
   `x.type_idx()` on an interface to a chain of compares over every
   implementer: about 9,700 for `any` in picoclaw, built at -O0. The pass
   rewrites each chain as an array lookup. This halved gateway CPU.
2. **c2: timers** (`vlib/go_time`). All timers and tickers now share one
   scheduler thread with a deadline heap, and Stop removes a timer from the
   heap. Before, each timer had its own sleeping thread. Threads went from 40
   to 27; CPU did not change, which the timers yardstick could not show
   (see below).
3. **c4: memory and startup**. `drop_init.c` drops the code pages that only
   ran once (MADV_DONTNEED), right after the package inits and again 2 s
   later. `any` equality reads the type index once, and the reflect registry
   is an array with a lazily built by-name index.
4. **c5/c6: session history**. Callgrind showed that 40% of each reply
   re-reads the session JSONL. The changes are a substring fast path for JSON
   string literals, ASCII runs written in one call by the encoder, an RFC
   3339 parse fast path, a range over a string that no longer allocates
   (`runes_iterator`), and a GC heap pre-sized to 12 MB for the inits.

Fidelity (`ledger.py tau`, noise floor 0.5 s CPU and 1 thread):

- `gw_short` vs gateway CPU: tau 1.00 over 9 pairs. Validated.
- `timers` vs threads: tau 1.00 over 2 pairs. Validated. But it was **blind**
  to gateway CPU: it scored c2 6.5x faster and the true eval showed no CPU
  change. Use it only for thread counts.
- `jsonl` vs gateway CPU: tau 1.00 over 2 pairs, with 1 blind pair (c1).
  It is a narrow yardstick for its own target.

Not adopted: a higher `GC_FREE_SPACE_DIVISOR` (CPU +25 to 50% for 6 to 8 MB
less RSS).

What is left against Go: RSS after load (Boehm's heap does not shrink, and V
allocates more per reply), 27 vs 11 threads (one OS thread per goroutine),
and startup (reflect registration and regexp compiles at init).
