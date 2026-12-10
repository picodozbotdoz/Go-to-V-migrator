# V 0.5.3 bugs found while porting go2v

Found 2026-12-10 while moving go2v from V 0.5.2 to V 0.5.3 (the first release on the V3 compiler).
Each bug has a minimal repro checked on V 0.5.3 c53fad0 and V 0.5.2 7647ce1 (linux amd64).
Re-run all of them with `./check.sh /path/to/v` (or one: `./check.sh /path/to/v 03`).
None matched an existing vlang/v issue; all 9 were filed on 2026-12-10 (last column).

| # | Bug | Area | vs 0.5.2 | Issue |
|---|---|---|---|---|
| 01 | [`(x as string).str()` on an interface emits C that reads `_object_is_boxed` off a `string`](bugs/01-as-string-str.md) | cgen: interface `as` cast | regression | [vlang/v#33753](https://github.com/vlang/v/issues/33753) |
| 02 | [`$if T is $struct` is true when `T` is `IError`](bugs/02-comptime-struct-ierror.md) | comptime type checks | regression | [vlang/v#33754](https://github.com/vlang/v/issues/33754) |
| 03 | [`match (a << 4) \| b {` fails to parse](bugs/03-match-paren-shift-or.md) | parser | regression | [vlang/v#33752](https://github.com/vlang/v/issues/33752) |
| 04 | [Explicit generic argument `chan []int` produces an unresolved `Holder_T` C type](bugs/04-generic-arg-chan-slice.md) | generics / cgen | regression | [vlang/v#33755](https://github.com/vlang/v/issues/33755) |
| 05 | [A generic struct instantiated with `chan int` links without `sync__new_channel_st`](bugs/05-generic-arg-chan-link.md) | markused / generics | regression | [vlang/v#33759](https://github.com/vlang/v/issues/33759) |
| 06 | [`ch.try_pop(mut rv)` on a `chan &T` is rejected: "cannot use `T` as argument (`&T` expected)"](bugs/06-try-pop-pointer-elem.md) | checker: channel methods | still broken | [vlang/v#33757](https://github.com/vlang/v/issues/33757) |
| 07 | [`-parallel-cc` silently falls back to one C file when a module has a quoted `#include "x.h"`](bugs/07-parallel-cc-quoted-include.md) | builder: -parallel-cc | new | [vlang/v#33756](https://github.com/vlang/v/issues/33756) |
| 08 | [`==` on a struct with an interface field is lowered inline over every implementer, recursively: C grows 4x per level](bugs/08-iface-eq-exponential.md) | transform: interface equality | regression | [vlang/v#33758](https://github.com/vlang/v/issues/33758) |
| 09 | [Interpolating an `IError` costs O(error types x type graph) when error types lack `str()`](bugs/09-ierror-str-quadratic.md) | markused: implicit interface str | regression | [vlang/v#33760](https://github.com/vlang/v/issues/33760) |

Not reported here (no small repro yet, or by design): the V 0.5.3 compiler itself is built without a GC
(`-gc none` is forced when building `cmd/v`), so a very large program (picoclaw translated to V, ~400 modules)
needs more than 55 GB to build; `v -check` instantiates every generic body; `unsafe { unsafe { .. } }` and
expressions nested over 100 levels are now rejected.
