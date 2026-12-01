# 10. A non-struct type (int alias) that implements IError cannot be used as an error

| | |
|---|---|
| Area | cgen: IError |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | **Still present on master 951e940** (now a run-time panic) |
| Upstream | [vlang/v#33164](https://github.com/vlang/v/issues/33164) |
| Repro | [`repros/10-alias-ierror.v`](../repros/10-alias-ierror.v) |

A type alias such as `type Code = int` with `msg()` and `code()` methods passes the checker as an `IError`, but V 0.5.2 generates C that names an undeclared `main__Code` in the IError union. On current master the program compiles but `err.msg()` panics at run time.

### Minimal repro

```v
type Code = int

fn (c Code) msg() string {
	return 'code ${int(c)}'
}

fn (c Code) code() int {
	return int(c)
}

fn fail() ! {
	return IError(Code(7))
}

fn main() {
	fail() or { println(err.msg()) }
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 10-alias-ierror.v` (or `repros/check.sh <v> 10`).

### Expected

```
code 7
```

### Actual (V 0.5.2)

```
V 0.5.2: C error: unknown type name 'main__Code'.
master 951e940: V panic: interface method IError.msg not implemented
```

### go2v workaround

Non-struct types that implement `error` are boxed in a generated `<T>ErrBox` struct (`transpiler/transpiler.go`, commit e63bce5).

### Upstream issue

Filed as [vlang/v#33164](https://github.com/vlang/v/issues/33164) on 2026-12-01 (no duplicate found). Text as filed:

**Title:** Non-struct type implementing IError: C error on 0.5.2, `IError.msg not implemented` panic on master

**Body:**

V version: master 951e940 (also V 0.5.2 7647ce1), Linux x86_64, tcc and gcc.

A type alias of `int` that has `msg()` and `code()` passes the checker as an `IError`, but cannot be used as one.

```v
type Code = int

fn (c Code) msg() string {
	return 'code ${int(c)}'
}

fn (c Code) code() int {
	return int(c)
}

fn fail() ! {
	return IError(Code(7))
}

fn main() {
	fail() or { println(err.msg()) }
}
```

Expected: `code 7`.

Actual on master: `V panic: interface method IError.msg not implemented`. On 0.5.2 the C did not compile (`unknown type name 'main__Code'` in the IError union).

If non-struct implementers are not meant to be supported, a checker error would be better than a run-time panic. Related but different: #32893 (struct pushed into `[]IError`).
