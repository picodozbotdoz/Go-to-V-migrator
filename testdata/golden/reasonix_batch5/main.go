package main

import (
	"context"
	"fmt"
	"time"
)

type Fn func()

func withCancel() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), time.Second)
}

func main() {
	ctx, cancel := withCancel()
	cancel()
	fmt.Println(ctx.Err() != nil)
	m1 := map[uint64]context.CancelFunc{1: cancel}
	m2 := map[uint64]Fn{2: func() { fmt.Println("fn2") }}
	for _, f := range m2 {
		f()
	}
	fmt.Println(len(m1), len(m2))
}
