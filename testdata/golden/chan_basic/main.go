package main

import "fmt"

// echo reads ints until in is closed and answers on out, then closes it.
// A single spawned goroutine; every exchange is ordered by channel sync.
func echo(in chan int, out chan string, done chan bool) {
	for v := range in {
		out <- fmt.Sprintf("echo %d", v)
	}
	done <- true
}

func main() {
	// unbuffered handoff from a spawned goroutine
	hand := make(chan int)
	go func() { hand <- 41 }()
	v := <-hand
	fmt.Println("handoff", v)

	// request/response with one spawned goroutine
	in := make(chan int)
	out := make(chan string)
	done := make(chan bool)
	go echo(in, out, done)
	in <- 1
	fmt.Println(<-out)
	in <- 2
	fmt.Println(<-out)
	close(in)
	<-done

	// buffered channel: two buffered sends do not block, drained in order
	buf := make(chan string, 2)
	buf <- "a"
	buf <- "b"
	fmt.Println(<-buf)
	fmt.Println(<-buf)

	// close + comma-ok receives
	ck := make(chan int, 2)
	ck <- 7
	ck <- 9
	close(ck)
	x, ok1 := <-ck
	fmt.Println(x, ok1)
	x, ok2 := <-ck
	fmt.Println(x, ok2)
	x, ok3 := <-ck
	fmt.Println(x, ok3)

	// range over a channel closed after all sends
	rng := make(chan int, 4)
	for i := 1; i <= 4; i++ {
		rng <- i * i
	}
	close(rng)
	total := 0
	for r := range rng {
		total += r
	}
	fmt.Println("total", total)
}
