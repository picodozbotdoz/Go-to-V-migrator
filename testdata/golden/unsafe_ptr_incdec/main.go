package main

import (
	"fmt"
	"sync"
	"unsafe"
)

type page struct{ used int }

var arr [2]page

type cell struct{ v int64 }

type holder struct{ p *page }

type hook func() func(*page, *error)

var closeHook = func() func(*page, *error) { return nil }

func pair() (int, func(int) int) { return 1, nil }

func dead(n int) int {
	if n > 0 {
		goto done
	}
	return 1
	goto done
done:
	return 2
}

func callVia(h uintptr, x int32) {
	(*(*func(int32))(unsafe.Pointer(&struct{ uintptr }{h})))(x)
}

func say(x int32) { fmt.Println("say", x) }

func main() {
	sf := say
	callVia(*(*uintptr)(unsafe.Pointer(&sf)), 7)
	fmt.Println(dead(0), dead(1))
	pg := &page{used: 3}
	p := uintptr(unsafe.Pointer(pg))
	(*page)(unsafe.Pointer(p)).used--
	(*page)(unsafe.Pointer(p)).used++
	(*page)(unsafe.Pointer(p)).used--
	fmt.Println(pg.used, closeHook() == nil)
	n, f := pair()
	fmt.Println(n, f == nil)
	var fs []func() error
	fs = append(fs, func() error { return nil })
	var gs []func()
	gs = append(gs, func() {})
	fmt.Println(len(fs), len(gs), fs[0]() == nil)
	var mu sync.RWMutex
	l := mu.RLocker()
	l.Lock()
	l.Unlock()
	h := &holder{p: pg}
	q := uintptr(unsafe.Pointer(&h.p))
	pg.used = 1
	(**(**page)(unsafe.Pointer(q))).used = 9
	(*(*[2]page)(unsafe.Pointer(&arr)))[1].used = pg.used
	fmt.Println(pg.used, arr[1].used)
	cs := [3]cell{{1}, {2}, {3}}
	ap := unsafe.Add(unsafe.Pointer(&cs[0]), 2*unsafe.Sizeof(cs[0]))
	fmt.Println((*cell)(ap).v)
	fmt.Println("ok")
}
