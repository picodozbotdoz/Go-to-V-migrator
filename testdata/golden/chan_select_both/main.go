package main

import (
	"context"
	"fmt"
	"time"
)

// A producer that sends through select and a consumer that receives through
// select on the same unbuffered channel (Reasonix's provider stream).
type chunk struct {
	n    int
	text string
}

func produce(ctx context.Context, out chan<- chunk) {
	defer close(out)
	for i := 0; i < 5; i++ {
		select {
		case out <- chunk{n: i, text: fmt.Sprint("c", i)}:
		case <-ctx.Done():
			return
		}
	}
}

func main() {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch := make(chan chunk)
	go produce(ctx, ch)
	timeout := time.After(5 * time.Second)
	got := 0
loop:
	for {
		select {
		case <-timeout:
			fmt.Println("timeout")
			break loop
		case c, ok := <-ch:
			if !ok {
				break loop
			}
			got++
			fmt.Println(c.n, c.text)
		}
	}
	fmt.Println("got", got)
}
