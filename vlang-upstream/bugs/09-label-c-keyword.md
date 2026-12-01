# 09. Loop labels are emitted into C verbatim, so a label named like a C keyword breaks the C build

| | |
|---|---|
| Area | cgen: labels |
| V 0.5.2 (7647ce1, pinned in CI) | Reproduces |
| V master 951e940 (2026-12-01) | Fixed on master 951e940 |
| Repro | [`repros/09-label-c-keyword.v`](../repros/09-label-c-keyword.v) |

A V label such as `switch:` (valid in V and Go) is written to C unchanged, and C rejects `switch: {}`.

### Minimal repro

```v
fn main() {
	mut n := 0
	switch: for i in 0 .. 3 {
		for j in 0 .. 3 {
			if j == 1 {
				continue switch
			}
			n += i + j
		}
	}
	println(n)
}
```

Run: `V_C_ERROR_BUG_REPORT_DISABLED=1 v run 09-label-c-keyword.v` (or `repros/check.sh <v> 09`).

### Expected

```
3
```

### Actual (V 0.5.2)

```
C error: expected '(' before ':' token  (`switch: {}`)
```

### go2v workaround

`labelName` in `transpiler/names.go` renames labels that collide with C keywords (commit 30f465c).

### Upstream

No issue needed: current master (951e940) already gives the expected result. Upgrading go2v's pinned V would let us drop the workaround after re-running the goldens.
