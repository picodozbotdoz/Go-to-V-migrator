// ptr_slice: pointers to slices (*[]T): deref reads, appends, indexed and
// compound writes through the pointer, method expressions as values.
package main

import "fmt"

type holder struct{ p *[]int }

func add(p *[]int, v int) {
	*p = append(*p, v)
}

func first(p *[]int) int {
	r := *p
	if len(r) == 0 {
		return -1
	}
	(*p)[0] += 10
	return r[0] + len(*p)
}

func main() {
	var s []int
	add(&s, 1)
	add(&s, 2)
	f := first(&s)
	fmt.Println(s, f)
	h := holder{p: &s}
	add(h.p, 3)
	r := *h.p
	fmt.Println(r, len(*h.p), (*h.p)[2])
	q := &s
	*q = append(*q, 4)
	fmt.Println(s, *q)
}

func init() {
	s := []int{1, 2}
	p := &s
	(*p)[1] = 5
	(*p)[0] -= 3
	fmt.Println(s, (*p)[1:])
}

type pt struct{ x, y int }

func (p pt) sum() int          { return p.x + p.y }
func (p *pt) scale(k int)      { p.x *= k; p.y *= k }
func apply(f func(pt) int) int { return f(pt{2, 3}) }

func init() {
	fmt.Println(apply(pt.sum))
	sc := (*pt).scale
	p := &pt{1, 2}
	sc(p, 3)
	fmt.Println(*p)
	n := 5
	q := &n
	*q += 2
	*q <<= 1
	fmt.Println(n)
}
