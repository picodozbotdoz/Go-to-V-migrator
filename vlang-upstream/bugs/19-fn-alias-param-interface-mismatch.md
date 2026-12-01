# 19. Method taking a fn-type alias with a struct param does not match the identical interface method

| | |
|---|---|
| Area | checker: interfaces |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | Fixed on master 951e940 |
| Repro | [`repros/19-fn-alias-param-interface.v`](../repros/19-fn-alias-param-interface.v) |

An interface method `run(cb Cb) int` where `type Cb = fn (Opts) int` is not matched by a struct method with the same signature.

### Minimal repro

```v
struct Opts {
	n int
}

type Cb = fn (Opts) int

interface Runner {
	run(cb Cb) int
}

struct Rn {}

fn (r Rn) run(cb Cb) int {
	return cb(Opts{4})
}

fn main() {
	x := Runner(Rn{})
	println(x.run(fn (o Opts) int {
		return o.n
	}))
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 19-fn-alias-param-interface.v` (or `repros/check.sh <v> 19`).

### Expected

```
4
```

### Actual (V 0.5.2)

```
error: `Rn` incorrectly implements method `run` of interface `Runner`: expected `fn (Opts) int`, not `fn (Opts) int` for parameter 1
```

### go2v workaround

Named fn types are spelled inline in methods, interfaces, nil stubs and forwarders (`paramVType` in `transpiler/transpiler.go`, commit 010dc4a).

### Upstream

No issue needed: current master (951e940) already gives the expected result. Upgrading go2v's pinned V would let us drop the workaround after re-running the goldens.
