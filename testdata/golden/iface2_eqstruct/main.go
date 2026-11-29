package main

import "fmt"

// Interface == where the dynamic values are comparable structs: Go compares
// field by field (pointer fields by identity), unlike V's default identity
// compare. Covers ints, floats, embedded structs, pointer struct fields,
// named string types, and identity compares for pointer-only implementers.

type Pt struct{ X, Y int }

func (p Pt) Name() string { return fmt.Sprintf("Pt(%d,%d)", p.X, p.Y) }

type Ptf struct{ A, B float64 }

func (p Ptf) Name() string { return "ptf" }

type Named string

func (n Named) Name() string { return "named:" + string(n) }

type P3 struct {
	Pt
	Tag string
	Ptr *Pt
}

func (p P3) Name() string { return "P3" }

// PtrOnly implements Namer only through *PtrOnly: two distinct pointers to
// equal structs must stay unequal (identity semantics).
type PtrOnly struct{ Q int }

func (p *PtrOnly) Name() string { return fmt.Sprintf("ptr%d", p.Q) }

type Namer interface{ Name() string }

func main() {
	a := Pt{1, 2}
	b := Pt{1, 2}
	c := Pt{1, 3}
	var i1, i2, i3 Namer = a, b, c
	fmt.Println(i1 == i2, i1 == i3, i1 != i3)
	fmt.Println(i1 == nil, i1 != nil)
	var z Namer
	fmt.Println(z == nil, z == i1)

	// pointer-only implementer: identity even when pointees are equal
	pa := &PtrOnly{9}
	pb := &PtrOnly{9}
	var p1, p2 Namer = pa, pa
	fmt.Println(p1 == p2, p1 == Namer(pb), p1 != Namer(pb))

	// floats compare by value
	f1 := Ptf{1.5, 2.5}
	f2 := Ptf{1.5, 2.5}
	f3 := Ptf{1.5, 2.50001}
	var g1, g2, g3 Namer = f1, f2, f3
	fmt.Println(g1 == g2, g1 == g3)

	// named string type
	var s1, s2 Namer = Named("x"), Named("x")
	var ns Named = "y"
	fmt.Println(s1 == s2, s1 == Namer(ns))

	// embedded struct + pointer field (pointer identity inside the struct)
	ppt1 := &a
	ppt2 := &b
	e1 := P3{Pt{1, 2}, "t", ppt1}
	e2 := P3{Pt{1, 2}, "t", ppt1}
	e3 := P3{Pt{1, 2}, "t", ppt2}
	var v1, v2, v3 Namer = e1, e2, e3
	fmt.Println(v1 == v2, v1 == v3, v1 != v3)
	fmt.Println(v1.Name(), i1.Name(), s1.Name())
}
