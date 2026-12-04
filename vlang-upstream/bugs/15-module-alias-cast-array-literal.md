# 15. `mod.Alias([]u8{len: n})` gives the element type the module prefix

| | |
|---|---|
| Area | parser/vfmt: casts |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | Fixed on master 951e940 (vfmt too) |
| Repro | [`repros/15-module-alias-cast-array`](../repros/15-module-alias-cast-array) |

Casting an array literal to an array alias from another module parses `[]u8` as `[]mod.u8`. `v fmt` on V 0.5.2 rewrites the source to `[]bytesx.u8`, which then fails differently.

### Minimal repro

`main.v`:

```v
module main
import bytesx
fn main() {
	n := 3
	b := bytesx.Bytes([]u8{len: n})
	println(b.len)
}
```

`bytesx/b.v`:

```v
module bytesx
pub type Bytes = []u8
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 15-module-alias-cast-array` (or `repros/check.sh <v> 15`).

### Expected

```
3
```

### Actual (V 0.5.2)

```
error: unknown type `bytesx.u8`.
```

### go2v workaround

The literal goes through a call: `go2v.non_nil(...)` (`transpiler/expr.go`, commit 692cf28).

### Upstream

No issue needed: current master (951e940) already gives the expected result. Upgrading go2v's pinned V would let us drop the workaround after re-running the goldens.
