# 08. `(<-ch).method()` on an interface channel receives twice

| | |
|---|---|
| Area | cgen: channels |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | Fixed on master 951e940 |
| Repro | [`repros/08-paren-chan-recv-method.v`](../repros/08-paren-chan-recv-method.v) |

Calling a method directly on a received interface value pops two values from the channel: the method runs on the second one and the first is lost.

### Minimal repro

```v
interface Namer {
	name() string
}

struct Dog {
	n string
}

fn (d Dog) name() string {
	return d.n
}

fn main() {
	ch := chan Namer{cap: 2}
	ch <- Namer(Dog{'a'})
	ch <- Namer(Dog{'b'})
	println((<-ch).name())
	println(ch.len)
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 08-paren-chan-recv-method.v` (or `repros/check.sh <v> 08`).

### Expected

```
a
1
```

### Actual (V 0.5.2)

```
b
0
```

### go2v workaround

Not worked around in the transpiler yet; go2v binds bare receives to a temp in most positions (commit 3bccfa6), and goldens avoid this shape.

### Upstream

No issue needed: current master (951e940) already gives the expected result. Upgrading go2v's pinned V would let us drop the workaround after re-running the goldens.
