# 01. `(x as string).str()` on an interface emits C that reads `_object_is_boxed` off a `string`

| | |
|---|---|
| Area | cgen: interface `as` cast |
| V 0.5.3 (c53fad0, latest release) | Reproduces (C compile error) |
| V 0.5.2 (7647ce1) | Works (`s:hi`) |
| Repro | [`repros/01-as-string-str.v`](../repros/01-as-string-str.v) |

### Minimal repro

```v
interface Any {}

fn key(k Any) string {
	if k is string {
		return 's:' + (k as string).str()
	}
	return '?'
}

fn main() {
	println(key(Any('hi')))
}
```

Run: `check.sh <v> 01`

### Expected

```
s:hi
```

### Actual (V 0.5.3)

```
src.c: error: 'string' {aka 'struct string'} has no member named '_object_is_boxed'
    bool __ref_str_boxed_1 = (*(string*)(k._object))._object_is_boxed;
```

### Notes

Dropping the `.str()` (`'s:' + (k as string)`) avoids it. Other basic types (`(k as int).str()`) are fine.
