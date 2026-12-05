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
| Sentinel (contract, baseline, noise) | `scripts/optimize/contract.md`: objective, allowed paths, metrics, noise floors. Baseline = `main` built from scratch. |
| Workers (own branch, profile, own yardstick) | One target per work item, on its own git branch. Run one after another, not in parallel: a single 15 GB machine cannot hold two picoclaw builds at once (V check alone takes 11 GB). |
| Orchestrator / Combiner | The thread's main session: picks the next target from the headroom table, merges confirmed wins that compose, and re-checks the combination with the true eval. |
| Critic (anti-gaming) | Review of each diff before the true eval. It must not special-case the bench (for example the mock LLM, the `bench message` text, or the session ids), and the goldens and parity checks must stay unchanged. |
| Evaluator (sole ledger writer) | `scripts/optimize/true_eval.sh`: a clean worktree at the candidate commit, a fresh go2v build, a full re-transpile, a gcc build, then bench.sh repeated 3 times. It reports the median. Results are appended to `docs/optimization-ledger.md`. Workers never edit the ledger by hand. |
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
candidate and drop pairs whose true difference is inside the bench's noise
floor. We then compute Kendall's tau over the remaining candidates (the
baseline, every candidate and the reverted variants). If tau is 0.5 or more,
the yardstick is *validated*. A rank inversion, a wrong winner, or a candidate
that passes the yardstick but fails goldens or parity marks it as *drifted*.
In that case we rebuild the yardstick in place (keeping the branch and its
lessons) or narrow the target. `scripts/optimize/fidelity.py` computes this
from the ledger.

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
