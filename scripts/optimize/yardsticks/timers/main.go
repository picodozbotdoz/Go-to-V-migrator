// Yardstick "timers": the timer traffic of one picoclaw reply, repeated.
// Each reply makes contexts with deadlines (HTTP client, tool calls), arms
// and stops timers (rate limiter Wait, websocket write deadlines) and keeps
// a few long-lived tickers. Score: CPU ms and peak threads.
package main

import (
	"context"
	"fmt"
	"sync"
	"time"
)

func reply(i int, wg *sync.WaitGroup) int {
	defer wg.Done()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	ctx2, cancel2 := context.WithTimeout(ctx, 10*time.Second)
	t := time.NewTimer(time.Minute)
	n := 0
	select {
	case <-ctx2.Done():
	case <-t.C:
	default:
		n = i % 7
	}
	t.Reset(time.Hour)
	t.Stop()
	cancel2()
	f := time.AfterFunc(time.Hour, func() {})
	f.Stop()
	return n
}

func main() {
	tk := time.NewTicker(time.Hour)
	defer tk.Stop()
	sum := 0
	var mu sync.Mutex
	for round := 0; round < 40; round++ {
		var wg sync.WaitGroup
		for s := 0; s < 50; s++ {
			wg.Add(1)
			go func(i int) {
				v := reply(i, &wg)
				mu.Lock()
				sum += v
				mu.Unlock()
			}(round*50 + s)
		}
		wg.Wait()
	}
	fmt.Println("replies", 40*50, "sum", sum)
}
