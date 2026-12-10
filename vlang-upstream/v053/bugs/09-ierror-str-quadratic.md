# 09. Interpolating an `IError` costs O(error types x type graph) when error types lack `str()`

| | |
|---|---|
| Area | markused: implicit interface str |
| V 0.5.3 (c53fad0, latest release) | Reproduces |
| V 0.5.2 (7647ce1) | Linear (147 MB at 1600 types) |
| Repro | [`repros/09-ierror-str-gen.py`](../repros/09-ierror-str-gen.py) |

### Minimal repro

```python
# generator: python3 09-ierror-str-gen.py N [s]
# N error structs E0..EN (msg/code, one field of a struct chain P0..PN),
# a fn returning one of them as IError, and println('${err}').
# With the 's' argument every E_i also gets `fn (e E_i) str() string`.
```

Run: `check.sh <v> 09`

### Expected

```
Compile cost roughly linear in N, as in V 0.5.2 (147 MB, 0.27 s at N=1600).
```

### Actual (V 0.5.3)

```
N=400:  0.37 s
N=800:  0.99 s,  668 MB peak
N=1600: 4.4 s,  2176 MB peak
same with str() on each error type: 0.54 s, 345 MB
```

### Notes

`enqueue_implicit_interface_str_helpers_for_impl` is called once per implementer and builds a fresh `seen` map each time (`enqueue_implicit_interface_str_helpers`), so the whole reachable type graph is walked again for every error type. Sharing one `seen` map across implementers of the same interface would make it linear. In a ~2000-error-type program this alone pushed the build past 15 GB.
