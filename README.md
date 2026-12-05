# Go-to-V-migrator

`go2v` transpiles Go packages into [V](https://vlang.io) source code. It is written in Go
and works on fully type-checked code (`go/parser` + `go/types`), so every translation
decision is driven by real type information rather than syntax guesses.

```sh
go build -o go2v ./cmd/go2v
./go2v -o out/ ./path/to/package     # writes one .v file per .go file
v -enable-globals run out/
```

`-enable-globals` is needed only when the Go package mutates package-level variables
(they become V `__global`s; read-only ones become `const`). Run V from inside the output
directory: V resolves module imports relative to the working directory.

## Packages

go2v type-checks the whole import graph from source and decides per package how it
reaches V:

| Mode | Which packages | Output |
|---|---|---|
| translate | every non-standard package, plus the std allowlist in `transpiler/load.go` (`go/token`, `go/scanner`, `go/ast`, `go/parser`, `go/constant`, `go/types`, `go/version`, `go/build/constraint`, `math/big`, `math/bits`, `unicode/utf8` and their internal helpers) | a V module translated from the Go source |
| shim | runtime-level std packages with a hand-written module in `transpiler/vlib/` (`sync`, `sync/atomic`, `context`, `time`, `slices`, `cmp`, `bytes`, `io`, `path/filepath`, `container/heap`, `internal/godebug`, `internal/buildcfg`) | the shim, copied verbatim |
| mapped | the remaining std packages (`fmt`, `strings`, `strconv`, `os`, ...) | calls rewritten to V builtins by the templates in `stdlib.go` |

Each translated or shimmed package becomes a subdirectory module of the output:
`go/token` is `go_token/`, `sync` is `go_sync/`, a local package `example.com/app/geo`
is `geo/`. Shims follow go2v's naming rules (Go `Lock` is `lock_`, `RLock` is `r_lock`),
so call sites translate exactly like calls into translated packages. The `go2v/` module
holds shared runtime types.

## Testing

Golden tests live in `testdata/golden/<name>/`. Each is a Go program; the test runs it
with `go run`, transpiles it, runs the V output and requires **byte-identical stdout**.

```sh
V=/path/to/v go test ./transpiler/     # full suite (skips if V is missing)
V=/path/to/v scripts/golden.sh calc    # loop named program(s): transpile, run V, diff vs Go
V=/path/to/v scripts/golden.sh --quick # every program: one build, PASS/FAIL table with timings
scripts/golden.sh                      # no args: just list the golden program names
scripts/status.sh                      # quick health check: suite verdict, fail/skip summary, self-host scorecard trend
scripts/gate.sh [--race]               # pre-merge gate: vet + two forced full-suite runs (+ race run)
scripts/determinism.sh [--passes N]    # byte-determinism audit across transpile passes
```

The `go test` suite runs golden programs **serially** (~1.5-2.5 min). Per-package
translation state (`refMaps`/`ifaceMethods`) lives on `Program`, so seriality is a
harness decision now, not a correctness one (`-race` still showed contention around
`TranspileDir` calls, and `goldenSem` gates V builds to one at a time for memory).
Each test run gets its own private V cache directory (`VCACHE`), so several `go test`
processes can run concurrently without corrupting each other's compiled modules.

The golden names encode the area they cover (`strs`, `defers`, `ptrmaps`, ...). Shim
modules are exercised the same way as translated code: `go_sync` runs both directly
(`audit_locknames`) and indirectly — the translated `go/types`, `go/constant` and
`math/big` hold `sync.Mutex`/`sync.Once` fields and lock them. Other shims (`sync/atomic`
function forms, `slices`, `cmp`, `io`, `bytes`, `path/filepath`, `container/heap`) have no
dedicated golden yet; calling an API a shim does not provide fails at V compile time.

## What is covered

| Area | Go | V output |
|---|---|---|
| Functions | multiple returns, named results, variadics, recursion, closures | multi-return, `...T`, `fn [captures] ()` |
| Closures | capture by reference | mutated captures move to a heap box (`Go2vBox[T]`) so Go semantics hold |
| Control flow | if/else with init, for (3 forms + `range n`), labels, switch (tag, tagless, fallthrough), type switch | `if`, C-style `for`, `match`, if-chains, `match x { T {} }` |
| Types | structs, methods (value/pointer receivers), embedding incl. embedded pointer types with promoted method sets, anonymous structs, named slices | structs with `pub mut:`, `(mut r T)` only when the method mutates; embedded pointer fields become reference fields plus generated forwarding methods, so promoted calls keep sharing the pointee |
| Collections | slices (aliasing, append, copy, slicing), arrays, maps (comma-ok, delete, range) | V arrays (`unsafe {}` where Go aliases), fixed arrays, maps |
| Constants | `iota`, typed/untyped consts, shifts | values computed by `go/types`, typed per use site |
| Pointers | `&x`, `*p`, `new`, nil checks, linked structures | references, `unsafe { nil }` |
| Interfaces | implicit implementation, embedding, type assertions, comma-ok | V interfaces (`mut:` methods inferred), `is` / smart casts |
| Errors | `error`, `errors.New`, `fmt.Errorf`, custom error types | Go funcs returning `error` become V result types `!T`; `if err != nil { return ..., err }` folds to `call()!`, other handling to `call() or { ... }` |
| defer | function-scoped, args evaluated at defer time, defers in loops | V `defer {}` or a per-function defer stack |
| fmt | Println/Printf/Sprintf/Errorf with `%v %+v %d %s %q %x %f %t %c %T`, widths, precision | string expressions that reproduce Go's exact output (float `%v` rules, `[a b]`, `map[k:v]` with sorted keys, `{f1 f2}`, Stringer/Error methods) |
| stdlib | strings, strconv, sort, math, unicode, os basics, strings.Builder | V builtins / modules, small generated helpers |
| any / nil interfaces | `any`, nil interface values, `case nil`, interface-to-interface conversion, type switches on interface types, interface `==` | `go2v.Any`; each interface `I` gets a sentinel `Go2vNilI` so `x == nil` is `x is Go2vNilI`; conversions keep nil-ness; interface cases enumerate the program's implementers; `==` compares dynamic type, then value for basics and comparable structs, identity otherwise |
| generics | generic functions and types (used heavily by the translated `go/types`) | V generic `fn [T]` / `struct [T]` |
| packages | multi-package programs, Go std packages translated from source (`go/token`, `go/scanner`, `go/ast`, `go/parser`, `go/constant`, `go/types`, `math/big`, `math/bits`; exercised by the `goparse`, `goscan`, `typecheck`, `constval` goldens) | one V module per package (see above) |
| type switches | concrete, pointer, interface and `nil` cases | if-chains on V type indexes (`x.type_idx() == typeof[T]().idx`) with generated extraction helpers |
| pointer / interface map keys | `map[*T]V`, `map[I]V`, `map[struct]V`, nil maps, maps stored in maps | `go2v.PMap[K, V]` keyed by pointer identity or field values, used by reference like a Go map |
| package variables | initialization order across files, `init()` | typed `__global`s assigned in one module `init()` in Go's InitOrder |

Mutability is inferred: a variable, parameter or receiver is `mut` only when the Go code
assigns it, mutates through it, takes its address or calls a mutating method on it.

## Known gaps (tracked for later milestones)

- V `int` is 32-bit; Go `int` maps to V `int`. Use `int64` in Go where 64-bit range matters.
- Self-reslices (`x = x[:n]`) go through a `go2v_reslice_*` helper that extends with zero
  elements when `hi` exceeds the current length: within `cap` this matches Go, but where Go
  would panic (`hi > cap`) the helper extends silently.
- V's `rune` is unsigned: Go `int32` maps to V `i32`, and `rune` order comparisons and
  `>>` go through `i32`. Other arithmetic on negative runes may still differ.
- V maps are values: a map aliased through a local (`m := x.f; ...; x.f = m`) only keeps Go
  semantics for the lazy-allocation idiom, which becomes a reference map (PMap).
- Interface assertions to implementers in packages that import the asserting one go through
  hooks those packages register at module init.
- Partial results returned together with a non-nil error ride inside a `go2v.Partial` error wrapper for `(values..., error)` signatures whose values are unnamed basics or slices; other result types still drop them.
- `fmt.Errorf`'s `%w` builds the wrap chain only on the static path; dynamic (non-constant)
  format strings render `%w` leaf-only like `%v`, and a nil `%w` operand is tolerated.
  `errors.Unwrap` supports the single `Unwrap() error` form — multi-`%w` wrappers and
  `Unwrap() []error` types return nil from `errors.Unwrap`, like Go. `errors.As` targets
  are restricted to variables, fields and index expressions; named-interface and boxed
  non-struct targets warn and skip, leaving the target untouched like a Go miss.
- `errors.New` values with equal messages stay distinct under `==` (allocation identity
  in `go_errors`; pinned by the errs8/errs2 goldens) — message-based identity is fixed.
- Go's nil-vs-empty slice/map distinction is unrepresentable in V: `== nil` lowers to a
  length test, except operands provably non-nil (composites, make, conversions) which fold
  to Go's exact constants; cases the mapping cannot express are excluded (misc_nilslice).
- `atomic.Value` does not replicate Go's `Store(nil)` or post-first-Store type-change
  panics: a program bug in Go is silently accepted in V.
- `recover` returns nil (a warning is printed). Backward `goto` lowers to a labeled-loop
  wrapper under static safety checks (no jumps into the region, single label, region ends
  in a return); other shapes warn and keep V's `goto`, which may miscompile — forward
  `goto` remains unsupported. Generics cover generic functions and types as far as
  go/types needs them.
- Pointers entering interfaces box into generated wrappers (`Go2vPtrBox_*`, declared in the
  pointee's owning package so the type index is program-wide), so `T` and `*T` keep distinct
  dynamic types: mixed `case T` / `case *T` switches are exact, assertions reject the wrong
  form in both directions, `%T` spells both, mixed-form `==` is false, and mutation through
  the interface still hits the original (`iface5_wrap`). Shim/mapped pointees, interfaces,
  errors, type parameters, and cross-package `*basic` switches keep the legacy representation.
- Interface `==` compares dynamic type, then value for basic types and Go-comparable structs
  (field by field, pointer fields by identity). Value and pointer forms of a struct are
  distinct types now: value holders compare field-wise, pointer holders compare by pointer
  identity, and mixed-form comparisons are false. Other dynamic values (pointer-only
  implementers, structs with slice/map/func or interface fields) compare by identity.
- Named basic types (`ID`, `time.Duration`) keep their own V type index inside an
  interface, so type switches, `%T`, `%v` and `==` tell them apart from the underlying
  type (`any_named_basic` golden; only V's `is` conflates them, and go2v never uses it
  for Go type tests). Named slice/map types still format as `?` inside `any`.
- Fixed arrays box through `Go2vArrBox`, so switches/assertions on them inside `any` are
  exact — but their `%v`/`%T` still degrade to `?` when the dynamic type is only known at
  run time, as does `%T` of a pointer-to-basic holder (the run-time formatter knows
  DynFormatter wrappers and basic types only).
- `%T` of a V builtin error value inside an `any` prints `?`; Go's
  `*errors.errorString` dynamic type is not reproducible in V.
- Interface `==` against a pointer-to-concrete-error compares the pointees; Go compares
  the pointer identity. (Pure `error == error` and mixed error/concrete comparisons
  otherwise match Go.)
- Go `uint` and `uint64` both map to V `u64`, so the two types are not distinguishable
  at run time inside interfaces (same `%T`/`type_idx`); content-keyed `map[any]V` keys
  collapse the same way (one entry for `uint(5)` and `uint64(5)` where Go keeps two),
  as do NaN float keys (NaN != NaN in Go, string-equal in V).
- `fmt` verbs on `any` values whose dynamic type is only known at run time are covered
  for common cases (`fmt2_*` goldens) with the alias/array/builtin-error limits above.
- Goroutines/channels/select lower through closures to V `spawn`/`chan` and are
  golden-tested (`chan_*`). Sends on closed channels panic like Go (`go2v_chsend`).
  A select with a `default` arm or a comma-ok receive (`case v, ok := <-ch`) lowers
  to `try_pop`/`try_push` attempts in source order, which is exact Go semantics
  (closed channels fire their receive arm with ok=false, a closed send arm panics);
  without `default` the attempts repeat with a short back-off (`go2v.sel_wait`, at
  most 1ms latency). Other selects use V's native `select` with hoisted operands.
  `break` inside a select or switch leaves it like Go, and `continue` still reaches
  the enclosing loop. `struct{}` is the shared `go2v.Empty` type.
- `encoding/json` compiles per static type (`transpiler/json.go`): named types get
  `go2v_jenc`/`go2v_jdec` methods in their own module, call sites get small helpers,
  and the `vlib/go_encoding_json` shim supplies the parser (Go's syntax-error texts),
  Go's string/float encodings, Indent, Encoder/Decoder and error types. Struct tags
  (`omitempty`, `omitzero`, `string`, `-`), embedded structs, RawMessage, Number,
  Marshaler/Unmarshaler, TextMarshaler and time.Time are covered; `any` values encode
  basics, `[]any`, `map[string]any` and any type with generated methods (all tagged
  structs get them). Decoding into a type parameter or a non-empty interface is not
  supported.
- Generics: type-set constraints (`~int | ~float64`) are dropped (V generics are
  unconstrained), explicit instantiations keep their type arguments, closures inside
  generic functions list the type parameters they use, and type-parameter values format
  by their dynamic type.
- `time` and `context` are shims (`vlib/go_time`, `vlib/go_context`): Duration
  formatting/parsing, Time with Go's calendar, layouts (`Format`/`Parse`), timers,
  tickers, `After`/`AfterFunc`, and the full context tree (cancel, timeout, deadline,
  value, cause) with parent-to-child propagation. Time zones are UTC, Local (the
  process offset) and fixed zones; there is no tz database.

## Roadmap

1. **Core transpiler** with golden tests (this milestone).
2. **Self-hosting**: go2v translates itself and the V build passes the same tests.
   Status: done. The V-built go2v translates all 100 goldens byte-identically to the
   Go-built one (`scripts/selfhost_loop.sh <v-built go2v>`: 0/100 differ).
3. **Concurrency, stdlib**: goroutines, channels, select (first-pass mapping exists),
   plus widening the shim/mapped std surface — `sync`, `sync/atomic`, `slices`, `cmp`,
   `io`, `bytes`, `path/filepath` and `container/heap` shims exist today but cover only
   the subset their call sites use.
4. **[picoclaw](https://github.com/sipeed/picoclaw)**: transpile it and run its main flows in V.

## Performance (picoclaw, V vs Go)

`scripts/picoclaw_bench/bench.sh BIN NAME` measures CLI startup, one-shot
agent runs and the gateway (time to `/health`, RSS idle and after load, reply
latency, CPU) against the mock LLM. Pico-channel-only builds on 2026-12-04
(the full build needs more than 16 GB to compile):

| | Go | V before | V now |
|---|---|---|---|
| `version` startup | 8 ms, 19 MB | 82 ms, 60 MB | 33 ms, 54 MB |
| `agent -m` one-shot | 25 ms, 25 MB | 134 ms, 69 MB | 81 ms, 62 MB |
| gateway RSS after 600 replies | 29 MB | 464 MB | 110 MB |
| gateway CPU for 600 replies | 12.4 s | 42.8 s | 29.0 s |
| idle gateway CPU | 0.3% | 14% | 1.1% |

Reply latency is the same for both (about 100 ms): picoclaw's outbound limiter
allows 10 messages a second per channel.

What changed: V never frees closures that escape (it keeps each one's context
in a global map), so every go2v program uses garbage-collected closures
(`transpiler/vlib/go2v/go2v_gc.h`, which also sets the GC free-space divisor
to 2 and pre-sizes the heap for the package inits); canceled contexts leave their parent; timers wait on
a semaphore instead of polling every 20 ms; selects lowered to polling park
until a channel send or close (`go2v.sel_park`) instead of polling every 1 ms;
reflect type descriptors no longer build closures or unpack field tables at
start-up.
