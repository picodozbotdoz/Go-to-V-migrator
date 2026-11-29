package main

import (
	"fmt"
	"sync"
)

// worker signals the WaitGroup and reports into its own channel, so the
// receive order is forced no matter how the goroutines interleave.
func worker(id int, w *sync.WaitGroup, results chan string) {
	defer w.Done()
	results <- fmt.Sprintf("worker %d done", id)
}

func main() {
	// closure goroutine capturing a local (heap-boxed)
	base := 10
	out := make(chan int)
	go func() { out <- base + 5 }()
	fmt.Println(<-out)

	// closure goroutine capturing a mutated local
	sum := 0
	ack := make(chan bool)
	go func() {
		sum += 32
		ack <- true
	}()
	<-ack
	fmt.Println("sum", sum)

	// named-function goroutines sharing a WaitGroup passed by pointer;
	// each worker has its own result channel, drained in a fixed order
	var wg sync.WaitGroup
	chans := make([]chan string, 3)
	for i := 0; i < 3; i++ {
		chans[i] = make(chan string, 1)
		wg.Add(1)
		go worker(i+1, &wg, chans[i])
	}
	wg.Wait()
	for i := 0; i < 3; i++ {
		fmt.Println(<-chans[i])
	}

	// several closure goroutines fan into one buffered channel; WaitGroup
	// guarantees all sends happened before the channel is closed and drained
	var wg2 sync.WaitGroup
	fan := make(chan int, 6)
	for n := 1; n <= 3; n++ {
		wg2.Add(1)
		go func(m int) {
			defer wg2.Done()
			fan <- m * 100
			fan <- m*100 + 1
		}(n)
	}
	wg2.Wait()
	close(fan)
	count := 0
	total := 0
	for v := range fan {
		count++
		total += v
	}
	fmt.Println("fan", count, total)
}
