# 18. A `__global` with an inferred type is unknown to files checked before its own

| | |
|---|---|
| Area | checker: globals |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | Fixed on master 951e940 |
| Repro | [`repros/18-global-later-file`](../repros/18-global-later-file) |

`__global late_global = compute()` declared in `b.v` is an undefined ident in `a.v` of the same module.

### Minimal repro

`a.v`:

```v
module main

fn main() {
	println(late_global)
}
```

`b.v`:

```v
module main

__global late_global = compute()
fn compute() int {
	return 5
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 18-global-later-file` (or `repros/check.sh <v> 18`).

### Expected

```
5
```

### Actual (V 0.5.2)

```
error: undefined ident: `late_global`
```

### go2v workaround

Globals are declared with an explicit type and initialized in the module `init()` (`transpiler/transpiler.go`, commit f0c1335).

### Upstream

No issue needed: current master (951e940) already gives the expected result. Upgrading go2v's pinned V would let us drop the workaround after re-running the goldens.
