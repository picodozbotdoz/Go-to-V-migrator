# 13. A struct literal with a fixed-array field and a closure field emits `_t->f = {...}`

| | |
|---|---|
| Area | cgen: struct literals |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | Fixed on master 951e940 |
| Repro | [`repros/13-fixed-array-field-with-closure.v`](../repros/13-fixed-array-field-with-closure.v) |

When a `&Struct{...}` literal also holds a closure, V assigns the fields one by one, and the fixed-array field becomes `_t1->f = {1, 2};`, which is not valid C.

### Minimal repro

```v
struct Rec {
	f  [2]int
	cb fn () int = unsafe { nil }
}

fn main() {
	x := 5
	r := &Rec{
		f:  [1, 2]!
		cb: fn [x] () int {
			return x
		}
	}
	println(r.f)
	println(r.cb())
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 13-fixed-array-field-with-closure.v` (or `repros/check.sh <v> 13`).

### Expected

```
[1, 2]
5
```

### Actual (V 0.5.2)

```
C error: expected expression before '{' token  (`_t1->f = {1, 2};`)
```

### go2v workaround

Fixed-array fields are assigned after the literal (`transpiler/expr.go`, commit fe8b608).

### Upstream

No issue needed: current master (951e940) already gives the expected result. Upgrading go2v's pinned V would let us drop the workaround after re-running the goldens.
