package main

import "fmt"

type S struct {
	b *bool
	n *int
}

var g = &S{b: &[]bool{true}[0], n: &[]int{7}[0]}

func main() {
	fmt.Println(*g.b, *g.n)
	p := &[]string{"hi"}[0]
	*p += "!"
	fmt.Println(*p)
}
