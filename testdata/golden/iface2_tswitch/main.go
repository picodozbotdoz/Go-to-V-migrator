package main

import "fmt"

// Type switches where a struct has both value-receiver and pointer-receiver
// methods and the switch mixes `case T` with `case *T`. V gives both forms
// the same type index inside an interface, so go2v keeps the pointer case
// and values of T deterministically follow the pointer branch (documented
// gap). All inputs here are pointers, so output matches Go exactly; value
// receivers still dispatch through value-typed implementers (Vv).

type W struct{ N int }

func (w W) Val() int { return w.N }

func (w *W) Bump() { w.N++ }

func (w W) Name() string { return fmt.Sprintf("W%d", w.N) }

type Vv struct{ M int }

func (v Vv) Val() int { return v.M }

func (v Vv) Name() string { return fmt.Sprintf("V%d", v.M) }

func describe(x any) string {
	switch v := x.(type) {
	case W:
		return fmt.Sprintf("W:%d", v.Val())
	case *W:
		return fmt.Sprintf("*W:%d", v.Val())
	case Vv:
		return fmt.Sprintf("V:%d", v.Val())
	case nil:
		return "nilcase"
	default:
		return fmt.Sprintf("other %T", x)
	}
}

func main() {
	w := W{1}
	pw := &W{2}
	vv := Vv{3}
	fmt.Println(w.Val(), pw.Val(), vv.Val())

	// pointer inputs take the pointer case, matching Go
	fmt.Println(describe(pw))
	fmt.Println(describe(vv))
	fmt.Println(describe(nil))
	fmt.Println(describe(42))
	fmt.Println(describe("str"))

	// comma-ok assertions on pointers
	if x, ok := any(pw).(*W); ok {
		fmt.Println("assert *W ok:", x.N, x.Val(), x.Name())
	}
	if _, ok := any(vv).(*W); ok {
		fmt.Println("Vv matched *W")
	} else {
		fmt.Println("Vv no *W match")
	}
	if _, ok := any(pw).(Vv); ok {
		fmt.Println("*W matched Vv")
	} else {
		fmt.Println("*W no Vv match")
	}

	// pointer-receiver mutation through the case binding
	pw.Bump()
	fmt.Println(describe(pw), pw.N)

	// a switch over a concrete interface type
	var i interface{ Name() string } = pw
	switch v := i.(type) {
	case *W:
		fmt.Println("named iface *W:", v.Name())
	case W:
		fmt.Println("named iface W:", v.Name())
	default:
		fmt.Println("named iface other")
	}
	switch v := i.(type) {
	case Vv:
		fmt.Println("Vv:", v.Name())
	default:
		fmt.Println("named iface default:", v.Name())
	}
}
