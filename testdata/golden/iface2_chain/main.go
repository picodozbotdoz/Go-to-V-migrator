package main

import "fmt"

// Interface-to-interface assertion chains, embedded interfaces, and
// `case nil` in type switches. B embeds A; values flow B -> A (conversion)
// and back up via assertions (A -> B), plus through a chain any -> A -> B.

type A interface{ AName() string }

type B interface {
	A
	BName() string
}

type C interface{ A }

type Imp struct{ S string }

func (x Imp) AName() string { return "A:" + x.S }

func (x Imp) BName() string { return "B:" + x.S }

type Other struct{}

func (o Other) AName() string { return "A:other" }

func main() {
	var b B = Imp{"x"}
	fmt.Println(b.AName(), b.BName())

	// narrowing conversion
	var a A = b
	fmt.Println(a.AName())

	// widening assertion
	if bb, ok := a.(B); ok {
		fmt.Println("assert B:", bb.BName())
	}

	// embedded-only interface
	var c C = b
	fmt.Println(c.AName())
	if bb, ok := c.(B); ok {
		fmt.Println("C to B:", bb.BName())
	}

	// failing assertions across the chain
	if _, ok := a.(C); ok {
		fmt.Println("a is C")
	} else {
		fmt.Println("a is not C")
	}
	var o A = Other{}
	if _, ok := o.(B); ok {
		fmt.Println("other is B")
	} else {
		fmt.Println("other is not B")
	}

	// type switch with interface cases and nil, over any
	describe := func(x any) string {
		switch y := x.(type) {
		case nil:
			return "nilcase"
		case B:
			return "B:" + y.BName()
		case A:
			return "A:" + y.AName()
		default:
			return "other"
		}
	}
	fmt.Println(describe(nil))
	fmt.Println(describe(Imp{"y"}))
	fmt.Println(describe(o))
	fmt.Println(describe(b))
	fmt.Println(describe(7))

	// nil interface of a named interface type
	var nilB B
	fmt.Println(describe(nilB), nilB == nil)
	var nilA A = nilB
	fmt.Println(nilA == nil)

	// chained assertions: any -> A -> B
	var q any = Imp{"z"}
	if a2, ok := q.(A); ok {
		if b2, ok2 := a2.(B); ok2 {
			fmt.Println("chain:", b2.AName(), b2.BName())
		}
	}
	if a3, ok := q.(B); ok {
		_ = a3
		fmt.Println("q is B")
	} else {
		fmt.Println("q is not B")
	}
}
