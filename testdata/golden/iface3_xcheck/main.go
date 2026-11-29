package main

import (
	"fmt"

	"github.com/picodozbotdoz/go-to-v-migrator/testdata/golden/iface3_xcheck/shape"
)

// Cross-package implementers: main switches, asserts and compares over an
// interface defined in another package whose implementers live there too
// (one value-receiver struct, one pointer-receiver struct).

func describe(s shape.Shape) string {
	switch v := s.(type) {
	case shape.Rect:
		return fmt.Sprintf("rect %g %g", v.W, v.H)
	case *shape.Dot:
		return fmt.Sprintf("dot %d %d", v.R, v.X)
	}
	return "?"
}

func main() {
	r := shape.Rect{W: 3, H: 4}
	d := shape.NewDot(2)
	shapes := []shape.Shape{r, d}
	for _, s := range shapes {
		fmt.Println(s.Name(), s.Area(), describe(s))
	}

	// assertions in both directions, cross-package types
	if x, ok := shapes[0].(shape.Rect); ok {
		fmt.Println("rect:", x.W, x.H, x.Name())
	}
	if x, ok := shapes[1].(*shape.Dot); ok {
		fmt.Println("dot:", x.R, x.X, x.Name())
	}
	if _, ok := shapes[0].(*shape.Dot); ok {
		fmt.Println("rect is dot")
	} else {
		fmt.Println("rect is not dot")
	}
	if _, ok := shapes[1].(shape.Rect); ok {
		fmt.Println("dot is rect")
	} else {
		fmt.Println("dot is not rect")
	}

	// any round trip back to the package interface and to the concrete type
	var a any = d
	if s, ok := a.(shape.Shape); ok {
		fmt.Println("any->Shape:", s.Name(), s.Area())
	}
	if dd, ok := a.(*shape.Dot); ok {
		dd.Move(3)
		fmt.Println("any->Dot:", dd.R, dd.X, d.Pos())
	}

	// type switch over any with cross-package concrete cases
	switch x := a.(type) {
	case shape.Rect:
		fmt.Println("any is Rect", x.W)
	case *shape.Dot:
		fmt.Println("any is *Dot", x.X)
	default:
		fmt.Println("any is other")
	}
	var b any = r
	switch x := b.(type) {
	case shape.Rect:
		fmt.Println("b is Rect", x.W, x.H)
	default:
		fmt.Println("b is other")
	}

	// interface == across packages (struct value compare + pointer identity)
	var s1 shape.Shape = r
	var s2 shape.Shape = shape.Rect{W: 3, H: 4}
	var s3 shape.Shape = shape.Rect{W: 3, H: 5}
	var s4 shape.Shape = d
	var s5 shape.Shape = d
	fmt.Println(s1 == s2, s1 == s3, s4 == s5, s1 == s4)

	// mutation through a cross-package interface
	var mv shape.Mover = d
	mv.Move(5)
	fmt.Println("moved:", d.X, mv.Pos())
	if m2, ok := s4.(shape.Mover); ok {
		m2.Move(2)
		fmt.Println("narrow:", d.X, s4.Area())
	}

	// type switch with an interface case: subject Shape, case Mover
	for _, s := range shapes {
		switch v := s.(type) {
		case shape.Mover:
			fmt.Println("mover:", v.Pos())
		case shape.Shape:
			fmt.Println("shape:", v.Name())
		}
	}
}
