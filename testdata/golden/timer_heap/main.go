// Timers and tickers share one scheduler (a deadline heap): firing order,
// Stop/Reset results, AfterFunc, a ticker, and many short-lived timers.
package main

import (
	"fmt"
	"sync"
	"time"
)

func main() {
	ms := time.Millisecond
	out := make(chan string, 16)
	t3 := time.NewTimer(90 * ms)
	t1 := time.NewTimer(30 * ms)
	t2 := time.NewTimer(60 * ms)
	ts := time.NewTimer(45 * ms)
	fmt.Println("stop pending:", ts.Stop(), "stop again:", ts.Stop())
	time.AfterFunc(75*ms, func() { out <- "afterfunc" })
	for i, t := range []*time.Timer{t1, t2, t3} {
		go func(i int, t *time.Timer) { <-t.C; out <- fmt.Sprint("timer ", i+1) }(i, t)
	}
	for i := 0; i < 4; i++ {
		fmt.Println(<-out)
	}
	fmt.Println("stop fired:", t1.Stop())

	// Reset moves a pending timer later; the old deadline must not fire
	r := time.NewTimer(20 * ms)
	fmt.Println("reset pending:", r.Reset(80*ms))
	start := time.Now()
	<-r.C
	fmt.Println("reset fired late:", time.Since(start) >= 70*ms)

	tk := time.NewTicker(15 * ms)
	for i := 0; i < 3; i++ {
		<-tk.C
	}
	tk.Stop()
	select {
	case <-tk.C:
		fmt.Println("tick after stop")
	case <-time.After(60 * ms):
		fmt.Println("ticker stopped")
	}

	// many short-lived timers: all stopped ones stay silent
	var wg sync.WaitGroup
	var mu sync.Mutex
	fired := 0
	for i := 0; i < 500; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			t := time.AfterFunc(time.Hour, func() { mu.Lock(); fired++; mu.Unlock() })
			if !t.Stop() {
				panic("stop")
			}
			<-time.After(time.Duration(i%5) * ms)
		}(i)
	}
	wg.Wait()
	fmt.Println("fired:", fired)
}
