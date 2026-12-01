package main

import (
	"fmt"
	"sync"
	"unsafe"
)

type page struct{ used int }

type hook func() func(*page, *error)

var closeHook = func() func(*page, *error) { return nil }

func pair() (int, func(int) int) { return 1, nil }

func main() {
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
	fmt.Println("ok")
}
