# 06. `Iface(h(x))` inside a generic fn reuses the first instance's cast

| | |
|---|---|
| Area | cgen: generics, interfaces |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | Fixed on master 951e940 |
| Repro | [`repros/06-generic-iface-cast.v`](../repros/06-generic-iface-cast.v) |

Casting the result of a call that returns a type parameter to an interface, in place, uses the first instantiation's cast for all instantiations. The same happens for `Any(x)` in methods of generic structs and for casts of generic box literals.

### Minimal repro

```v
interface Shower {
	show() string
}

struct Aa {}

fn (a Aa) show() string {
	return 'Aa'
}

struct Bb {}

fn (b Bb) show() string {
	return 'Bb'
}

fn h[T](x T) T {
	return x
}

fn conv[T](x T) string {
	s := Shower(h(x))
	return s.show()
}

fn main() {
	println(conv(Aa{}))
	println(conv(Bb{}))
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 06-generic-iface-cast.v` (or `repros/check.sh <v> 06`).

### Expected

```
Aa
Bb
```

### Actual (V 0.5.2)

```
Bb
Bb   (tcc also rejects the C; cc compiles it)
```

### go2v workaround

Casts go through a temp or a generic helper: `hoistingTP` in `transpiler/expr.go` (commit 0298838), the `gbx` box local in `transpiler/expr.go`, `go2v.any_of` in `transpiler/reflect.go`, and inlined sends on interface-element channels (`go2v_chsend`).

### Upstream

No issue needed: current master (951e940) already gives the expected result. Upgrading go2v's pinned V would let us drop the workaround after re-running the goldens.
