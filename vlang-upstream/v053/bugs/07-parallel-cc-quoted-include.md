# 07. `-parallel-cc` silently falls back to one C file when a module has a quoted `#include "x.h"`

| | |
|---|---|
| Area | builder: -parallel-cc |
| V 0.5.3 (c53fad0, latest release) | Reproduces (no unit files, no message) |
| V 0.5.2 (7647ce1) | n/a (flag is new) |
| Repro | [`repros/07-parallel-cc-quoted-include/`](../repros/07-parallel-cc-quoted-include/) |

### Minimal repro

```v
// h.h
static inline int seven(void) { return 7; }

// main.v
module main

#flag -I @DIR
#include "h.h"

fn C.seven() int

fn main() {
	println(C.seven())
}
```

Run: `check.sh <v> 07`

### Expected

```
`v -parallel-cc -showcc .` compiles `unit_0.c` .. `unit_N.c` in parallel (it does with `#include <h.h>`).
```

### Actual (V 0.5.3)

```
One monolithic C file, compiled serially, with no warning. Changing the include to `#include <h.h>` gives `unit_0.c` .. `unit_4.c`.
```

### Notes

For a large program this is the difference between a parallel and a serial C build, and nothing says why. A warning naming the header would help, or treat quoted includes like angle ones when the header is under `#flag -I`.
