package main

import (
	"fmt"
	"sort"
	"unsafe"
)

type reg struct {
	regs map[uintptr]struct{}
	n    map[uintptr]int
}

func main() {
	r := &reg{regs: map[uintptr]struct{}{}, n: map[uintptr]int{}}
	a, b := new(int), new(int)
	pa, pb := uintptr(unsafe.Pointer(a)), uintptr(unsafe.Pointer(b))
	r.regs[pa] = struct{}{}
	r.n[pa]++
	r.n[pa]++
	r.n[pb] = 5
	_, ok := r.regs[pa]
	_, ok2 := r.regs[pb]
	fmt.Println(ok, ok2, len(r.regs), r.n[pa], r.n[pb])
	delete(r.n, pa)
	m := map[uintptr]string{1: "one", 7: "seven"}
	var ks []int
	for k, v := range m {
		ks = append(ks, int(k)+len(v))
	}
	sort.Ints(ks)
	fmt.Println(len(r.n), ks, m[7])
}
