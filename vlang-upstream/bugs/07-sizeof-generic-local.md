# 07. `sizeof(local)` of a generic-typed local returns the last instance's size

| | |
|---|---|
| Area | cgen: generics |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | Fixed on master 951e940 |
| Repro | [`repros/07-sizeof-generic-local.v`](../repros/07-sizeof-generic-local.v) |

`sizeof(y)` where `y` is a local of type `T` evaluates to the size of the last instantiated `T` in every instance.

### Minimal repro

```v
fn sz[T](x T) int {
	y := x
	return int(sizeof(y))
}

fn main() {
	println(sz(u8(1)))
	println(sz(u64(1)))
	println(sz([4]u64{}))
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 07-sizeof-generic-local.v` (or `repros/check.sh <v> 07`).

### Expected

```
1
8
32
```

### Actual (V 0.5.2)

```
32
32
32
```

### go2v workaround

Captured type-param values are copied with `go2v.dup[T](x)` instead of `memdup(&x, sizeof(x))` (`transpiler/vlib/go2v/go2v.v`, picoclaw part 4 branch).

### Upstream

No issue needed: current master (951e940) already gives the expected result. Upgrading go2v's pinned V would let us drop the workaround after re-running the goldens.
