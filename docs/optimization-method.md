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
  `build.sh` ran `typeidx.py` by default until 2026-12-05, as a fallback for
  the few `.type_idx()` calls left on named interfaces; it is now opt-in
  (`TYPEIDX=1`).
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

## Second run: gateway RSS after load (2026-12-05 afternoon)

Target: RSS of the pico-only gateway after 600 replies, 89 MB against Go's
29 MB. Rows are in `docs/optimization-ledger.tsv` (labels `main-*`,
`typereg*`, `rfns*`, `final-div2`). All passed the correctness gate.

What holds the memory (GC log with `GC_PRINT_STATS`, a heap dump of every
reachable object after a forced collection, and `smaps`):

- Anonymous memory is 62 of the 97 MB (Go: 9 of 30); the rest is binary
  text. The GC heap holds only about 12 MB of live data. Boehm starts a
  collection only after `(2 x pointer data + pointer-free data / 4 + roots)
  / divisor` bytes were allocated, and V's `main` sets the divisor to 1, so
  the heap grows to about live + 2 x live pointer data, plus slack. It grows
  in 8 MB steps (`MAXHINCR`), which is why RSS after load of one binary
  lands on 81, 89 or 97 MB.
- About 6 of the 9 MB of live pointer data was the reflect registry: 8,900
  descriptors of 368 bytes, a 2 MB type table indexed by V type index (almost
  all empty) and a 1 MB stale copy of it from its growth by doubling.
- A reply allocates about 5 MB (sampled `GC_malloc_kind` stacks from a
  frame-pointer build under gdb): 40% is the session JSONL re-read
  (`memory.read_messages`, four times per turn, as in Go), a quarter of all
  bytes is the JSON parse tree, 13% is the tool schemas.

Changes:

1. `typereg`: the type table is pointer-free GC memory (`malloc_noscan`) and
   a dense `type_keep` list keeps the descriptors alive; JSON values keep the
   shared source plus offsets instead of a copy of their text (`raw()`).
2. `rfns`: the 12 fn fields of a descriptor, set only by hand-written
   descriptors, move behind one `fns &RFns` pointer (about 0.9 MB less
   pointer data).
3. `scripts/gcc_build/build.sh` bakes the GC free-space divisor into `main`
   (`GC_DIVISOR`, default 2). The `GC_FREE_SPACE_DIVISOR` env var still
   overrides it.

| | RSS after load (MB) | gateway CPU (s) |
|---|---|---|
| main, divisor 1 (2 runs) | 87 to 89.4 | 10.8 to 11.4 |
| main, divisor 2 | 76.5 | 11.8 |
| typereg, divisor 1 | 89.5 | 10.7 |
| typereg, divisor 2 | 68.2 | 12.3 |
| typereg + rfns, divisor 2 | 76.3 | 12.1 |
| typereg + rfns, divisor 3 (2 runs) | 62.5 to 65.1 | 13.7 to 14.3 |
| **final-div2** (this branch, clean room) | **70.6** | **12.4** |
| **pr29-merged** (merged with main after PR 27/28, clean room; runs 64.4, 64.5, 80.9) | **64.5** | **12.3** |
| Go | 29 | 11.8 |

With divisor 1 the smaller registry only moves the heap inside the same
8 MB step; with divisor 2 it is worth one step (76.5 to 68.2 MB). Divisor 3
saves another 5 MB but costs 20 to 27% CPU, so the default is 2. The CPU
of one binary moves by up to 1 s between sessions of the machine, so
compare only runs made back to back.

Dead ends: pre-sizing the parser's object arrays (cap 8) and a shared member
stack both allocated more, not less (one parser per JSONL line, so nothing
is reused). `GC_UNMAP_THRESHOLD` changes nothing (no block stays free long
enough). Growing the heap in 2 MB steps (`MAXHINCR` 512) cost more CPU than
it saved, because Boehm collects right after every growth. `GC_MARKERS=1`
does not change CPU.

Yardstick `session_rss` (`SCORE=rss yard.sh session_rss`, 13 s, RSS
deterministic to 0.1 MB): ~10 MB of live pointer data plus a session log that
is re-read and decoded four times a turn. Against `final_rss_mb` with noise
2 MB: tau 0.76 over 42 resolved pairs, p = 0.001, validated. It tracks the GC
policy, not the registry: 6 pairs (typereg vs main at the same divisor) are
blind, so registry or live-data changes still need the true eval.

What is left: the binary text (28 vs 19 MB), the remaining descriptors
(2.4 MB of pointer data), and the JSON parse tree. A lazy registry
(build descriptors on first lookup) and a direct decoder for generated
types would shrink both live data and garbage, which would also make a
higher divisor cheap.

## Third run: goroutine threads (2026-12-05 afternoon)

Target: gateway threads, 27 in V against 11 in Go, without a CPU or RSS
regression. A thread census (a `pthread_create` shim that logs each thread's
start routine) showed that all 26 extra threads were real goroutines, not
leaks: 6 channel-manager workers, the agent loop, event subscribers, hook
dispatch, heartbeat and cron loops, tickers, and one pico ping loop per open
websocket. Each was an OS thread blocked on a channel or select. So the only
way down was to stop giving each goroutine an OS thread.

**gsched** (`scripts/gcc_build/gsched.c`, `gsched.py`; `GSCHED=1`, the
`build.sh` default on x86-64, `GSCHED=0` opts out) is an M:N scheduler
added at the C level, with no go2v or V source change (since moved into
go2v itself, see "Goroutine scheduler moved into go2v" below):

- go2v's detached `spawn` sites start a green goroutine (8 MB `mmap` stack,
  a 64-byte asm context switch) that runs on one of a few carrier threads.
- V's `sync.Semaphore` (which every channel operation, select, WaitGroup and
  timer goes through), `sync.Mutex`, `sync.RwMutex` and `go_time.sleep`
  park the goroutine instead of the thread. V's channel spin counts drop to 1.
- The build links with `--wrap=select`: V's net module waits for a socket
  with `select()`, and a goroutine there parks until the monitor's epoll
  reports the fd. This netpoller took the threads under load from about 16
  to 5.
- A monitor thread fires timed waits and sleeps in `epoll_pwait2`. If a
  runnable goroutine waits 1 ms while no carrier takes work (a carrier stuck
  in a syscall, a lock or a long computation), it starts another carrier,
  like Go's sysmon hand-off. Idle carriers exit after 2 s.
- GC: a carrier sets libgc's stack bottom to the running goroutine's stack,
  and a `push_other_roots` hook scans the live part of every parked stack.
  The switch runs with libgc's suspend signal blocked, so a collection never
  sees half a switch.

Dead ends, all measured on the gateway:

- Taking the GC allocator lock around each switch was correct but cost 10 to
  20% CPU: switches contended with allocation on the other carriers.
- Carriers spinning 50 µs before they sleep, and a yield on a failed
  `try_wait`, made the yardstick faster but the gateway slower.
- A 250 ms carrier idle timeout cost CPU through carrier churn.
- Running the timer thread as an OS thread again changed nothing.

Two bugs were found by the stress tests and fixed before the true eval: a
`pthread_cond_timedwait` on the default (realtime) clock with monotonic
deadlines, and a lost monitor wake-up when an idle carrier took a goroutine
that then blocked it.

Correctness: the true eval gates (goldens, agent and gateway Go parity),
plus `gsched_goldens.sh`, which builds 23 concurrency goldens (channels,
select, sync, timers, context, net/http) through the same gcc and gsched
build and compares 5 runs of each with `go run`. All match. The `goroutines`
yardstick (worker pools, ticker loops, a mutex held across a channel wait,
data on parked stacks across collections, blocked accept/read) matches
`go run` in 400 of 400 parallel runs, and 1,600 more runs had no hang.

True eval, median of 3 bench runs, both correct=1:

| | main (a35eb7e) | gsched | Go |
|---|---|---|---|
| threads after load | 27 | **5** | 11 |
| gateway CPU, 600 replies (s) | 10.62 (9.79 to 10.63) | 9.90 (9.82 to 9.92) | 11.8 |
| idle RSS (MB) | 36.7 | 36.7 | 24.8 |
| RSS after load (MB) | 98.2 | 98.1 | 29 |
| ready (ms) | 41 (38 to 60) | 51 (43 to 52) | 25 |

The thread drop is far beyond noise. CPU is not worse: the gsched runs sit
at or below the fastest main run, but one main run at 9.79 s means the gain
of about 0.7 s is not a proven one. RSS is unchanged. The `goroutines`
yardstick went from 934 to 285 ms CPU and from 175 to 4 threads. With a
single pair it is not validated (6 resolved pairs are needed).

Merged with main (GC divisor 2, `-no-pie`, reflect and startup work), true
eval `gsched-merged` against main's last row `pr29-merged`: threads 27 → 8
(the runs had 11, 8 and 7), gateway CPU 12.29 → 10.79 s (the runs were
13.21, 10.79 and 10.78), RSS after load 64.5 → 65.0 MB, idle 25.1 → 25.6 MB.
The 13.21 s run had the most threads. When the monitor adds carriers, the
extra cross-thread wake-ups cost CPU. That variance is the next thing to
look at: for example, run a woken goroutine on the waker's carrier when the
waker is about to park.

## Build tricks moved into go2v (2026-12-05 evening)

GC-collected closures, executable heap pages, free-space divisor 2 and the
12 MB heap pre-size no longer live in `build.sh`: `transpiler/vlib/go2v/go2v_gc.h`
(included by `go2v.v`) and go2v's module `init` apply them to every V build of
go2v output, tcc builds included. `typeidx.py` is opt-in (`TYPEIDX=1`).
Clean-room eval `go2v-gc` (e6d0dd0, correct=1) against `gsched-merged`:
gateway CPU 10.91 vs 10.79 s, RSS after load 65.4 vs 65 MB, idle 25.2 vs
25.6 MB, threads 8 vs 8, startup 21.4 vs 20.2 ms, agent 39.1 vs 37.7 ms.

## Goroutine scheduler moved into go2v (2026-12-05 evening)

`gsched.c` now lives in go2v's runtime module (`transpiler/vlib/go2v/`) and
`gsched.py` is gone. A Go `go` statement becomes `go2v.go_spawn(fn)`, which
starts a green goroutine on x86-64 Linux with gcc or clang and falls back to
V's `spawn` with tcc or `-d go2v_no_gsched` (`build.sh GSCHED=0`).
`go2v_gsched.h` sends the `sem_*`, `pthread_mutex_*`, `pthread_rwlock_*`,
`select` and `nanosleep` calls in V's C to libc-shaped adapters in
`gsched.c`, so V's channels, locks, sleeps and socket waits park the
goroutine. V's channel spin counts stay at V's values (750/4000): setting
them to 1, as the old pass did, made no measurable difference.
Clean-room eval `go2v-gsched` (59c33fc, correct=1): gateway threads 7, RSS
after load 65.7 MB, gateway CPU 12.38 s; re-benched side by side with
`go2v-gc` in one session, two runs each: 10.80 / 11.30 s against 10.13 /
11.06 s, and the same binary ranged 10.9 to 13.1 s, so within noise.
