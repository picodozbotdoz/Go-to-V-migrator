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
| Workers (own branch, profile, own yardstick) | One project thread per target, each on its own machine and git branch (one 15 GB machine cannot hold two picoclaw builds: V check alone takes 11 GB). See "Orchestrator protocol" below. |
| Orchestrator / Combiner | The project coordinator. It spawns the worker threads, terminates stalled ones, transfers findings between them, and combines confirmed wins with a final clean-room true eval on merged `main`. |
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
candidate.

A second view, `ledger.py gains LEDGER METRIC`, asks how often a yardstick's
promotions were real: of the candidates that a yardstick sent to a true eval,
what share beat their parent (the candidate they were built on, recorded as
a `lineage` row) by more than the noise floor. A build that fails the
correctness gate counts as not a gain. On the first run, for gateway CPU:
gw_short 2 of 4, jsonl 1 of 2, timers 0 of 1, all 3 of 7 (43%). The timers
yardstick moved thread count, not CPU, so its 0 of 1 is expected; for CPU
the hit rate is low enough that every promotion still needs its true eval. A drifted yardstick is rebuilt in place (keeping the branch and its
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

## Orchestrator protocol

The project coordinator plays the orchestrator; each worker is a project
thread on its own machine.

1. **Spawn.** The coordinator spawns one worker per target (for example RSS
   under load, agent CPU and startup, thread count), with the target, the
   Go floor and the current ledger.
2. **Co-discover.** Each worker profiles its target and builds its own
   yardstick, then runs the fast loop. Target and yardstick are refined
   together: when a fidelity test fails, the worker rebuilds the yardstick or
   narrows the target.
3. **Ledger.** Each worker appends its true evals to
   `docs/optimization-ledger.tsv` only through `true_eval.sh`, in its own PR
   (with `PARENT=<label> VIA=<yardstick>` so `ledger.py gains` can attribute
   it). Ledger conflicts between PRs are append-only and resolved by keeping
   both sides.
4. **Terminate.** The coordinator terminates a worker that stalls: no
   confirmed gain over its parent after its yardstick was validated, or no
   progress report within its agreed window.
5. **Transfer.** When one worker finds something another can use (a
   profiler recipe, a vlib fix, a dead end), the coordinator passes it on as
   a short brief.
6. **Combine.** Confirmed wins merge to `main` one PR at a time. The
   coordinator then runs one final clean-room true eval on merged `main`;
   only that row counts as the combined result, since wins found in
   isolation can overlap or cancel.

## What we change from the paper

- **One machine per worker.** Memory, not agent count, limits a machine, so
  parallel workers each get their own thread and machine. The paper also finds
  that fast feedback matters more than the number of agents.
- **Go is the floor.** Every target's headroom is measured against the Go
  build of the same picoclaw commit (bbf6893).
- **Correctness is part of the score.** A candidate that changes any golden
  output or Go-parity transcript scores zero, whatever its speed.
- **Small fidelity sets.** We have only a few true evals per session, so tau
  is computed over all ledger points of a yardstick, including deliberately
  reverted (negative) variants, to give enough pairs.

## First run (2026-12-05)

Every number below comes from a true eval in `docs/optimization-ledger.tsv`:
the median of 3 bench runs of the pico-only build. Only builds that pass the
correctness gate are shown. c1 to c6 of the first pass loaded 0 tools (see
the audit note below). c1fix and c4fix are the same code with the
`typeidx.py` fix, rebuilt from the kept C with `RESUME=1`. c1fix also has the
GC heap pre-size, which is now part of every build.

| | base | c1fix | c4fix | c6-fixed (final) | Go |
|---|---|---|---|---|---|
| gateway CPU, 600 replies (s) | 29.5 | 15.7 | 14.2 | **11.8** | 11.8 |
| gateway idle RSS (MB) | 59 | 61 | 36.7 | **36.2** | 24.8 |
| gateway RSS after load (MB) | 110 | 111 | 98 | **89 to 98** | 29 |
| threads | 40 | 40 | 27 | **27** | 11 |
| agent one-shot CPU (ms) | 80 | 50 | 58 | **51 to 62** | 27 |
| `version` CPU (ms) | 32 | 26 | 29 | **30** | 10 |

How precise these are: the CPU noise floor is 0.5 s, so the steps after c1
(1.5 s and 2.4 s) are real but not precise. RSS after load moves by about
8 MB between runs of the same binary (c6-final measured 97.6 MB and c6-fixed
89.4 MB). Only the idle RSS drop from dropping the init code pages (about
23 MB) is well clear of that spread. The agent one-shot CPU is noisy (51 to
62 ms over runs of the same code) and it does not improve after c1. A
regression of up to about 10 ms in the later steps cannot be ruled out.

The final audit, the Go-parity scripts, caught a bug in the first version of
`typeidx.py`. V's chain for `any` tests `int` twice (returning 8, then 28),
and the first match wins. The table had kept the last match, so picoclaw
loaded 0 tools. That build passed six true evals, because the bench's mock
turns never call tools. Correctness was a separate gate run at the end, not
part of the score. Now it is part of the score: `true_eval.sh` runs the
goldens and `parity_gate.py`, and a failing build is recorded as
`correct=0`. The broken rows stay in the ledger with a `verdict` row and are
left out of the fidelity tests.

Follow-ups from the review of PR #24:

- **Type index in codegen.** The `typeidx.py` C post-pass is no longer
  needed for picoclaw: go2v emits `go2v.any_tix(x)` for values of static type
  `Any`, which reads the interface's local type number and caches its global
  index, instead of V's chain over every implementer. The clean-room eval
  `d1-codegen` built with `TYPEIDX=0` (no post-pass) scores gateway CPU
  12.2 s against 11.8 s for c6-fixed: within the 0.5 s noise floor, parity OK.
  `build.sh` still runs `typeidx.py` unless `TYPEIDX=0`, as a fallback for the
  few `.type_idx()` calls left on named interfaces.
- **Time zones with DST.** Won't fix for now: `go_time.Location` is a fixed
  offset (`name`, `offset`), with no tzdata, so a zone with DST keeps one
  offset all year. It is consistent across `Format`, `Date` and `In`.
  Picoclaw formats in UTC and local time only.
- **Timers under stress.** Golden `timer_stress`: 20 goroutines with 50
  timers each (Stop, Reset, fire), 2000 `AfterFunc`, and tickers with Reset.
  It prints only counts that do not depend on timing.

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

Fidelity (`ledger.py tau`, noise floor 0.5 s CPU and 1 thread; correct
builds only: base, c1fix, c4fix, c6-fixed):

- `gw_short` vs gateway CPU: 6 resolved pairs, tau 1.00, permutation
  p = 0.042. **Validated**, with no margin: 4 candidates is the smallest set
  that can pass.
- `timers` vs gateway CPU: tau 0.67 with 2 blind pairs, p = 0.17. Not
  validated. It is blind to CPU. On the first-pass builds the stricter test
  also flags it as a false positive: it scored c2 6.5x better than c1 while
  the true CPU did not move. The first version of the test skipped that pair
  as noise and called the yardstick validated against threads, a side metric
  it happened to see. Thread count is not the objective.
- `jsonl` vs gateway CPU: tau 0.50 with 3 blind pairs. Not validated. It
  sees only its own target, the session-history decode.

Not adopted: a higher `GC_FREE_SPACE_DIVISOR` (CPU +25 to 50% for 6 to 8 MB
less RSS).

Design notes from the review:

- `typeidx.py` is a post-pass over V's generated C, because the chains come
  from V's own C backend (`v_typeof_interface_idx_*`), not from go2v. The
  real fix belongs upstream in V (a switch or table in cgen). Until then the
  pass refuses to tabulate a chain with an arm that returns 0 or NULL. It
  keeps the first of duplicate arms, and it only rewrites the exact chain
  shape it knows, leaving anything else alone.
- `drop_init.c` is opt-in (`DROP_INIT=1`). `true_eval.sh` turns it on for the
  picoclaw gateway, a long-running server. Short CLI tools gain little from
  it.
- The RFC 3339 fast path and the general parser now apply Go's ranges
  (minute and second up to 59, zone hour up to 24 and minute up to 60). They
  also require the colon in `Z07:00`, and leave `.` without digits to the
  next layout element. The `time_rfc3339_strict` golden checks 26 inputs
  against Go under both layouts. A known gap remains: a numeric zone offset
  equal to the local offset is matched against the local zone's *current*
  offset, not its offset at that instant. Both paths do this, so it is not a
  change from before.
- The timer heap and the JSON string fast path have goldens (`timer_heap`,
  `json_str_fastpath`). Self-host: go2v transpiles itself, V compiles it,
  and 0 of the 66 goldens that touch the changed code differ from the
  Go-built go2v (`selfhost_loop.sh --only`, 42 min). The full 186-program
  loop was not run.

What is left against Go: RSS after load (Boehm's heap does not shrink, and V
allocates more per reply), 27 vs 11 threads (one OS thread per goroutine),
and startup (reflect registration and regexp compiles at init).
