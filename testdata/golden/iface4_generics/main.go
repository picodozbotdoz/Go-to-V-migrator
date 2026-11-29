package main

import "fmt"

// Generic types instantiated and used through non-generic interfaces:
// instantiated method sets satisfying interfaces, dispatch through the
// interface, type switches over generic instances, and a generic helper
// constrained by an interface.

type Container[T any] struct{ vals []T }

func (c *Container[T]) Push(v T)   { c.vals = append(c.vals, v) }
func (c *Container[T]) Len() int   { return len(c.vals) }
func (c *Container[T]) At(i int) T { return c.vals[i] }
func (c *Container[T]) Name() string {
	return fmt.Sprintf("container len=%d", len(c.vals))
}

type Lener interface{ Len() int }

type Namer interface{ Name() string }

type Box struct{ N int }

func (b Box) Name() string { return fmt.Sprintf("box%d", b.N) }

// first2 works on any Lener with at least two elements (generic function,
// interface constraint resolved through go/types selections)
func first2[T any](c interface {
	Lener
	At(i int) T
}) (T, T) {
	return c.At(0), c.At(1)
}

func main() {
	c := &Container[int]{}
	c.Push(1)
	c.Push(2)
	cs := &Container[string]{}
	cs.Push("a")
	cs.Push("b")

	var l1 Lener = c
	var l2 Lener = cs
	fmt.Println(l1.Len(), l2.Len())

	var n Namer = c
	fmt.Println(n.Name())
	fmt.Println(Box{5}.Name())

	// anonymous interface constraint: instantiated generic through it
	a, b := first2(c)
	fmt.Println(a, b)
	sa, sb := first2(cs)
	fmt.Println(sa, sb)

	// type switch over any holding generic instances
	switch v := any(c).(type) {
	case *Container[int]:
		fmt.Println("int container:", v.Len())
	case *Container[string]:
		fmt.Println("string container")
	}
	switch v := any(cs).(type) {
	case *Container[int]:
		fmt.Println("cs is int container")
	case *Container[string]:
		fmt.Println("cs is string container:", v.At(1))
	}

	// interface reassignment chains
	var l3 Lener = l1
	fmt.Println(l3.Len(), l1 == l3)
	c.Push(3)
	fmt.Println(l1.Len(), l3.Len())
}
