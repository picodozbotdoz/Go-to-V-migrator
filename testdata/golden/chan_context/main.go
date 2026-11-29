package main

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

type ctxKey string

func worker(ctx context.Context, id int, out chan<- string, wg *sync.WaitGroup) {
	defer wg.Done()
	for i := 0; ; i++ {
		select {
		case <-ctx.Done():
			out <- fmt.Sprintf("worker %d stopped: %v", id, ctx.Err())
			return
		default:
		}
		time.Sleep(time.Millisecond)
	}
}

func slow(ctx context.Context) error {
	select {
	case <-time.After(time.Second):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func lookup(ctx context.Context) string {
	if v, ok := ctx.Value(ctxKey("user")).(string); ok {
		return v
	}
	return "anonymous"
}

func main() {
	bg := context.Background()
	fmt.Println(bg.Err() == nil, lookup(bg))

	ctx, cancel := context.WithCancel(bg)
	out := make(chan string, 2)
	var wg sync.WaitGroup
	for i := 1; i <= 2; i++ {
		wg.Add(1)
		go worker(ctx, i, out, &wg)
	}
	time.Sleep(5 * time.Millisecond)
	cancel()
	wg.Wait()
	close(out)
	n := 0
	for s := range out {
		_ = s
		n++
	}
	fmt.Println("stopped workers:", n)
	fmt.Println(ctx.Err(), errors.Is(ctx.Err(), context.Canceled))
	cancel() // idempotent

	tctx, tcancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer tcancel()
	err := slow(tctx)
	fmt.Println(err, errors.Is(err, context.DeadlineExceeded), err == context.DeadlineExceeded)
	_, has := tctx.Deadline()
	_, hasBg := bg.Deadline()
	fmt.Println(has, hasBg)

	// cancellation propagates to children, not to parents
	parent, pcancel := context.WithCancel(context.Background())
	child, ccancel := context.WithTimeout(parent, time.Hour)
	defer ccancel()
	vctx := context.WithValue(child, ctxKey("user"), "donnie")
	fmt.Println(lookup(vctx), lookup(parent))
	pcancel()
	<-vctx.Done()
	fmt.Println("child:", child.Err(), "value ctx:", vctx.Err())

	c2, cancel2 := context.WithCancel(context.Background())
	sub, subCancel := context.WithCancel(c2)
	subCancel()
	fmt.Println(sub.Err() != nil, c2.Err() == nil)
	cancel2()

	cc, ccause := context.WithCancelCause(context.Background())
	ccause(errors.New("shutdown requested"))
	fmt.Println(cc.Err(), context.Cause(cc))

	// a context-aware loop like picoclaw's agent loop
	lctx, lcancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer lcancel()
	ticks := 0
	tk := time.NewTicker(time.Millisecond)
	defer tk.Stop()
loop:
	for {
		select {
		case <-lctx.Done():
			break loop
		case <-tk.C:
			ticks++
		}
	}
	fmt.Println("loop ended", ticks > 3, lctx.Err())
	todo := context.TODO()
	fmt.Println(todo.Err() == nil)
}
