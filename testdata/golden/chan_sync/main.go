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

	// sync.OnceFunc: the returned wrapper runs the body once no matter how
	// many times or from how many goroutines it is called
	increment := sync.OnceFunc(func() {
		mu2.Lock()
		calls++
		mu2.Unlock()
	})
	increment()
	increment()
	var wg4 sync.WaitGroup
	for i := 0; i < 3; i++ {
		wg4.Add(1)
		go func() {
			defer wg4.Done()
			increment()
		}()
	}
	wg4.Wait()
	fmt.Println("oncefunc calls", calls)

	// sync.Mutex.TryLock: succeeds when free, fails while held, succeeds
	// again after release; every step is sequenced by channel handoffs
	var mu3 sync.Mutex
	if mu3.TryLock() {
		fmt.Println("trylock free: true")
		mu3.Unlock()
	}
	held := make(chan bool)
	release := make(chan bool)
	unlocked := make(chan bool)
	go func() {
		mu3.Lock()
		held <- true
		<-release
		mu3.Unlock()
		unlocked <- true
	}()
	<-held
	fmt.Println("trylock held:", !mu3.TryLock())
	release <- true
	<-unlocked
	fmt.Println("trylock after unlock:", mu3.TryLock())
	mu3.Unlock()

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
