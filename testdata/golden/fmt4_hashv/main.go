package main

import "fmt"

// %#v (Go-syntax) rendering: structs with package qualifier and field
// names, slices/maps/arrays as Go literals with ", " separators, []byte
// elements as 0x-hex, named basic types bare, Stringer methods NOT invoked.
// Pointers and errors are absent (Go prints addresses and private runtime
// types that V cannot reproduce).

type Point struct {
	X int
	Y int
}

type Named int

type Tag string

type Meter float64

type Bytes []byte

type Inner struct {
	V int
}

type Outer struct {
	In  Inner
	Sl  []Inner
	Str string
}

type Stringer struct{ N int }

func (s Stringer) String() string { return "str#" + string(rune('0'+s.N)) }

func main() {
	p := Point{1, 2}
	n := Named(7)
	tg := Tag("t")
	m := Meter(2.5)
	by := Bytes("hi")

	fmt.Printf("%#v|%#v|%#v|%#v\n", 42, "hi\nx", true, 3.5)
	fmt.Printf("%#v|%#v|%#v\n", n, tg, m)
	fmt.Printf("%#v\n", p)
	fmt.Printf("%#v\n", Point{})
	fmt.Printf("%#v\n", []Point{{1, 2}, {3, 4}})
	fmt.Printf("%#v\n", [2]Point{{1, 2}, {3, 4}})
	fmt.Printf("%#v\n", map[string]int{"b": 2, "a": 1})
	fmt.Printf("%#v\n", []int{1, 2})
	fmt.Printf("%#v\n", []int{})
	fmt.Printf("%#v\n", [][]int{{1, 2}, {3}})
	fmt.Printf("%#v\n", by)
	fmt.Printf("%#v\n", []byte("hi"))
	fmt.Printf("%#v\n", []any{1, "x", true})
	fmt.Printf("%#v\n", []any{})
	fmt.Printf("%#v\n", map[string][]int{"k": {1}})
	fmt.Printf("%#v\n", Outer{Inner{5}, []Inner{{6}}, "s"})
	fmt.Printf("%#v\n", []Named{1, 2})
	fmt.Printf("%#v\n", []Tag{"a", "b"})
	fmt.Printf("%#v\n", []float64{1.5, 2})

	// Stringer must not be invoked
	fmt.Printf("%#v\n", Stringer{3})

	// any holding a struct
	var a any = p
	fmt.Printf("%#v\n", a)

	// %#x / %#o / %#X prefixes
	fmt.Printf("%#x|%#o|%#X|%#x\n", 255, 255, 255, -255)
	fmt.Printf("%#x\n", "ab")

	// %#q backquotes
	fmt.Printf("%#q|%#q\n", "hi", "a`b")

	// widths still apply to the whole rendering
	fmt.Printf("[%10.4v]\n", p)
}
