# V 0.5.3 bugs found while porting go2v

Found 2026-12-10 while moving go2v from V 0.5.2 to V 0.5.3 (the first release on the V3 compiler).
Each bug has a minimal repro checked on V 0.5.3 c53fad0 and V 0.5.2 7647ce1 (linux amd64).
Re-run all of them with `./check.sh /path/to/v` (or one: `./check.sh /path/to/v 03`).
None of these matched an existing vlang/v issue in a search on 2026-12-10.

| # | Bug | Area | vs 0.5.2 |
|---|---|---|---|
| 01 | [`(x as string).str()` on an interface emits C that reads `_object_is_boxed` off a `string`](bugs/01-as-string-str.md) | cgen: interface `as` cast | regression |
| 02 | [`$if T is $struct` is true when `T` is `IError`](bugs/02-comptime-struct-ierror.md) | comptime type checks | regression |
| 03 | [`match (a << 4) \| b {` fails to parse](bugs/03-match-paren-shift-or.md) | parser | regression |
| 04 | [Explicit generic argument `chan []int` produces an unresolved `Holder_T` C type](bugs/04-generic-arg-chan-slice.md) | generics / cgen | regression |
| 05 | [A generic struct instantiated with `chan int` links without `sync__new_channel_st`](bugs/05-generic-arg-chan-link.md) | markused / generics | regression |
| 06 | [`ch.try_pop(mut rv)` on a `chan &T` is rejected: "cannot use `T` as argument (`&T` expected)"](bugs/06-try-pop-pointer-elem.md) | checker: channel methods | still broken |
| 07 | [`-parallel-cc` silently falls back to one C file when a module has a quoted `#include "x.h"`](bugs/07-parallel-cc-quoted-include.md) | builder: -parallel-cc | new |
| 08 | [`==` on a struct with an interface field is lowered inline over every implementer, recursively: C grows 4x per level](bugs/08-iface-eq-exponential.md) | transform: interface equality | regression |
| 09 | [Interpolating an `IError` costs O(error types x type graph) when error types lack `str()`](bugs/09-ierror-str-quadratic.md) | markused: implicit interface str | regression |

Not reported here (no small repro yet, or by design): the V 0.5.3 compiler itself is built without a GC
(`-gc none` is forced when building `cmd/v`), so a very large program (picoclaw translated to V, ~400 modules)
needs more than 55 GB to build; `v -check` instantiates every generic body; `unsafe { unsafe { .. } }` and
expressions nested over 100 levels are now rejected.
