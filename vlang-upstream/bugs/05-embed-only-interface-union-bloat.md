# 05. An interface with only embedded interfaces gets every interface-cast type in its C union

| | |
|---|---|
| Area | cgen: interfaces |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | Fixed on master 951e940 (new interface layout, no per-type union) |
| Repro | [`repros/05-embed-only-interface-union.v`](../repros/05-embed-only-interface-union.v) |

`interface ReadCloser { Reader Closer }` has no methods of its own. V treats it like an empty interface when collecting implementers, so its C union lists every type that is ever cast to any interface in the program (builtin types included), not just types that implement Reader and Closer. In a large program this produced huge C and OOM. To see it, generate C (`v -o x.c`) and look at `struct main__ReadCloser`.

### Minimal repro

```v
interface Reader {
	read() int
}

interface Closer {
	close()
}

interface ReadCloser {
	Reader
	Closer
}

interface Stringish {
	str() string
}

struct File {}

fn (f File) read() int {
	return 1
}

fn (f File) close() {}

struct Unrelated {
	a int
}

fn (u Unrelated) str() string {
	return 'u'
}

fn use(rc ReadCloser) int {
	return rc.read()
}

fn main() {
	println(use(File{}))
	s := Stringish(Unrelated{})
	println(s.str())
	rc := ReadCloser(File{})
	_ = rc
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 05-embed-only-interface-union.v` (or `repros/check.sh <v> 05`).

### Expected

```
The union lists `main__File` only, like `main__Reader`.
```

### Actual (V 0.5.2)

```
The union lists `main__File`, `main__Unrelated`, `array`, `map`, `None__`, `Error`, `strconv__*`, `builtin__closure__*` and about 50 more (and this repro also fails at the C stage).
```

### go2v workaround

Interfaces with only embeds repeat one embedded method as an own method (`repeatedEmbedMethod` in `transpiler/transpiler.go`, commit 95b013b); hand-written shims in `transpiler/vlib/go_io/io.v` do the same.

### Upstream

No issue needed: current master (951e940) already gives the expected result. Upgrading go2v's pinned V would let us drop the workaround after re-running the goldens.
