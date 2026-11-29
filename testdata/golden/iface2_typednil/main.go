package main

import "fmt"

// Typed nil inside an interface: Go says an interface holding a nil *T is
// not nil. Also nil slices/maps/funcs stored in any stay non-nil, and two
// interfaces holding the same nil *T are == (same type, same pointer).

type T struct{ N int }

func (t *T) Name() string { return fmt.Sprintf("T%d", t.N) }

type I interface{ Name() string }

func main() {
	var p *T
	var i I = p
	fmt.Println(i == nil, i != nil)
	var j I
	fmt.Println(j == nil, j != nil)

	var k any = p
	fmt.Println(k == nil)

	var m map[string]int
	var n any = m
	fmt.Println(n == nil)

	var sl []int
	var o any = sl
	fmt.Println(o == nil)

	var ii, jj any = i, j
	fmt.Println(ii == jj, jj == nil, ii != jj)

	p2 := &T{7}
	var r I = p2
	fmt.Println(r == nil, r != nil)
	fmt.Println(i == r)

	var pp *T = p
	var rr I = pp
	fmt.Println(i == rr)

	// comma-ok assertion on a typed-nil holder
	if x, ok := i.(*T); ok {
		fmt.Println("assert ok, x == nil:", x == nil)
	} else {
		fmt.Println("assert failed")
	}
}
