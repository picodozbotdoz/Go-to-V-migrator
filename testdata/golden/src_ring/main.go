// Exercises the translated container/ring package.
package main

import (
	"container/ring"
	"fmt"
)

func show(r *ring.Ring, n int) string {
	out := ""
	for i := 0; i < n; i++ {
		if i > 0 {
			out += " "
		}
		out += fmt.Sprintf("%v", r.Value)
		r = r.Next()
	}
	return out
}

func main() {
	// New and traversal
	r := ring.New(3)
	for i := 0; i < 3; i++ {
		r.Value = i * 10
		r = r.Next()
	}
	fmt.Println("ring:", show(r, 3), "len:", ring.New(3).Len())

	// zero ring and New(0)
	var zero ring.Ring
	fmt.Println("zero len:", zero.Len(), "zero value:", zero.Next().Value == nil)
	fmt.Println("New(0) nil:", ring.New(0) == nil, "New(-1) nil:", ring.New(-1) == nil)

	// Move forward and backward
	fmt.Println("moved +1:", show(r.Move(1), 3))
	fmt.Println("moved -1:", show(r.Move(-1), 3))
	fmt.Println("moved +4:", show(r.Move(4), 3))
	fmt.Println("moved -4:", show(r.Move(-4), 3))

	// Link two rings
	a := ring.New(2)
	a.Value = "a0"
	a.Next().Value = "a1"
	b := ring.New(2)
	b.Value = "b0"
	b.Next().Value = "b1"
	la := a.Link(b)
	fmt.Println("linked:", show(a, 4), "link result len:", la.Len())

	// Link same ring removes elements between r and r.Next()
	c := ring.New(4)
	for i := 0; i < 4; i++ {
		c.Value = i
		c = c.Next()
	}
	removed := c.Link(c.Next())
	fmt.Println("after unlink-ish:", show(c, 3), "removed:", show(removed, 1), "removed len:", removed.Len())

	// Unlink
	d := ring.New(5)
	for i := 0; i < 5; i++ {
		d.Value = i
		d = d.Next()
	}
	sub := d.Unlink(2)
	fmt.Println("kept:", show(d, 3), "sub:", show(sub, 2))
	fmt.Println("unlink 0 nil:", d.Unlink(0) == nil)

	// Do
	sum := 0
	var seen []string
	e := ring.New(3)
	e.Value = 7
	e.Next().Value = 8
	e.Next().Next().Value = 9
	e.Do(func(v any) {
		if n, ok := v.(int); ok {
			sum += n
		} else {
			seen = append(seen, "non-int")
		}
	})
	fmt.Println("do sum:", sum, "seen:", seen)

	// Do on nil ring is a no-op
	var nilr *ring.Ring
	nilr.Do(func(v any) { fmt.Println("should not print") })
	fmt.Println("nil Do ok, len:", nilr.Len())
}
