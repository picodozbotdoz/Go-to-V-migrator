package main

import (
	"fmt"
	"strings"
)

type color int

func (c color) String() string { return [...]string{"red", "green", "blue"}[c] }

type point struct{ x, y int }

func (p point) String() string { return fmt.Sprintf("(%d,%d)", p.x, p.y) }

// joinAll mirrors zerolog's AppendStringers.
func joinAll(vals []fmt.Stringer) string {
	if len(vals) == 0 {
		return "[]"
	}
	parts := make([]string, 0, len(vals))
	for _, v := range vals {
		parts = append(parts, v.String())
	}
	return "[" + strings.Join(parts, ",") + "]"
}

type named interface{ String() string }

type tag struct{ n string }

func (t *tag) String() string { return "#" + t.n }

func describe(n named) string {
	if n == nil {
		return "nil"
	}
	return n.String()
}

func one(s fmt.Stringer) string { return "<" + s.String() + ">" }

func main() {
	fmt.Println(joinAll(nil), joinAll([]fmt.Stringer{color(2), point{1, 2}, color(0)}))
	fmt.Println(one(point{3, 4}), one(color(1)))
	var s fmt.Stringer = point{5, 6}
	fmt.Println(s.String())
	fmt.Println(describe(nil), describe(&tag{"go"}), describe(point{7, 8}))
	ns := []named{&tag{"a"}, color(1)}
	fmt.Println(ns[0].String(), ns[1].String(), len(ns))
}
