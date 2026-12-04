# 02. `f(unsafe { a }) == f(unsafe { b })` is folded to `true`

| | |
|---|---|
| Area | transformer: constant folding |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | Fixed on master 951e940 |
| Repro | [`repros/02-eq-fold-unsafe.v`](../repros/02-eq-fold-unsafe.v) |

The transformer folds `x == x` by comparing the printed form of both operands, and `unsafe { ... }` prints without its body. Two different calls that differ only inside an `unsafe` block are therefore treated as the same expression and the comparison becomes `true`. Wrapping the left operand in parentheses changes the printed form and avoids the fold.

### Minimal repro

```v
struct Ptr {
	p voidptr
}

fn id(x Ptr) voidptr {
	return x.p
}

fn main() {
	a := 1
	b := 2
	println(id(unsafe { Ptr{ p: &a } }) == id(unsafe { Ptr{ p: &b } }))
	println((id(unsafe { Ptr{ p: &a } })) == id(unsafe { Ptr{ p: &b } }))
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 02-eq-fold-unsafe.v` (or `repros/check.sh <v> 02`).

### Expected

```
false
false
```

### Actual (V 0.5.2)

```
true
false
```

### go2v workaround

`binary()` in `transpiler/expr.go` parenthesizes the left operand of `==`/`!=` when either side holds `unsafe {` (commit 2b98205). Golden eq_unsafe_operands. Found by the self-host run: embedded-method forwarders disappeared.

### Upstream

No issue needed: current master (951e940) already gives the expected result. Upgrading go2v's pinned V would let us drop the workaround after re-running the goldens.
