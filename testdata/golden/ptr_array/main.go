package main

import "fmt"

type fe [4]uint64

func mul(out *fe, a, b *fe) {
	for i := range out {
		out[i] = a[i]*b[i] + uint64(len(a))
	}
}

func fill(p *[8]byte, v byte) {
	for i := range p {
		p[i] = v + byte(i)
	}
}

type state struct {
	key   [8]byte
	nonce *[8]byte
}

func sum(p *[8]byte) (s int) {
	for _, b := range p[:] {
		s += int(b)
	}
	return
}

func main() {
	var x, y, z fe
	x[0], x[1], y[0], y[1] = 2, 3, 5, 7
	mul(&z, &x, &y)
	fmt.Println(z, x)
	p := &z
	p[3] = 99
	q := *p
	q[0] = 1
	fmt.Println(z, q, p[3])

	var k [8]byte
	fill(&k, 10)
	fmt.Println(k, sum(&k))

	s := state{}
	fmt.Println(s.nonce == nil)
	s.nonce = &s.key
	fill(s.nonce, 1)
	fmt.Println(s.key, s.nonce != nil, len(s.nonce))

	buf := []byte("abcdefghijkl")
	ap := (*[4]byte)(buf[2:])
	ap[0] = 'X'
	fmt.Println(string(buf), *ap)
	arr := [4]byte(buf[4:])
	arr[0] = 'Y'
	fmt.Println(string(buf), arr)

	n := new([3]int)
	n[1] = 5
	*n = [3]int{7, 8, 9}
	fmt.Println(*n, n[1])
	var np *[3]int
	fmt.Println(np == nil)
	np = n
	np[0] = 0
	fmt.Println(n[0], np == nil)
}
