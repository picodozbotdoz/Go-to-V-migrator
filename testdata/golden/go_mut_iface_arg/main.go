package main

import (
	"fmt"
	"time"
)

type counter interface{ Inc() int }

type ctr struct{ n int }

func (x *ctr) Inc() int {
	x.n++
	return x.n
}

func work(k counter, done chan int) {
	time.Sleep(20 * time.Millisecond)
	done <- k.Inc()
}

// run returns before the goroutine uses k: the goroutine must hold its own
// copy of the interface value, not a pointer into run's frame.
func run(k counter, done chan int) {
	k.Inc()
	go work(k, done)
}

func clobber(n int) int {
	var buf [64]int
	for i := range buf {
		buf[i] = n * i
	}
	if n > 0 {
		return clobber(n-1) + buf[n%64]
	}
	return buf[3]
}

func main() {
	done := make(chan int)
	c := &ctr{}
	run(c, done)
	fmt.Println(clobber(50) > 0)
	fmt.Println(<-done, c.n)
}
