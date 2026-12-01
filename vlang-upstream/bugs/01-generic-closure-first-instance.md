# 01. Generic closure body is checked and generated with the first instance's types only

| | |
|---|---|
| Area | checker/cgen: generics, closures |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | Fixed on master 951e940 |
| Repro | [`repros/01-generic-closure-struct-literal.v`](../repros/01-generic-closure-struct-literal.v) |

A closure inside a generic function that declares `[T]` is checked once, for the first instantiation of the enclosing function. Later instances reuse its types: struct literals, interface casts and multi-return types inside the closure all name the first instance, and the C for the second instance references a type that was never declared.

### Minimal repro

```v
// generic closure: struct literal uses first instance
struct Box[T] {
	v T
}

fn wrap[T](x T) string {
	f := fn [x] [T]() string {
		b := Box[T]{
			v: x
		}
		return typeof(b).name
	}
	return f()
}

fn main() {
	println(wrap[int](1))
	println(wrap[string]('a'))
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 01-generic-closure-struct-literal.v` (or `repros/check.sh <v> 01`).

### Expected

```
Box[int]
Box[string]
```

### Actual (V 0.5.2)

```
C error: unknown type name 'main__Box_T_string'; did you mean 'main__Box_T_int'?
```

### go2v workaround

`transpiler/mono.go` (commit 0883ddf): monomorphizes generic closures over the enclosing declaration's instances and picks the concrete closure at run time. Non-mono generic closures are hoisted to a top-level generic fn `go2v_gclo_N[T]` (`hoistGenericClosure` in `transpiler/expr.go`, picoclaw part 4 branch). Goldens: generic_closure, generic_closure_ptrbox, generic_closure_insts.

### Upstream

No issue needed: current master (951e940) already gives the expected result. Upgrading go2v's pinned V would let us drop the workaround after re-running the goldens.
