package main

import (
	"fmt"

	"github.com/picodozbotdoz/go-to-v-migrator/testdata/golden/iface5_wrap/shape"
)

// Wrapped pointer conversions: pointers entering interfaces box in
// generated wrappers, giving T values and *T pointers distinct dynamic
// types. Mixed `case T` / `case *T` switches are exact, assertions reject
// the wrong form, %T spells both forms, mixed-form == is false, mutation
// through the interface still hits the original, and fixed arrays plus
// pointer-to-basic values keep their dynamic types.

type W struct{ N int }

func (w W) Val() int     { return w.N }
func (w W) Name() string { return fmt.Sprintf("W%d", w.N) }
func (w *W) Set(n int)   { w.N = n }

type Smart interface {
	Val() int
	Name() string
}

type Setter interface{ Set(n int) }

func describe(x any) string {
	switch v := x.(type) {
	case W:
		return fmt.Sprintf("W:%d", v.Val())
	case *W:
		return fmt.Sprintf("*W:%d", v.Val())
	case int:
		return fmt.Sprintf("int:%d", v)
	}
	return "?"
}

func main() {
	w := W{1}

	// mixed switch: both forms distinguished
	fmt.Println(describe(w), describe(&w), describe(42), describe(nil))

	// assertions in all four directions
	if _, ok := any(w).(*W); ok {
		fmt.Println("w matched *W")
	} else {
		fmt.Println("w is not *W")
	}
	if _, ok := any(&w).(W); ok {
		fmt.Println("&w matched W")
	} else {
		fmt.Println("&w is not W")
	}
	if v, ok := any(w).(W); ok {
		fmt.Println("w as W:", v.Val())
	}
	if v, ok := any(&w).(*W); ok {
		v.Set(9)
		fmt.Println("&w as *W:", w.N)
	}

	// %T of both forms
	fmt.Println(fmt.Sprintf("%T", any(w)), fmt.Sprintf("%T", any(&w)))

	// interface == : same values equal, mixed forms differ, pointer
	// identity preserved
	var s1 Smart = w
	var s2 Smart = W{1}
	var s3 Smart = W{2}
	var s4 Smart = &w
	var s5 Smart = &w
	fmt.Println(s1 == s2, s1 == s3, s4 == s5, s1 == s4, s4 != s5)

	// mutation through the interface hits the original
	var st Setter = &w
	st.Set(30)
	fmt.Println("set:", w.N, s4.Val())

	// interface reassignment chains share the wrapped pointer
	var st2 Setter = st
	st2.Set(31)
	fmt.Println("chain:", w.N)

	// fixed arrays keep their dynamic type through any
	arr := [2]int{4, 5}
	var a any = arr
	if v, ok := a.([2]int); ok {
		fmt.Println("arr:", v[0], v[1])
	} else {
		fmt.Println("arr lost")
	}
	if _, ok := a.([3]int); ok {
		fmt.Println("arr matched [3]int")
	} else {
		fmt.Println("arr not [3]int")
	}

	// pointer-to-basic values are distinguishable from the value form
	n := 7
	var pi any = &n
	if v, ok := pi.(*int); ok {
		fmt.Println("pi:", *v)
	}
	if _, ok := pi.(int); ok {
		fmt.Println("pi matched int")
	} else {
		fmt.Println("pi not int")
	}
	var vi any = n
	if _, ok := vi.(*int); ok {
		fmt.Println("vi matched *int")
	} else {
		fmt.Println("vi not *int")
	}

	// cross-package wrapped pointers: switch, mutation, %T, conversion chain
	p := shape.NewPt(1, 2)
	var sn any = p
	switch v := sn.(type) {
	case *shape.Pt:
		fmt.Println("cross *Pt:", v.Sum())
	case shape.Shape:
		fmt.Println("cross Shape")
	default:
		fmt.Println("cross other")
	}
	var mv shape.Mover = p
	mv.Move(10, 20)
	fmt.Println("moved:", p.X, p.Y, p.Sum())

	if s, ok := sn.(shape.Shape); ok {
		fmt.Println("any->Shape:", s.Sum())
	}
	if pp, ok := sn.(*shape.Pt); ok {
		pp.Move(1, 1)
		fmt.Println("any->Pt:", p.X, p.Y)
	}
	fmt.Println(fmt.Sprintf("%T", sn))
	describe := func(x any) string {
		switch v := x.(type) {
		case shape.Shape:
			return fmt.Sprintf("Shape:%d", v.Sum())
		}
		return "other"
	}
	fmt.Println(describe(p), describe(3))
}
