package main

import (
	"fmt"
	"sync"
)

func main() {
	// Part A: fan-out/fan-in. Four producers push 25 numbered items each
	// into one shared channel; six workers forward everything into a
	// merged buffer; a closer closes the shared channel once all producers
	// finished. Printed aggregates are order independent.
	const numProducers = 4
	const numWorkers = 6
	const itemsPerProducer = 25

	task := make(chan int, numProducers*itemsPerProducer)
	merged := make(chan int, numProducers*itemsPerProducer)

	var pwg sync.WaitGroup
	for p := 1; p <= numProducers; p++ {
		pwg.Add(1)
		go func(id int) {
			defer pwg.Done()
			for i := 1; i <= itemsPerProducer; i++ {
				task <- id*1000 + i
			}
		}(p)
	}
	go func() {
		pwg.Wait()
		close(task)
	}()

	var wwg sync.WaitGroup
	for w := 0; w < numWorkers; w++ {
		wwg.Add(1)
		go func() {
			defer wwg.Done()
			for v := range task {
				merged <- v
			}
		}()
	}

	go func() {
		wwg.Wait()
		close(merged)
	}()

	count := 0
	sum := 0
	min := 0
	max := 0
	for v := range merged {
		if count == 0 || v < min {
			min = v
		}
		if count == 0 || v > max {
			max = v
		}
		sum += v
		count++
	}
	fmt.Println("merged items", count, "sum", sum, "min", min, "max", max)

	// Part B: per-producer pipelines. Each producer feeds its own channel;
	// a collector goroutine per producer sums the items and reports through
	// the collector's own channel, so main reads results in producer order.
	itemCh := make([]chan int, numProducers)
	cks := make([]chan int, numProducers)
	var pwg2 sync.WaitGroup
	var cwg sync.WaitGroup
	for p := 0; p < numProducers; p++ {
		itemCh[p] = make(chan int, itemsPerProducer)
		cks[p] = make(chan int, 1)
		pwg2.Add(1)
		go func(out chan int, id int) {
			defer pwg2.Done()
			for i := 1; i <= itemsPerProducer; i++ {
				out <- id*1000 + i
			}
			close(out)
		}(itemCh[p], p+1)
		cwg.Add(1)
		go func(in chan int, res chan int) {
			defer cwg.Done()
			s := 0
			for v := range in {
				s += v
			}
			res <- s
			close(res)
		}(itemCh[p], cks[p])
	}
	pwg2.Wait()
	cwg.Wait()
	for p := 0; p < numProducers; p++ {
		fmt.Println("collect", p+1, "sum", <-cks[p])
	}

	// Part C: three-stage pipeline with unbuffered handoffs; the final sum
	// is deterministic.
	c1 := make(chan int)
	c2 := make(chan int)
	ack := make(chan int)
	go func() {
		for i := 1; i <= 20; i++ {
			c1 <- i
		}
		close(c1)
	}()
	go func() {
		for v := range c1 {
			c2 <- v * v
		}
		close(c2)
	}()
	go func() {
		s := 0
		for v := range c2 {
			s += v
		}
		ack <- s
	}()
	fmt.Println("pipeline sum", <-ack)

	fmt.Println("stress done")
}
