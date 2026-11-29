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
(they become V `__global`s; read-only ones become `const`).

## Testing

Golden tests live in `testdata/golden/<name>/`. Each is a Go program; the test runs it
with `go run`, transpiles it, runs the V output and requires **byte-identical stdout**.

```sh
V=/path/to/v go test ./transpiler/     # full suite (skips if V is missing)
V=/path/to/v scripts/golden.sh calc    # quick loop on one or more programs
```

## What is covered (milestone 1)

| Area | Go | V output |
|---|---|---|
| Functions | multiple returns, named results, variadics, recursion, closures | multi-return, `...T`, `fn [captures] ()` |
| Closures | capture by reference | mutated captures move to a heap box (`Go2vBox[T]`) so Go semantics hold |
| Control flow | if/else with init, for (3 forms + `range n`), labels, switch (tag, tagless, fallthrough), type switch | `if`, C-style `for`, `match`, if-chains, `match x { T {} }` |
| Types | structs, methods (value/pointer receivers), embedding, anonymous structs, named slices | structs with `pub mut:`, `(mut r T)` only when the method mutates |
| Collections | slices (aliasing, append, copy, slicing), arrays, maps (comma-ok, delete, range) | V arrays (`unsafe {}` where Go aliases), fixed arrays, maps |
| Constants | `iota`, typed/untyped consts, shifts | values computed by `go/types`, typed per use site |
| Pointers | `&x`, `*p`, `new`, nil checks, linked structures | references, `unsafe { nil }` |
| Interfaces | implicit implementation, embedding, type assertions, comma-ok | V interfaces (`mut:` methods inferred), `is` / smart casts |
| Errors | `error`, `errors.New`, `fmt.Errorf`, custom error types | Go funcs returning `error` become V result types `!T`; `if err != nil { return ..., err }` folds to `call()!`, other handling to `call() or { ... }` |
| defer | function-scoped, args evaluated at defer time, defers in loops | V `defer {}` or a per-function defer stack |
| fmt | Println/Printf/Sprintf/Errorf with `%v %+v %d %s %q %x %f %t %c %T`, widths, precision | string expressions that reproduce Go's exact output (float `%v` rules, `[a b]`, `map[k:v]` with sorted keys, `{f1 f2}`, Stringer/Error methods) |
| stdlib | strings, strconv, sort, math, unicode, os basics, strings.Builder | V builtins / modules, small generated helpers |

Mutability is inferred: a variable, parameter or receiver is `mut` only when the Go code
assigns it, mutates through it, takes its address or calls a mutating method on it.

## Known gaps (tracked for later milestones)

- V `int` is 32-bit; Go `int` maps to V `int`. Use `int64` in Go where 64-bit range matters.
- Partial results returned together with a non-nil error are dropped (V results carry either).
- `interface{}`/`any`, nil interface values, `recover`, `goto` and generics are not supported yet.
- Goroutines/channels/select have a first-pass mapping (`spawn`, `chan`) but are untested (milestone 3).
- Single-package translation; cross-package imports and the wider stdlib come next.

## Roadmap

1. **Core transpiler** with golden tests (this milestone).
2. **Self-hosting**: go2v translates itself and the V build passes the same tests.
3. **Concurrency, generics, stdlib**: goroutines, channels, select, sync, generics, fmt/strings/os/io/json/net/http.
4. **[picoclaw](https://github.com/sipeed/picoclaw)**: transpile it and run its main flows in V.
