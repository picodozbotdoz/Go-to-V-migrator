# AGENTS.md

`go2v` transpiles Go packages into [V](https://vlang.io) source. It is written in Go (module `github.com/picodozbotdoz/go-to-v-migrator`, Go 1.24, no external deps) and works on **fully type-checked code** (`go/parser` + `go/types`) — every translation decision is driven by type info, never syntax guesses. `README.md` has the full feature/coverage table and known gaps; read it before touching translation logic.

## Layout

- `cmd/go2v/` — CLI: `go2v [-o outdir] [-q] <package dir>`
- `transpiler/` — all translation logic, one file per concern:
  - `load.go` — package loading, type-checking, and the per-package **mode** decision
  - `transpiler.go` — core driver and per-package state (`pkgT`)
  - `expr.go` / `stmt.go` / `types.go` — expressions, statements, type declarations
  - `errors.go` — Go `error` → V result (`!T`) / `or {}` folding
  - `fmt.go` — `fmt` verbs compiled to exact-output string expressions
  - `mut.go` — mutability inference (`mut` only when assigned, mutated through, address-taken, or a mutating method is called)
  - `names.go` — V identifier sanitization (keywords/reserved lists; e.g. Go `Lock` → `lock_`, `RLock` → `r_lock`)
  - `stdlib.go` — std→V call rewrite templates (`$N` = arg, `$*` = all args)
  - `anytype.go`, `nilface.go`, `pmap.go` — `any`, nil-interface sentinels, pointer/interface map keys
  - `ifacehelpers.go` — method-promotion forwarders and pointer-wrapper boxes (`T` vs `*T` dynamic types); `chanhelpers.go` — channel/select helper probes
- `transpiler/vlib/` — hand-written V shim modules (`go2v`, `go_sync`, `go_io`, `go_slices`, ...) embedded via `go:embed`; **rebuild go2v after editing them**
- `testdata/golden/<name>/` — golden test programs (plain Go, run by the test)
- `scripts/golden.sh` — fast per-program golden loop

## Commands

```sh
go build -o go2v ./cmd/go2v
go vet ./...
go test ./...                  # golden tests skip silently if V is missing
scripts/golden.sh calc         # named program(s): transpile, run V, diff vs Go
scripts/golden.sh --quick      # all golden programs: one build, PASS/FAIL table
scripts/golden.sh              # no args: list the golden program names only
scripts/status.sh              # one-pager: single-run suite verdict + fail/skip summary + self-host scorecard trend (~2.5 min)
scripts/gate.sh                # pre-merge gate: vet + two forced full-suite runs, fail-on-skip, per-golden attribution, flaky-vs-deterministic split
scripts/gate.sh --race         # gate plus a third run under -race
scripts/determinism.sh [--passes N]   # byte-determinism audit across N independent transpile passes
scripts/selfhost_scorecard.sh  # milestone-2 frontier tracker (transpile/V-compile verdicts + regression watcher + trend)
./go2v -o out/ <pkgdir> && (cd out && v -enable-globals run .)
```

V resolves module imports relative to the working directory — always run V **inside** the output dir. `-enable-globals` is needed only when package-level vars are mutated.

The `go test` golden suite is **serial** (~1.5-2.5 min). Per-package state (`refMaps`/`ifaceMethods`) lives on `Program`, so seriality is a harness decision now, not a correctness one (`-race` still showed contention around `TranspileDir` calls, and `goldenSem` gates V builds to one at a time for memory). Each run gets a private `VCACHE` dir, so parallel `go test` processes are safe.

## Architecture rules

- **Package modes** (`load.go`): `translate` (non-std packages + the std allowlist `translateStd`), `shim` (copied verbatim from `vlib/`; list in `load.go`), `mapped` (rewritten via `stdlib.go` templates). When adding std coverage, pick the mode deliberately and keep the allowlists in sync.
- Each output package becomes a subdirectory module: `go/token` → `go_token/`, `sync` → `go_sync/`, local `example.com/app/geo` → `geo/`.
- Shims must follow `names.go` naming rules so call sites translate exactly like calls into translated packages.
- New stdlib mappings go in `stdlib.go`; any std function/method that mutates its receiver/first arg must also be registered in `stdMutCalls` / `stdMutMethods` (`mut.go`) or mutability inference will miss it.
- Std files/functions that need unmapped OS facilities are excluded via `skipFiles` / `skipFuncs` (`load.go`) — calling them fails at V compile time by design.

## Golden tests are the contract

Every behavioral change needs a golden test: a Go program in `testdata/golden/<name>/` whose V output must produce **byte-identical stdout** to `go run` (enforced by `transpiler/golden_test.go` and `scripts/golden.sh`). Multi-package tests live under `testdata/golden/pkgs/`.
Multi-package goldens: copy import paths from `testdata/golden/pkgs/main.go`, never from doc prose — import paths must match go.mod's module path in CASE as well as spelling (`github.com/picodozbotdoz/go-to-v-migrator`, lowercase v); a wrong-case import fails the build with "case-insensitive import collision" (layout is otherwise `main.go` at the golden dir root plus sibling subpackage dirs).

## Known constraints (see README "Known gaps" for the full list)

- V `int` is 32-bit; Go `int` maps to V `int` (use `int64` in Go where 64-bit matters).
- Partial results with a non-nil error survive for basic/slice values (`go2v.Partial`); `recover` returns nil (warns); forward `goto` unsupported (backward `goto` lowers to a labeled-loop wrapper under static safety checks — see README known gaps).
- Pointers entering interfaces box into generated wrappers, so `T` and `*T` keep distinct dynamic types (`iface5_wrap` golden); shim/mapped/interface/error/type-param pointees keep the legacy representation.
- Goroutines/channels/select are golden-tested (`chan_*`: spawn, select, close, plus real-concurrency `chan_sync`); send-on-closed panics via the `go2v_chsend` helper, select send arms hoist non-identifier values, and select receive arms cannot express comma-ok (V parser limitation — probed matrix in `chanhelpers.go`). Milestone 2 is self-hosting (go2v translates itself).
