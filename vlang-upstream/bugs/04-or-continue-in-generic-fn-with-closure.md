# 04. `or { continue }` rejected as "not within a loop" in a generic fn that holds a closure

| | |
|---|---|
| Area | checker: generics, closures |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | Fixed on master 951e940 |
| Repro | [`repros/04-or-continue-generic-closure.v`](../repros/04-or-continue-generic-closure.v) |

In a generic function that also contains a closure, `continue` (or `break`) inside an `or { }` block is rejected when the function is instantiated, even though the block is inside a `for` loop.

### Minimal repro

```v
fn get[T](x T) !T {
	return x
}

fn each[T](xs []T) int {
	mut n := 0
	for x in xs {
		y := get(x) or { continue }
		g := fn [y] [T]() T {
			return y
		}
		_ = g()
		n++
	}
	return n
}

fn main() {
	println(each([1, 2, 3]))
	println(each(['a']))
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 04-or-continue-generic-closure.v` (or `repros/check.sh <v> 04`).

### Expected

```
3
1
```

### Actual (V 0.5.2)

```
error: continue statement not within a loop
```

### go2v workaround

`findGenLitRanges` in `transpiler/errors.go` keeps such error-check patterns as explicit `if err != nil` code instead of folding them to `or { continue }` (commits 0298838, 010dc4a).

### Upstream

No issue needed: current master (951e940) already gives the expected result. Upgrading go2v's pinned V would let us drop the workaround after re-running the goldens.
