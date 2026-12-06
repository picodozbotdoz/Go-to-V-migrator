package main

import (
	"fmt"
	"os"
	"strings"
)

type Iter[T ~string | ~[]byte] struct {
	data       T
	start, pos int
}

func (it *Iter[T]) Next() bool {
	if it.pos >= len(it.data) {
		return false
	}
	it.start = it.pos
	if it.data[it.pos] == ' ' {
		it.pos++
		return true
	}
	for it.pos < len(it.data) && it.data[it.pos] != ' ' {
		it.pos++
	}
	return true
}

func (it *Iter[T]) Value() T { return it.data[it.start:it.pos] }

type Hdr map[string][]string

func (h Hdr) Values(k string) []string { return h[k] }

func pager[T any](items []T) func(yield func(T) bool) {
	i := 0
	return func(yield func(T) bool) {
		for ; i < len(items); i++ {
			if !yield(items[i]) {
				i++
				return
			}
		}
	}
}

type node struct{ kids []*node }

func (n *node) add(kids ...*node) { n.kids = append(n.kids, kids...) }
func (n *node) insert(kids []*node) {
	for _, k := range kids {
		k.kids = nil
	}
	n.add(kids...)
}

func (n *node) reset() { n.kids = nil }

func pair() ([]int, bool) { return []int{1, 2}, true }

type setter struct{ f func() }

type Rule struct{ name string }

type Pal [][4]int32

var grand = map[[4]byte]int16{
	{'a', 'b'}:      1,
	{'c', 'd', 'e'}: 2,
}

type Rel struct {
	a  uint16
	xs []uint16
}

var parents = [2]Rel{{1, []uint16{1, 2}}, {2, []uint16{3}}}

type File interface{ Fd() uintptr }

type R struct{ rd, wr File }

func match(rules []*Rule, s string) (int, *Rule) {
	for i, r := range rules {
		if r.name == s {
			return i, r
		}
	}
	return -1, nil
}

func trim(a, b string) (string, string) {
	a, b = strings.TrimSpace(a), strings.TrimSpace(b)
	return a, b
}

func main() {
	fmt.Println(grand[[4]byte{'a', 'b'}], grand[[4]byte{'c', 'd', 'e'}], len(grand))
	fmt.Println(parents[0].xs, parents[1].a)
	p := make(Pal, 2)
	for i := range p {
		p[i][0] = int32(i + 1)
		p[i][3] = int32(i * 7)
	}
	fmt.Println(p)
	i, r := match([]*Rule{{"x"}, {"y"}}, "y")
	fmt.Println(i, r.name)
	ta, tb := trim("  a ", " b  ")
	fmt.Println(ta, tb)
	var rr R
	var err error
	rr.rd, rr.wr, err = os.Pipe()
	fmt.Println(err == nil, rr.rd != nil, rr.wr != nil)
	fmt.Printf("%q %d\n", "q", 3)

	si := &Iter[string]{data: "ab cd"}
	for si.Next() {
		fmt.Printf("[%s]", si.Value())
	}
	bi := &Iter[[]byte]{data: []byte("ef g")}
	for bi.Next() {
		fmt.Printf("[%s]", bi.Value())
	}
	fmt.Println()
	h := Hdr{"A": {"x", "y"}}
	for _, v := range h.Values("A") {
		fmt.Print(v, ";")
	}
	fmt.Println()
	p1 := pager([]int{1, 2, 3})
	p1(func(v int) bool { fmt.Print(v); return v < 2 })
	p1(func(v int) bool { fmt.Print(v); return true })
	p2 := pager([]string{"a", "b"})
	p2(func(v string) bool { fmt.Print(v); return true })
	fmt.Println()
	var root node
	root.insert([]*node{{}, {}})
	fmt.Println(len(root.kids))
	var anyv any
	var ok bool
	anyv, ok = pair()
	fmt.Println(anyv, ok)
	ch := make(chan Rule, 1)
	st := setter{f: func() {
		r := Rule{"sent"}
		select {
		case ch <- r:
		default:
		}
	}}
	st.f()
	fmt.Println((<-ch).name)
	for _, f := range []func(*node){(*node).reset} {
		f(&root)
	}
	fmt.Println(len(root.kids))
}
