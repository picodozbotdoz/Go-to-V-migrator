// Mutability-inference edge cases: addresses of range vars and params,
// field pointers shared through slices, value-receiver methods mutating
// their copy, heap boxes for closures that mutate captures, and
// per-iteration vs per-loop closure capture.
package main

import "fmt"

type Acc struct{ n int }

// value receiver mutating its own copy: no external effect in Go
func (a Acc) BumpInPlace() { a.n++ }

func (a Acc) Bump2() { a.n += 2 }

// pointer receiver: real mutation
func (a *Acc) Add(k int) { a.n += k }

// address of a param escapes: each call gets its own copy
func addr(x int) *int {
	return &x
}

func main() {
	// & of a range variable: per-iteration storage (Go 1.22+)
	ptrs := []*int{}
	for _, v := range []int{1, 2, 3} {
		ptrs = append(ptrs, &v)
	}
	*ptrs[0] = 10
	for _, p := range ptrs {
		fmt.Println(*p)
	}

	// classic for-loop var is shared across iterations
	fns := []func(){}
	for i := 0; i < 3; i++ {
		fns = append(fns, func() { fmt.Print(i) })
	}
	for _, f := range fns {
		f()
	}
	fmt.Println()

	// range var captured per iteration
	fns2 := []func(){}
	for _, w := range []int{4, 5, 6} {
		fns2 = append(fns2, func() { fmt.Print(w) })
	}
	for _, f := range fns2 {
		f()
	}
	fmt.Println()

	// pointer to struct field stored in a slice, mutated through it
	c := Acc{n: 1}
	fields := []*int{&c.n}
	*fields[0] = 50
	fmt.Println(c.n)

	// value-receiver mutation does not escape
	a := Acc{n: 1}
	a.BumpInPlace()
	fmt.Println(a.n)
	a.Bump2()
	fmt.Println(a.n)

	// method value on a value receiver binds a copy of the receiver
	mv := a.Bump2
	mv()
	mv()
	fmt.Println(a.n)

	// method value on a pointer receiver mutates through the pointer
	p := &a
	pv := p.Add
	pv(100)
	pv(1)
	fmt.Println(a.n)
	p.Add(1000)
	fmt.Println(a.n)

	// closure mutating a captured var, called twice (heap box)
	counter := 0
	inc := func() {
		counter++
		counter += 2
	}
	inc()
	inc()
	fmt.Println(counter)

	// two closures sharing one box
	shared, sharedGet := makePair()
	shared()
	shared()
	fmt.Println(sharedGet())

	// independent boxes per closure instance
	mk := func() func() int {
		cc := 0
		return func() int {
			cc++
			return cc
		}
	}
	h1, h2 := mk(), mk()
	fmt.Println(h1(), h1(), h2(), h1())

	// address of a param: distinct per call
	pa, pb := addr(1), addr(2)
	*pa = 100
	fmt.Println(*pa, *pb)

	// slice aliasing mutates the backing array
	base := []int{1, 2, 3, 4}
	sub := base[1:3]
	sub[0] = 9
	fmt.Println(base, sub)

	// mutation through a map of pointers
	m := map[string]*Acc{"k": {n: 5}}
	m["k"].n = 6
	acc := m["k"]
	acc.n += 1
	fmt.Println(m["k"].n, acc.n)

	// assigning to a range var mutates only the copy
	arr := []int{1, 2, 3}
	for _, v := range arr {
		v = v * 2
		_ = v
	}
	fmt.Println(arr)
}

// makePair returns two closures over one captured variable.
func makePair() (func(), func() int) {
	n := 0
	return func() { n += 10 }, func() int { return n }
}
