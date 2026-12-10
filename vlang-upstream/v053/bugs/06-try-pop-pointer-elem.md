# 06. `ch.try_pop(mut rv)` on a `chan &T` is rejected: "cannot use `T` as argument (`&T` expected)"

| | |
|---|---|
| Area | checker: channel methods |
| V 0.5.3 (c53fad0, latest release) | Reproduces (checker error) |
| V 0.5.2 (7647ce1) | Accepted, but crashes at run time |
| Repro | [`repros/06-try-pop-pointer-elem.v`](../repros/06-try-pop-pointer-elem.v) |

### Minimal repro

```v
struct Item {
	x int
}

fn main() {
	ch := chan &Item{cap: 1}
	s := &Item{7}
	ch <- s
	mut rv := &Item(unsafe { nil })
	ok := ch.try_pop(mut rv)
	println(ok)
	println(rv.x)
}
```

Run: `check.sh <v> 06`

### Expected

```
true
7
```

### Actual (V 0.5.3)

```
06-try-pop-pointer-elem.v:10:23: error: cannot use `Item` as argument for `try_pop` (`&Item` expected)
```

### Notes

`rv` is `&Item`, as the message asks for; the checker seems to dereference the argument type once. V 0.5.2 accepted the call but crashed at run time, so this has never worked.
