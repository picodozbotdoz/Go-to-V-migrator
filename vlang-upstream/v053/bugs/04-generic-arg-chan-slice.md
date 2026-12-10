# 04. Explicit generic argument `chan []int` produces an unresolved `Holder_T` C type

| | |
|---|---|
| Area | generics / cgen |
| V 0.5.3 (c53fad0, latest release) | Reproduces (C compile error) |
| V 0.5.2 (7647ce1) | Works (`Holder[chan []int]`) |
| Repro | [`repros/04-generic-arg-chan-slice.v`](../repros/04-generic-arg-chan-slice.v) |

### Minimal repro

```v
struct Holder[T] {
	v T
}

fn mk[T]() Holder[T] {
	return Holder[T]{}
}

fn main() {
	q := mk[chan []int]()
	println(typeof(q).name)
}
```

Run: `check.sh <v> 04`

### Expected

```
Holder[chan []int]
```

### Actual (V 0.5.3)

```
src.c: error: unknown type name 'main__Holder_T'
    main__Holder_T q = mk();
```

### Notes

`mk[[]int]()` works, so it is the `chan []T` argument. A type alias (`type ChanInts = chan []int`) as the argument avoids it.
