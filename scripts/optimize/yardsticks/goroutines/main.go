// Yardstick "goroutines": the goroutine shapes of the picoclaw gateway, and a
// stress test for the M:N scheduler (GSCHED=1). Long-lived workers parked on
// channels and selects (channel manager workers, event subscribers, ping
// loops on tickers), one short goroutine per message, goroutines blocked in
// a socket accept/read while others must keep running, a mutex held across a
// channel wait, deep recursion, and data that lives only on the stack of a
// parked goroutine across collections. Output is deterministic and must
// match `go run`. Score: CPU ms and peak threads.
package main

import (
	"context"
	"fmt"
	"net"
	"sync"
	"time"
)

type msg struct {
	id   int
	body []int
}

// worker: a long-lived consumer, like channels.Manager.runWorker
func worker(ctx context.Context, in <-chan msg, out chan<- int, wg *sync.WaitGroup) {
	defer wg.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case m, ok := <-in:
			if !ok {
				return
			}
			s := 0
			for _, v := range m.body {
				s += v
			}
			out <- s + m.id
		}
	}
}

// pinger: like pico pingLoop, a ticker loop that exits on ctx
var ticks int64
var tmu sync.Mutex

func pinger(ctx context.Context, wg *sync.WaitGroup) {
	defer wg.Done()
	t := time.NewTicker(2 * time.Millisecond)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			tmu.Lock()
			ticks++
			tmu.Unlock()
		}
	}
}

func depth(n int) int {
	var pad [64]byte
	pad[n%64] = byte(n)
	if n == 0 {
		return int(pad[0])
	}
	return depth(n-1) + int(pad[n%64]&1)
}

// keeper: data reachable only from its own stack while it is parked
func keeper(id int, start <-chan struct{}, res chan<- int) {
	m := make(map[int][]byte)
	for i := 0; i < 50; i++ {
		b := make([]byte, 100+i)
		for j := range b {
			b[j] = byte(id + i + j)
		}
		m[i] = b
	}
	<-start
	s := 0
	for i := 0; i < 50; i++ {
		for _, c := range m[i] {
			s += int(c)
		}
	}
	res <- s
}

func main() {
	// 1. data on parked stacks survives collections
	start := make(chan struct{})
	kres := make(chan int, 64)
	for i := 0; i < 64; i++ {
		go keeper(i, start, kres)
	}
	junk := 0
	for i := 0; i < 20000; i++ {
		b := make([]byte, 1000)
		junk += len(b)
	}
	close(start)
	ks := 0
	for i := 0; i < 64; i++ {
		ks += <-kres
	}
	fmt.Println("keepers", ks, junk)

	// 2. a goroutine blocked in accept, one in read; the rest must run
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		fmt.Println("listen", err)
		return
	}
	got := make(chan string, 1)
	go func() {
		c, err := ln.Accept()
		if err != nil {
			got <- "accept error"
			return
		}
		buf := make([]byte, 5)
		n, _ := c.Read(buf)
		got <- string(buf[:n])
		c.Close()
	}()

	// 3. long-lived workers and one goroutine per message
	ctx, cancel := context.WithCancel(context.Background())
	var wg sync.WaitGroup
	in := make(chan msg, 16)
	out := make(chan int, 16)
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go worker(ctx, in, out, &wg)
	}
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go pinger(ctx, &wg)
	}
	total := 0
	var pwg sync.WaitGroup
	for r := 0; r < 40; r++ {
		for i := 0; i < 50; i++ {
			pwg.Add(1)
			go func(id int) {
				defer pwg.Done()
				b := make([]int, 20)
				for j := range b {
					b[j] = id * j
				}
				in <- msg{id: id, body: b}
			}(r*50 + i)
		}
		for i := 0; i < 50; i++ {
			total += <-out
		}
	}
	pwg.Wait()
	fmt.Println("messages", total)

	// 4. a mutex held across a channel wait, contended by others
	var mu sync.Mutex
	shared := 0
	gate := make(chan int)
	var mwg sync.WaitGroup
	mwg.Add(1)
	go func() {
		defer mwg.Done()
		mu.Lock()
		shared += <-gate
		mu.Unlock()
	}()
	time.Sleep(5 * time.Millisecond)
	for i := 0; i < 20; i++ {
		mwg.Add(1)
		go func(k int) {
			defer mwg.Done()
			mu.Lock()
			shared += k
			mu.Unlock()
		}(i)
	}
	time.Sleep(5 * time.Millisecond)
	gate <- 1000
	mwg.Wait()
	fmt.Println("mutex", shared)

	// 5. ping-pong pairs over unbuffered channels
	var ppwg sync.WaitGroup
	sums := make([]int, 100)
	for p := 0; p < 100; p++ {
		a, b := make(chan int), make(chan int)
		ppwg.Add(2)
		go func() {
			defer ppwg.Done()
			for v := range a {
				b <- v + 1
			}
			close(b)
		}()
		go func(p int) {
			defer ppwg.Done()
			v := p
			for i := 0; i < 200; i++ {
				a <- v
				v = <-b
			}
			close(a)
			for range b {
			}
			sums[p] = v
		}(p)
	}
	ppwg.Wait()
	ps := 0
	for _, v := range sums {
		ps += v
	}
	fmt.Println("pingpong", ps)

	// 6. select timeouts, sleeps and deadlines in goroutines
	order := make(chan int, 4)
	for _, d := range []int{150, 20, 80} {
		go func(d int) {
			time.Sleep(time.Duration(d) * time.Millisecond)
			order <- d
		}(d)
	}
	fmt.Println("sleep order", <-order, <-order, <-order)
	never := make(chan int)
	tm := make(chan string)
	go func() {
		select {
		case <-never:
			tm <- "never"
		case <-time.After(15 * time.Millisecond):
			tm <- "timeout"
		}
	}()
	fmt.Println("select", <-tm)
	dctx, dcancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	dres := make(chan string)
	go func() {
		<-dctx.Done()
		dres <- dctx.Err().Error()
	}()
	fmt.Println("deadline", <-dres)
	dcancel()

	// 7. deep recursion on a goroutine stack
	dr := make(chan int)
	go func() { dr <- depth(20000) }()
	fmt.Println("depth", <-dr)

	// unblock the accept goroutine
	c, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		fmt.Println("dial", err)
		return
	}
	c.Write([]byte("hello"))
	fmt.Println("socket", <-got)
	c.Close()
	ln.Close()

	cancel()
	close(in)
	wg.Wait()
	tmu.Lock()
	alive := ticks > 0
	tmu.Unlock()
	fmt.Println("pingers ticked", alive)
}
