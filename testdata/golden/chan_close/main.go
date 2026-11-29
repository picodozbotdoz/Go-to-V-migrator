package main

import "fmt"

func main() {
	// unbuffered channel: rendezvous receive, then the sender closes and a
	// further receive observes the close with the zero value
	u := make(chan int)
	go func() {
		u <- 1
		close(u)
	}()
	v, ok1 := <-u
	fmt.Println("recv", v, ok1)
	v, ok2 := <-u
	fmt.Println("after close", v, ok2)

	// range over an unbuffered channel that the sender closes after the
	// last send; the loop must terminate at the close
	r := make(chan int)
	go func() {
		for i := 1; i <= 3; i++ {
			r <- i * 10
		}
		close(r)
	}()
	sum := 0
	for x := range r {
		sum += x
	}
	fmt.Println("sum", sum)

	// comma-ok loop draining a closed channel instead of range
	d := make(chan string, 2)
	d <- "a"
	d <- "b"
	close(d)
	for {
		s, ok := <-d
		if !ok {
			break
		}
		fmt.Println("drained", s)
	}
	fmt.Println("done")
}
