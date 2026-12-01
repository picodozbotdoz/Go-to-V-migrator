package main

import "fmt"

type Obj interface{ Name() string }

type fn struct{ n string }

func (f *fn) Name() string { return f.n }

type namer struct{ cache map[Obj]string }

func (t *namer) name(o Obj) string {
	if n, ok := t.cache[o]; ok {
		return n
	}
	n := o.Name() + "_"
	t.cache[o] = n
	return n
}

func main() {
	t := &namer{cache: map[Obj]string{}}
	a, b := &fn{"a"}, &fn{"b"}
	fmt.Println(t.name(a) == t.name(b), t.name(a) != t.name(b), t.name(a) == t.name(a))
}
