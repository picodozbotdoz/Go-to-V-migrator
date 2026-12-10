# 03. `match (a << 4) | b {` fails to parse

| | |
|---|---|
| Area | parser |
| V 0.5.3 (c53fad0, latest release) | Reproduces |
| V 0.5.2 (7647ce1) | Works (`ok`) |
| Repro | [`repros/03-match-paren-shift-or.v`](../repros/03-match-paren-shift-or.v) |

### Minimal repro

```v
fn main() {
	a := 1
	b := 2
	match (a << 4) | b {
		18 { println('ok') }
		else { println('else') }
	}
}
```

Run: `check.sh <v> 03`

### Expected

```
ok
```

### Actual (V 0.5.3)

```
03-match-paren-shift-or.v:6:3: error: invalid expression: unexpected keyword `else`
```

### Notes

The parser seems to read `(a << 4)` as the match subject and `| b {` as something else. Wrapping the whole subject in parentheses, `match ((a << 4) | b) {`, parses.
