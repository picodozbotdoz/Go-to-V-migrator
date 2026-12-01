# 23. builtin declares `C.syscall` as returning `i32`, truncating 64-bit results

| | |
|---|---|
| Area | vlib/builtin: C declarations |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | **Still present on master 951e940** |
| Upstream | [vlang/v#33165](https://github.com/vlang/v/issues/33165) |
| Repro | [`repros/23-syscall-i32.c.v`](../repros/23-syscall-i32.c.v) |

`vlib/builtin/cfns.c.v` declares `fn C.syscall(number i32, va ...voidptr) i32`. C's `syscall()` returns `long`, so results such as addresses from `SYS_mmap` are truncated to 32 bits (and negative). Redeclaring it in user code with `i64` works, which shows the builtin declaration is the problem.

### Minimal repro

```v
#include <sys/syscall.h>

fn main() {
	// SYS_mmap returns a 64-bit address (C `long`), but builtin declares
	// `fn C.syscall(number i32, va ...voidptr) i32`, so the result is truncated.
	p := unsafe { C.syscall(C.SYS_mmap, voidptr(0), voidptr(4096), voidptr(3), voidptr(0x22),
		voidptr(-1), voidptr(0)) }
	println(p)
	println(typeof(p).name)
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 23-syscall-i32.c.v` (or `repros/check.sh <v> 23`).

### Expected

```
A 64-bit address (e.g. 140680214765568), type i64
```

### Actual (V 0.5.2)

```
-483176448 / i32 (value varies)
```

### go2v workaround

`transpiler/vlib/go_syscall/syscall.v` calls `i64(C.syscall(...))`, which still truncates: the go2v shim should declare its own wrapper returning i64 (follow-up).

### Upstream issue

Filed as [vlang/v#33165](https://github.com/vlang/v/issues/33165) on 2026-12-01 (no duplicate found). Text as filed:

**Title:** builtin declares `C.syscall` as returning i32; 64-bit results are truncated

**Body:**

V version: master 951e940 (also V 0.5.2), Linux x86_64.

`vlib/builtin/cfns.c.v` has:

```v
fn C.syscall(number i32, va ...voidptr) i32
```

but C's `long syscall(long number, ...)` returns `long`. Results that need 64 bits, such as the address returned by `SYS_mmap`, are truncated:

```v
#include <sys/syscall.h>

fn main() {
	p := unsafe { C.syscall(C.SYS_mmap, voidptr(0), voidptr(4096), voidptr(3), voidptr(0x22),
		voidptr(-1), voidptr(0)) }
	println(p)
	println(typeof(p).name)
}
```

Expected: a 64-bit address and type `i64`. Actual: a negative 32-bit number (e.g. `-483176448`) and `i32`. Redeclaring `fn C.syscall(number i64, va ...voidptr) i64` in user code prints the correct address.

Suggested fix: declare it as `fn C.syscall(number i64, va ...voidptr) i64` (C `long` on LP64), and update the callers in vlib.
