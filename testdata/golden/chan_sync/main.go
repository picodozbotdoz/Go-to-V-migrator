package main

import (
	"fmt"
	"sync"
)

func main() {
	// sync.Mutex: two goroutines incrementing a guarded counter 200 times;
	// stdout only after WaitGroup + channel drain, so it is deterministic
	var mu sync.Mutex
	n := 0
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				mu.Lock()
				n++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	fmt.Println("counter", n)

	// sync.RWMutex: writer publishes, readers acknowledge through a buffered
	// channel drained only after the WaitGroup barrier
	var rw sync.RWMutex
	value := 0
	rw.Lock()
	value = 7
	rw.Unlock()

	var wg2 sync.WaitGroup
	ack := make(chan string, 2)
	for i := 0; i < 2; i++ {
		wg2.Add(1)
		go func() {
			defer wg2.Done()
			rw.RLock()
			ack <- fmt.Sprintf("read %d", value)
			rw.RUnlock()
		}()
	}
	wg2.Wait()
	close(ack)
	fmt.Println(<-ack)
	fmt.Println(<-ack)

	// sync.Once: two calls, body runs once (guarded mutations inside)
	var once sync.Once
	var mu2 sync.Mutex
	calls := 0
	once.Do(func() {
		mu2.Lock()
		calls++
		mu2.Unlock()
	})
	once.Do(func() {
		mu2.Lock()
		calls++
		mu2.Unlock()
	})
	fmt.Println("once calls", calls)

	// sync.WaitGroup as the finish barrier; workers signal on a buffered
	// channel whose len is read after Wait
	var wg3 sync.WaitGroup
	fin := make(chan bool, 3)
	for i := 0; i < 3; i++ {
		wg3.Add(1)
		go func() {
			defer wg3.Done()
			fin <- true
		}()
	}
	wg3.Wait()
	fmt.Println("workers finished", len(fin))
}
