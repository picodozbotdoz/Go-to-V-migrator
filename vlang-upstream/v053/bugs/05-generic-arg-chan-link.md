# 05. A generic struct instantiated with `chan int` links without `sync__new_channel_st`

| | |
|---|---|
| Area | markused / generics |
| V 0.5.3 (c53fad0, latest release) | Reproduces (link error) |
| V 0.5.2 (7647ce1) | Works (`Holder[chan int]`) |
| Repro | [`repros/05-generic-arg-chan-link.v`](../repros/05-generic-arg-chan-link.v) |

### Minimal repro

```v
struct Holder[T] {
	v T
}

fn mk[T]() Holder[T] {
	return Holder[T]{}
}

fn main() {
	q := mk[chan int]()
	println(typeof(q).name)
}
```

Run: `check.sh <v> 05`

### Expected

```
Holder[chan int]
```

### Actual (V 0.5.3)

```
/usr/bin/ld: in function `mk_T_chan_int': undefined reference to `sync__new_channel_st'
```

### Notes

The zero value of the `chan int` field needs `sync.new_channel_st`, but the reachability pass does not mark it when the channel type only appears as a generic argument.
