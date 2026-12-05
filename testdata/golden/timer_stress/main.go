// Stress test of the shared timer scheduler under concurrency, with only
// timing-independent results printed (so V must match Go exactly): Stop and
// Reset return values, each armed timer firing exactly once, stopped timers
// never firing, and tickers delivering after many concurrent changes.
package main

import (
	"fmt"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	ms := time.Millisecond
	var wg sync.WaitGroup
	var stopTrue, resetFalse, fired, stopAfterFire, rearmStop atomic.Int64
	for g := 0; g < 20; g++ {
		wg.Add(1)
		go func(g int) {
			defer wg.Done()
			for i := 0; i < 50; i++ {
				t := time.NewTimer(time.Hour)
				if t.Stop() {
					stopTrue.Add(1)
				}
				if !t.Reset(time.Duration(1+(g*7+i)%5) * ms) {
					resetFalse.Add(1)
				}
				<-t.C
				fired.Add(1)
				if !t.Stop() {
					stopAfterFire.Add(1)
				}
				t.Reset(time.Hour)
				if t.Stop() {
					rearmStop.Add(1)
				}
			}
		}(g)
	}
	var afterFired, stoppedFired atomic.Int64
	var fwg sync.WaitGroup
	for i := 0; i < 1000; i++ {
		fwg.Add(1)
		time.AfterFunc(time.Duration(i%7)*ms, func() { afterFired.Add(1); fwg.Done() })
		s := time.AfterFunc(time.Hour, func() { stoppedFired.Add(1) })
		if !s.Stop() {
			panic("stop of pending AfterFunc returned false")
		}
	}
	ticks := make([]int, 10)
	var twg sync.WaitGroup
	for k := 0; k < 10; k++ {
		twg.Add(1)
		go func(k int) {
			defer twg.Done()
			tk := time.NewTicker(time.Duration(1+k%3) * ms)
			for ticks[k] < 5 {
				<-tk.C
				ticks[k]++
				if ticks[k] == 2 {
					tk.Reset(2 * ms)
				}
			}
			tk.Stop()
		}(k)
	}
	wg.Wait()
	fwg.Wait()
	twg.Wait()
	time.Sleep(20 * ms)
	fmt.Println("stop pending:", stopTrue.Load(), "reset after stop false:", resetFalse.Load())
	fmt.Println("fired:", fired.Load(), "stop after fire false:", stopAfterFire.Load(), "rearm+stop true:", rearmStop.Load())
	fmt.Println("afterfunc fired:", afterFired.Load(), "stopped fired:", stoppedFired.Load())
	fmt.Println("ticks:", ticks)
}
