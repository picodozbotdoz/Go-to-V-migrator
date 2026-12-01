package main

import (
	"errors"
	"fmt"
	"time"
)

type Req struct{ A int }
type Resp struct{ B string }

func run[T any](v T, fail bool) (T, bool) {
	type result struct {
		value T
		err   error
	}
	done := make(chan result, 1)
	go func() {
		var err error
		if fail {
			err = errors.New("boom")
		}
		done <- result{value: v, err: err}
	}()
	var zero T
	select {
	case res := <-done:
		if res.err != nil {
			return zero, false
		}
		return res.value, true
	case <-time.After(time.Second):
		return zero, false
	}
}

func main() {
	errs := make(chan error, 1)
	errs <- errors.New("e1")
	e := <-errs
	fmt.Println(e.Error())
	r, ok := run(&Req{A: 7}, false)
	fmt.Println(r.A, ok)
	p, ok2 := run(&Resp{B: "z"}, true)
	fmt.Println(p == nil, ok2)
	n, ok3 := run(5, false)
	fmt.Println(n, ok3)
}
