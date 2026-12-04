// Wake-ups without polling: a blocked select parked until a send, a close
// or a timer fires; timer Stop/Reset and ticker Stop; many canceled child
// contexts under one long-lived parent.
package main

import (
	"context"
	"fmt"
	"time"
)

func main() {
	a := make(chan int)
	b := make(chan string)
	done := make(chan struct{})
	go func() {
		time.Sleep(30 * time.Millisecond)
		a <- 7
		time.Sleep(30 * time.Millisecond)
		b <- "x"
		time.Sleep(30 * time.Millisecond)
		close(done)
	}()
	for i := 0; i < 3; i++ {
		start := time.Now()
		select {
		case v, ok := <-a:
			fmt.Println("a", v, ok)
		case s := <-b:
			fmt.Println("b", s)
		case _, ok := <-done:
			fmt.Println("done", ok)
		}
		if time.Since(start) > 25*time.Millisecond {
			fmt.Println("waited")
		}
	}

	t := time.NewTimer(time.Hour)
	fmt.Println("stop active:", t.Stop())
	t.Reset(20 * time.Millisecond)
	<-t.C
	fmt.Println("timer fired")
	fmt.Println("stop fired:", t.Stop())

	tk := time.NewTicker(10 * time.Millisecond)
	n := 0
	for range tk.C {
		n++
		if n == 3 {
			break
		}
	}
	tk.Stop()
	fmt.Println("ticks", n)

	fired := make(chan bool, 1)
	time.AfterFunc(10*time.Millisecond, func() { fired <- true })
	q := make(chan int)
	select {
	case <-fired:
		fmt.Println("afterfunc")
	case <-q:
	}

	root, cancelRoot := context.WithCancel(context.Background())
	for i := 0; i < 1000; i++ {
		c, cancel := context.WithTimeout(root, time.Minute)
		cancel()
		if c.Err() == nil {
			fmt.Println("not canceled", i)
		}
	}
	last, cancelLast := context.WithCancel(root)
	defer cancelLast()
	cancelRoot()
	<-last.Done()
	fmt.Println("children", last.Err())
}
