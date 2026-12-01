# 12. A global fixed array of dynamic arrays is emitted as a non-constant static initializer

| | |
|---|---|
| Area | cgen: globals |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | Fixed on master 951e940 |
| Repro | [`repros/12-global-fixed-array-of-arrays.v`](../repros/12-global-fixed-array-of-arrays.v) |

`__global g = [2][]int{}` produces a C static initializer that calls `new_array_noscan`, which C rejects.

### Minimal repro

```v
__global g = [2][]int{}
fn main() {
	println(g)
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 12-global-fixed-array-of-arrays.v` (or `repros/check.sh <v> 12`).

### Expected

```
[[], []]
```

### Actual (V 0.5.2)

```
C error: initializer element is not constant
```

### go2v workaround

Such package vars are initialized in the module `init()` (`arrOfSliced` in `transpiler/mut.go`, commit 010dc4a). The related nested fixed-array literal in a const initializer (`unicode.TurkishCase`) did not reproduce in isolation.

### Upstream

No issue needed: current master (951e940) already gives the expected result. Upgrading go2v's pinned V would let us drop the workaround after re-running the goldens.
