# 21. `select { m := <-ch {} }` with a `@[heap]` struct element generates invalid C

| | |
|---|---|
| Area | cgen: select |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | Fixed on master 951e940 |
| Repro | [`repros/21-select-recv-heap-struct.v`](../repros/21-select-recv-heap-struct.v) |

The receive variable is declared as a pointer (`main__Msg (*(m))`) but initialized with the struct value.

### Minimal repro

```v
@[heap]
struct Msg {
	n int
	s string
}

fn main() {
	ch := chan Msg{cap: 1}
	ch <- Msg{1, 'x'}
	select {
		m := <-ch {
			println(m.n)
		}
	}
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 21-select-recv-heap-struct.v` (or `repros/check.sh <v> 21`).

### Expected

```
1
```

### Actual (V 0.5.2)

```
C error: incompatible types when initializing type 'main__Msg *' using type 'main__Msg'
```

### go2v workaround

go2v receives into a predeclared temp `svN` (`transpiler/chanhelpers.go`, picoclaw part 4 branch).

### Upstream

No issue needed: current master (951e940) already gives the expected result. Upgrading go2v's pinned V would let us drop the workaround after re-running the goldens.
