# 02. `$if T is $struct` is true when `T` is `IError`

| | |
|---|---|
| Area | comptime type checks |
| V 0.5.3 (c53fad0, latest release) | Reproduces |
| V 0.5.2 (7647ce1) | Works (`other` for `IError`) |
| Repro | [`repros/02-comptime-struct-ierror.v`](../repros/02-comptime-struct-ierror.v) |

### Minimal repro

```v
struct Item {
	x int
}

fn kind[T](x T) string {
	$if T is $struct {
		return 'struct'
	} $else {
		return 'other'
	}
}

fn main() {
	s := Item{1}
	println(kind(s))
	println(kind(&s))
	println(kind(IError(none)))
}
```

Run: `check.sh <v> 02`

### Expected

```
struct
other
other
```

### Actual (V 0.5.3)

```
struct
other
struct
```

### Notes

Generic code that switches on `$struct` (field-wise hashing, printers) takes the struct path for errors. Checking `$if T is IError` first works around it.
