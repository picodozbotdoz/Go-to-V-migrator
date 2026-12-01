# V compiler bugs hit by go2v

Bugs in the V compiler and vlib that go2v ran into while transpiling itself and picoclaw, each reduced to a minimal repro, with the workaround go2v uses.

Every repro was run on 2026-12-01 against:

- **V 0.5.2 (7647ce1)**, the version pinned in CI (`.github/workflows/ci.yml`). All 23 reproduce.
- **V master 951e940**, built from source the same day. 21 of 23 are fixed there; **#10 and #23 still reproduce**; they are filed upstream as [vlang/v#33164](https://github.com/vlang/v/issues/33164) and [vlang/v#33165](https://github.com/vlang/v/issues/33165).

Re-check all repros with another V: `repros/check.sh /path/to/v` (or `repros/check.sh /path/to/v 07 10` for some).

| # | Bug | Area | Status on master |
|---|---|---|---|
| [01](bugs/01-generic-closure-first-instance.md) | Generic closure body is checked and generated with the first instance's types only | checker/cgen: generics, closures | Fixed on master 951e940 |
| [02](bugs/02-eq-fold-unsafe-operands.md) | `f(unsafe { a }) == f(unsafe { b })` is folded to `true` | transformer: constant folding | Fixed on master 951e940 |
| [03](bugs/03-const-order-ignores-unsafe.md) | Const initialization order ignores references inside `unsafe { }` | checker: const dependency order | Fixed on master 951e940 |
| [04](bugs/04-or-continue-in-generic-fn-with-closure.md) | `or { continue }` rejected as "not within a loop" in a generic fn that holds a closure | checker: generics, closures | Fixed on master 951e940 |
| [05](bugs/05-embed-only-interface-union-bloat.md) | An interface with only embedded interfaces gets every interface-cast type in its C union | cgen: interfaces | Fixed on master 951e940 (new interface layout, no per-type union) |
| [06](bugs/06-generic-iface-cast-first-instance.md) | `Iface(h(x))` inside a generic fn reuses the first instance's cast | cgen: generics, interfaces | Fixed on master 951e940 |
| [07](bugs/07-sizeof-generic-local.md) | `sizeof(local)` of a generic-typed local returns the last instance's size | cgen: generics | Fixed on master 951e940 |
| [08](bugs/08-paren-chan-recv-method-pops-twice.md) | `(<-ch).method()` on an interface channel receives twice | cgen: channels | Fixed on master 951e940 |
| [09](bugs/09-label-c-keyword.md) | Loop labels are emitted into C verbatim, so a label named like a C keyword breaks the C build | cgen: labels | Fixed on master 951e940 |
| [10](bugs/10-non-struct-ierror.md) | A non-struct type (int alias) that implements IError cannot be used as an error | cgen: IError | Still present on master 951e940 (now a run-time panic) |
| [11](bugs/11-tuple-assign-ierror.md) | `a, e = a + 1, error(..)` assigns the wrong value to the IError variable | cgen: multi-assign | Fixed on master 951e940 |
| [12](bugs/12-global-fixed-array-of-arrays.md) | A global fixed array of dynamic arrays is emitted as a non-constant static initializer | cgen: globals | Fixed on master 951e940 |
| [13](bugs/13-fixed-array-field-with-closure.md) | A struct literal with a fixed-array field and a closure field emits `_t->f = {...}` | cgen: struct literals | Fixed on master 951e940 |
| [14](bugs/14-interface-method-returning-fn.md) | `make() fn () int` in an interface is parsed as a void method followed by a field | parser/vfmt: interfaces | Fixed on master 951e940 (vfmt too) |
| [15](bugs/15-module-alias-cast-array-literal.md) | `mod.Alias([]u8{len: n})` gives the element type the module prefix | parser/vfmt: casts | Fixed on master 951e940 (vfmt too) |
| [16](bugs/16-generic-struct-ierror-default-cross-module.md) | Generic struct field `err IError = none` renders `InvalidType` when instantiated from another module | cgen: generics, defaults | Fixed on master 951e940 |
| [17](bugs/17-generic-fn-field-on-mut-param.md) | Calling a fn field of a generic struct through a `mut` parameter emits `h.f()` on a pointer | cgen: generics, fn fields | Fixed on master 951e940 |
| [18](bugs/18-global-in-later-file.md) | A `__global` with an inferred type is unknown to files checked before its own | checker: globals | Fixed on master 951e940 |
| [19](bugs/19-fn-alias-param-interface-mismatch.md) | Method taking a fn-type alias with a struct param does not match the identical interface method | checker: interfaces | Fixed on master 951e940 |
| [20](bugs/20-propagate-captured-in-generic-closure.md) | `q := f()!` captured by a generic closure is re-checked inside the closure | checker: generics, closures | Fixed on master 951e940 |
| [21](bugs/21-select-recv-heap-struct.md) | `select { m := <-ch {} }` with a `@[heap]` struct element generates invalid C | cgen: select | Fixed on master 951e940 |
| [22](bugs/22-type-index-limit.md) | More than 65,535 types makes V panic in `new_type` | table: type registry | Fixed on master 951e940 (compiles) |
| [23](bugs/23-builtin-c-syscall-i32.md) | builtin declares `C.syscall` as returning `i32`, truncating 64-bit results | vlib/builtin: C declarations | Still present on master 951e940 |

## Seen but not reduced to a standalone repro

These were worked around in go2v but did not reproduce in a small program on V 0.5.2, so they have no file. They may need more context (large generated modules, `-gc boehm`, several modules):

- Generic closure passed straight into a generic call binds the closure's `[T]` to the callee's `T` (`funcLit` hoists to a `gfnN :=` pre-statement).
- Infinite recursion on generic struct fields like `Pair[K, V].element &Element[&Pair[K, V]]` (`transpiler/erased.go` stores them as `voidptr`, golden generic_cyclic_inst).
- `markused` time is cubic in the number of instantiations of one generic fn (go2v buckets hot calls: `go2v/buckets.v`).
- Two order-preserving array literals in one statement produce `volatilego2v__Any` (missing space) in C with the boehm GC temps.
- A fixed-array literal nested in another literal in a const initializer (`unicode.TurkishCase`).
- Assigning a fresh array to a `mut` array parameter; `Named{len: n}` for array aliases; an unnamed `&T` fn-type parameter after the first one.
- `exit` handlers crash while other threads are still running (go2v's `main` defers `go2v.main_exit()`).

## Language limits (not bugs)

go2v also works around documented V rules, which are not listed as bugs: IError cannot be in a multi-return, no nested `unsafe` blocks, one-letter capital names are reserved, interfaces cannot be converted to each other, `*_native.v` files are skipped, and statements cannot start with `(`.

## Note on bug reporting

On a C compiler error V uploads the generated C to bugs.vlang.io unless `V_C_ERROR_BUG_REPORT_DISABLED=1` is set. `check.sh` sets it.
