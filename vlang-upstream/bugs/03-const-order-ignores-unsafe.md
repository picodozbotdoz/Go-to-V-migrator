# 03. Const initialization order ignores references inside `unsafe { }`

| | |
|---|---|
| Area | checker: const dependency order |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | Fixed on master 951e940 |
| Repro | [`repros/03-const-order-unsafe.v`](../repros/03-const-order-unsafe.v) |

The dependency sort for module constants does not look inside `unsafe { }` blocks, so a const that reads another const only through `unsafe` can be initialized first and sees the zero value.

### Minimal repro

```v
const b = unsafe { a }
const a = f()

fn f() int {
	return 42
}

fn main() {
	println(b)
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 03-const-order-unsafe.v` (or `repros/check.sh <v> 03`).

### Expected

```
42
```

### Actual (V 0.5.2)

```
0
```

### go2v workaround

Package variables whose initializer reads another package var (`refsPkgVar`) or calls a function (`callsFunc`) become `__global`s set in the module `init()` in Go's InitOrder (`transpiler/transpiler.go`, commit 010dc4a). Found when self-hosted math/big printed 3.5 as 7.

### Upstream

No issue needed: current master (951e940) already gives the expected result. Upgrading go2v's pinned V would let us drop the workaround after re-running the goldens.
