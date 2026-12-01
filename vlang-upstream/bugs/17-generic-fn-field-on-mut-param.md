# 17. Calling a fn field of a generic struct through a `mut` parameter emits `h.f()` on a pointer

| | |
|---|---|
| Area | cgen: generics, fn fields |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | Fixed on master 951e940 |
| Repro | [`repros/17-generic-fn-field-mut-param.v`](../repros/17-generic-fn-field-mut-param.v) |

For `mut h Holder[T]`, `h.f(x)` is generated as `h.f(x)` although `h` is a pointer in C.

### Minimal repro

```v
struct Holder[T] {
	f fn (T) T = unsafe { nil }
}

fn call[T](mut h Holder[T], x T) T {
	return h.f(x)
}

fn main() {
	mut h := Holder[int]{
		f: fn (x int) int {
			return x * 2
		}
	}
	println(call(mut h, 21))
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 17-generic-fn-field-mut-param.v` (or `repros/check.sh <v> 17`).

### Expected

```
42
```

### Actual (V 0.5.2)

```
C error: 'h' is a pointer; did you mean to use '->'?
```

### go2v workaround

The call goes through a local copy of the field (commit 6ca9e9b).

### Upstream

No issue needed: current master (951e940) already gives the expected result. Upgrading go2v's pinned V would let us drop the workaround after re-running the goldens.
