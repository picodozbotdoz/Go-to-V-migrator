package main

import "fmt"

// Bad-verb recursion on composites: every leaf decides its own verb
// validity, so %d-family verbs on structs/slices/maps with mixed element
// types produce Go's %!verb(type=value) markers per leaf, with widths and
// precisions applied inside the markers. Also %p semantics: nil pointers
// print 0x0 exactly, non-pointer operands print %!p(type=value) markers
// (live addresses differ per runtime and are deliberately absent).

type P struct {
	A int
	B string
	C float64
}

type Q struct {
	P P
	S []int
}

type S2 struct{ V int }

func main() {
	fmt.Printf("%d\n", P{1, "x", 2.5})
	fmt.Printf("%s\n", P{1, "x", 2.5})
	fmt.Printf("%q\n", P{1, "x", 2.5})
	fmt.Printf("%x\n", P{10, "x", 2.5})
	fmt.Printf("%d\n", Q{P{1, "x", 2.5}, []int{7, 8}})
	fmt.Printf("%q\n", Q{P{1, "x", 2.5}, []int{7, 8}})
	fmt.Printf("%d\n", map[string]string{"a": "x"})
	fmt.Printf("%x\n", map[string]float64{"a": 1.5})
	fmt.Printf("%d\n", []string{"a", "b"})
	fmt.Printf("%d\n", []float64{1.5})
	fmt.Printf("%c\n", []string{"A"})
	fmt.Printf("%t\n", []int{1})
	fmt.Printf("%f\n", []int{1})
	fmt.Printf("%6d\n", []string{"ab"})
	fmt.Printf("%6.3d\n", []string{"ab"})

	// %p: nil pointer prints 0x0 exactly like Go; non-pointers print markers
	var np *S2
	fmt.Printf("%p|%p|%p|%p|%p|%p\n", np, "str", 42, S2{}, P{1, "x", 2.5}, 2.5)
	fmt.Printf("%6p|%p\n", np, np)
}
