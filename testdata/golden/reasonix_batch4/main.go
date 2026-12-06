package main

import (
	"fmt"
	"os"
	"strings"
)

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
}
