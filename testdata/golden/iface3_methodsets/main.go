package main

import "fmt"

// Method-set edge cases at interface boundaries: value-only receiver types
// (both T and *T satisfy, both forms asserted), pointer-receiver types
// (only *T satisfies; interface mut: inference), methods promoted through
// an embedded POINTER field (Outer's value method set gains Bump), and
// reassignment chains mutating through interfaces. Given V's shared type
// index for T and *T, switches/assertions only test unambiguous directions.

type Val struct{ N int }

func (v Val) Get() int     { return v.N }
func (v Val) Name() string { return fmt.Sprintf("val%d", v.N) }
func (v Val) Set(n int)    { v.N = n }

type Getter interface {
	Get() int
	Name() string
}

type Setter interface {
	Set(n int)
	Get() int
}

type Ptr struct{ M int }

func (p *Ptr) Get() int     { return p.M }
func (p *Ptr) Name() string { return fmt.Sprintf("ptr%d", p.M) }
func (p *Ptr) Set(n int)    { p.M = n }

type Inner struct{ K int }

func (i *Inner) Bump()    { i.K++ }
func (i Inner) Peek() int { return i.K }

type Bumper interface{ Bump() }

type Outer struct {
	*Inner
	Tag string
}

type Clock struct{ T int }

func (c *Clock) Bump()    { c.T++ }
func (c *Clock) Get() int { return c.T }

type Counter interface {
	Bump()
	Get() int
}

func main() {
	// value-only receivers: both T and *T satisfy Getter
	v := Val{1}
	var g1 Getter = v
	var g2 Getter = &v
	fmt.Println(g1.Get(), g1.Name(), g2.Get(), g2.Name())
	if x, ok := g1.(Val); ok {
		fmt.Println("g1 is Val", x.N, x.Get(), x.Name())
	} else {
		fmt.Println("g1 not Val")
	}
	if x, ok := g2.(*Val); ok {
		fmt.Println("g2 is *Val", x.Get(), x.Name())
	} else {
		fmt.Println("g2 not *Val")
	}
	switch x := g1.(type) {
	case Val:
		fmt.Println("switch Val", x.Get())
	}
	switch x := g2.(type) {
	case *Val:
		fmt.Println("switch *Val", x.Get())
	}

	// a value receiver that mutates: the interface holds a copy
	var s Setter = v
	s.Set(9)
	fmt.Println("boxed copy:", v.Get(), s.Get())
	v.Set(20)
	fmt.Println("direct:", v.N, v.Get())

	// pointer-only receivers: only *Ptr satisfies
	p := &Ptr{2}
	var s2 Setter = p
	var g3 Getter = p
	s2.Set(6)
	fmt.Println("ptr:", p.Get(), s2.Get(), g3.Name())

	// reassignment chains mutate the same underlying pointer
	ck := &Clock{}
	var i1 Counter = ck
	i1.Bump()
	i2 := i1
	i2.Bump()
	var i3 Counter = i2
	i3.Bump()
	fmt.Println("chain:", ck.Get(), i1.Get(), i2.Get(), i3.Get())

	// method promoted from an embedded POINTER field: Outer's value method
	// set contains Bump, calls mutate the shared Inner. go2v emits the
	// embedded pointer as a reference field plus forwarding methods, so
	// boxed copies keep sharing the pointee like Go.
	o := Outer{Inner: &Inner{K: 5}, Tag: "t"}
	var b Bumper = o
	b.Bump()
	fmt.Println("promoted:", o.K, o.Peek(), o.Tag)
	var b2 Bumper = &o
	b2.Bump()
	fmt.Println("promoted ptr:", o.K)
	o.Bump()
	fmt.Println("direct promoted:", o.K)
	if x, ok := b.(Outer); ok {
		fmt.Println("b is Outer:", x.Tag, x.K, x.Peek())
	} else {
		fmt.Println("b not Outer")
	}
	switch x := b.(type) {
	case Outer:
		fmt.Println("switch Outer:", x.Tag, x.K)
	}
}
