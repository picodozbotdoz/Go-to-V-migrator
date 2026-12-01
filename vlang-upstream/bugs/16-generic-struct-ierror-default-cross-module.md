# 16. Generic struct field `err IError = none` renders `InvalidType` when instantiated from another module

| | |
|---|---|
| Area | cgen: generics, defaults |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | Fixed on master 951e940 |
| Repro | [`repros/16-generic-ierror-default-cross-module`](../repros/16-generic-ierror-default-cross-module) |

A generic struct with a defaulted `IError` field, declared in one module and instantiated in another, generates C that casts `InvalidType`.

### Minimal repro

`main.v`:

```v
module main

import gen

fn main() {
	r := gen.Res[int]{
		val: 3
	}
	println(r.val)
	println(r.err is none)
}
```

`gen/gen.v`:

```v
module gen
pub struct Res[T] {
pub mut:
	val T
	err IError = none
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 16-generic-ierror-default-cross-module` (or `repros/check.sh <v> 16`).

### Expected

```
3
true
```

### Actual (V 0.5.2)

```
C error: 'InvalidType' undeclared
```

### go2v workaround

Such fields become `go2v.ErrBox` and are accessed through `.e` (`errBoxField`, commit 55f9a55).

### Upstream

No issue needed: current master (951e940) already gives the expected result. Upgrading go2v's pinned V would let us drop the workaround after re-running the goldens.
