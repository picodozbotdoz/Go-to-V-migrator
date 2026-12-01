package main

import "fmt"

type Obj interface{ Name() string }

type fn struct{ n string }

func (f *fn) Name() string { return f.n }

type key struct {
	o    Obj
	kind int
}

func main() {
	a, b := &fn{"a"}, &fn{"b"}
	m := map[key]string{}
	m[key{a, 1}] = "A"
	m[key{b, 1}] = "B"
	m[key{a, 2}] = "A2"
	fmt.Println(len(m), m[key{a, 1}], m[key{b, 1}], m[key{a, 2}])
	_, ok := m[key{&fn{"a"}, 1}]
	fmt.Println(ok)
}

func init() {
	a := &fn{"x"}
	m := map[Obj]int{}
	m[a] = 1
	m[a]++
	m[&fn{"x"}] = 5
	fmt.Println(len(m), m[a])
}
