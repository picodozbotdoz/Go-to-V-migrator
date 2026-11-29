package main

import (
	"fmt"
	"sync"
)

func main() {
	// OnceValue computes once and caches: direct repeat calls
	var mu sync.Mutex
	calls := 0
	g := sync.OnceValue(func() int {
		mu.Lock()
		calls++
		mu.Unlock()
		return 42
	})
	a := g()
	b := g()
	fmt.Println(a, b, "calls", calls)

	// the cached value persists across a WaitGroup barrier of concurrent
	// first-time callers; the body still ran exactly once
	acks := make(chan int, 3)
	var wg sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			acks <- g()
		}()
	}
	wg.Wait()
	close(acks)
	same := true
	for v := range acks {
		if v != 42 {
			same = false
		}
	}
	fmt.Println("concurrent same value:", same, "calls", calls)

	// a second OnceValue keeps its own state
	h := sync.OnceValue(func() string {
		mu.Lock()
		calls++
		mu.Unlock()
		return "hello"
	})
	fmt.Println(h(), h(), "calls", calls)
}
