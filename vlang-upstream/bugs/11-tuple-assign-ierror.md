# 11. `a, e = a + 1, error(..)` assigns the wrong value to the IError variable

| | |
|---|---|
| Area | cgen: multi-assign |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | Fixed on master 951e940 |
| Repro | [`repros/11-tuple-assign-ierror.v`](../repros/11-tuple-assign-ierror.v) |

A parallel assignment of an int and an `IError` generates C that assigns the int to the `IError` variable.

### Minimal repro

```v
fn f() !int {
	mut a := 1
	mut e := IError(none)
	a, e = a + 1, error('boom')
	if e.msg() != '' {
		return e
	}
	return a
}

fn main() {
	x := f() or {
		println('err: ${err}')
		return
	}
	println(x)
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 11-tuple-assign-ierror.v` (or `repros/check.sh <v> 11`).

### Expected

```
err: boom
```

### Actual (V 0.5.2)

```
C error: incompatible types when assigning to type 'IError' from type 'int'
```

### go2v workaround

`return a, err`-style tuple assignments are evaluated into temps and stored one by one (`transpiler/stmt.go`, commit 010dc4a).

### Upstream

No issue needed: current master (951e940) already gives the expected result. Upgrading go2v's pinned V would let us drop the workaround after re-running the goldens.
