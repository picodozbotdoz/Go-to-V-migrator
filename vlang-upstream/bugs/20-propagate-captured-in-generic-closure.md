# 20. `q := f()!` captured by a generic closure is re-checked inside the closure

| | |
|---|---|
| Area | checker: generics, closures |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | Fixed on master 951e940 |
| Repro | [`repros/20-propagate-capture-generic-closure.v`](../repros/20-propagate-capture-generic-closure.v) |

When a closure in a generic function captures a variable declared with `!` propagation, V re-checks the declaring expression in the closure's context and reports that the closure must return a Result.

### Minimal repro

```v
fn get[T](x T) !T {
	return x
}

fn twice[T](x T) !T {
	q := get(x)!
	g := fn [q] [T]() T {
		return q
	}
	return g()
}

fn main() {
	println(twice(1)!)
	println(twice('s')!)
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 20-propagate-capture-generic-closure.v` (or `repros/check.sh <v> 20`).

### Expected

```
1
s
```

### Actual (V 0.5.2)

```
error: to propagate the Result call, `anon_fn_..._T_90` must return a Result
```

### go2v workaround

Such variables are predeclared (`mut q := zero`) and assigned afterwards (`transpiler/stmt.go`, commit 010dc4a).

### Upstream

No issue needed: current master (951e940) already gives the expected result. Upgrading go2v's pinned V would let us drop the workaround after re-running the goldens.
