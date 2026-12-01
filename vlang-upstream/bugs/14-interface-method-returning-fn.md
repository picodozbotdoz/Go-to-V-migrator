# 14. `make() fn () int` in an interface is parsed as a void method followed by a field

| | |
|---|---|
| Area | parser/vfmt: interfaces |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | Fixed on master 951e940 (vfmt too) |
| Repro | [`repros/14-interface-method-returns-fn.v`](../repros/14-interface-method-returns-fn.v) |

An interface method whose return type is an inline fn type is misparsed: the method is read as returning void. `v fmt` on V 0.5.2 shows it by splitting the line into `make()` and `fn() int`.

### Minimal repro

```v
interface Maker {
	make() fn () int
}
struct Mk {}
fn (m Mk) make() fn () int {
	return fn () int { return 9 }
}
fn main() {
	mk := Maker(Mk{})
	f := mk.make()
	println(f())
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 14-interface-method-returns-fn.v` (or `repros/check.sh <v> 14`).

### Expected

```
9
```

### Actual (V 0.5.2)

```
error: `Mk` incorrectly implements method `make` of interface `Maker`: expected return type `void`
```

### go2v workaround

Fn-typed results in interface methods are named with a generated alias `Go2vFnT...` (`transpiler/transpiler.go`, commit 196273b).

### Upstream

No issue needed: current master (951e940) already gives the expected result. Upgrading go2v's pinned V would let us drop the workaround after re-running the goldens.
