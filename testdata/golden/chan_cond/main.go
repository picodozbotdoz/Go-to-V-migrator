package main

import (
	"fmt"
	"sync"
)

func main() {
	// Signal before anyone waits is a no-op; the loop-condition check saves
	// the waiter from blocking forever, in either scheduling order.
	var mu sync.Mutex
	cond := sync.NewCond(&mu)
	state := 0
	done := make(chan bool)
	go func() {
		mu.Lock()
		for state == 0 {
			cond.Wait()
		}
		state = 2
		mu.Unlock()
		done <- true
	}()
	mu.Lock()
	state = 1
	cond.Signal()
	mu.Unlock()
	<-done
	mu.Lock()
	fmt.Println("signal-noop final state", state)
	mu.Unlock()

	// A mutex handoff proves the waiter is parked before the signal: the
	// waiter holds mu until Wait releases it, so main can only proceed
	// once the waiter is inside Wait.
	var mu3 sync.Mutex
	cond3 := sync.NewCond(&mu3)
	ready := make(chan bool)
	woke := make(chan bool)
	go func() {
		mu3.Lock()
		ready <- true
		cond3.Wait()
		woke <- true
		mu3.Unlock()
	}()
	<-ready
	mu3.Lock()
	mu3.Unlock()
	cond3.Signal()
	<-woke
	fmt.Println("signaled waiter woke")

	// Broadcast wakes every waiter; each increments the guarded counter so
	// the total is deterministic (1 set by main + 3 waiters)
	var mu2 sync.Mutex
	cond2 := sync.NewCond(&mu2)
	count := 0
	var wg sync.WaitGroup
	started := make(chan bool, 3)
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mu2.Lock()
			started <- true
			for count == 0 {
				cond2.Wait()
			}
			count++
			mu2.Unlock()
		}()
	}
	for i := 0; i < 3; i++ {
		<-started
	}
	mu2.Lock()
	count = 1
	mu2.Unlock()
	cond2.Broadcast()
	wg.Wait()
	fmt.Println("broadcast count", count)
}
