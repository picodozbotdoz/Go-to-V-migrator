package main

import (
	"bytes"
	"fmt"
	"iter"
	"strings"
)

type Base struct {
	Name string
	ID   int
}

type Outer struct {
	Base
	Name string // shadows Base.Name
}

type Span interface{ End() }

type auto struct {
	Span
	span *int
}

func pairs(m []string) iter.Seq2[int, string] {
	return func(yield func(int, string) bool) {
		for i, s := range m {
			if !yield(i, s) {
				return
			}
		}
	}
}

func count(n int) func(func(int) bool) {
	return func(yield func(int) bool) {
		for i := 0; i < n; i++ {
			if !yield(i) {
				return
			}
		}
	}
}

func describe(v any) string {
	switch x := v.(type) {
	case complex128:
		return "complex"
	case int:
		return fmt.Sprintf("int %d", x)
	case string:
		return "string " + x
	}
	return "other"
}

func main() {
	o := Outer{Base: Base{Name: "inner", ID: 7}, Name: "outer"}
	fmt.Println(o.Name, o.Base.Name, o.ID)

	x := 42
	a := &auto{span: &x}
	fmt.Println(*a.span, a.Span == nil)

	for i, s := range pairs([]string{"a", "b", "c"}) {
		fmt.Println(i, s)
	}
	total := 0
	for i := range count(5) {
		total += i
	}
	fmt.Println("total", total)

	b := fmt.Appendf([]byte("x="), "%d;", 5)
	b = fmt.Append(b, "y", 1)
	fmt.Println(string(b))
	fmt.Printf("%.2X|%.3d|%.2x\n", 10, 7, 255)

	var buf bytes.Buffer
	n, err := buf.WriteString("hello")
	fmt.Println(n, err, buf.String())
	var sb strings.Builder
	n2, err2 := sb.WriteRune('é')
	fmt.Println(n2, err2, sb.String(), sb.Len())

	fmt.Println(describe(3), describe("s"), describe(2.5))
}
