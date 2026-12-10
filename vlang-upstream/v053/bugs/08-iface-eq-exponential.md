# 08. `==` on a struct with an interface field is lowered inline over every implementer, recursively: C grows 4x per level

| | |
|---|---|
| Area | transform: interface equality |
| V 0.5.3 (c53fad0, latest release) | Reproduces |
| V 0.5.2 (7647ce1) | No growth (0 inline cases) |
| Repro | [`repros/08-iface-eq-gen.py`](../repros/08-iface-eq-gen.py) |

### Minimal repro

```python
# generator: python3 08-iface-eq-gen.py DEPTH 4
# DEPTH interfaces Node0..NodeK; each has 4 implementers whose only field
# is the next interface. One compare: Wrap{Node0(..)} == Wrap{Node0(..)}.
```

Run: `check.sh <v> 08`

### Expected

```
C size roughly constant in DEPTH (one compare), as in V 0.5.2.
```

### Actual (V 0.5.3)

```
depth 3:   456 KB of C,   106 iface_eq temps
depth 4:   565 KB of C,   426 iface_eq temps
depth 5:  1.0 MB of C,  1706 iface_eq temps
depth 6:  2.8 MB of C,  6826 iface_eq temps
depth 7: 10.1 MB of C, 27306 iface_eq temps
```

### Notes

`make_interface_semantic_eq_expr` expands each implementer's field compare inline, and the `seen` list only stops the same interface repeating on one path, so the work is (implementers)^(depth). In a real program (a Go-to-V translation of ~400 packages) one `id == other` on a struct holding an `any` field grew to ~180k cases and the build ran out of memory. Emitting one eq function per (interface, type) pair and calling it would keep this linear.
