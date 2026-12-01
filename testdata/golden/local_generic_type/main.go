package main

import "fmt"

func run[T any](f func() (T, error)) (T, bool) {
	type result struct {
		value T
		ok    bool
		err   error
	}
	ch := make(chan result, 1)
	go func() {
		v, err := f()
		ch <- result{value: v, ok: err == nil, err: err}
	}()
	r := <-ch
	return r.value, r.ok
}

func main() {
	v, ok := run(func() (int, error) { return 42, nil })
	fmt.Println(v, ok)
	s, ok2 := run(func() (string, error) { return "", fmt.Errorf("x") })
	fmt.Println(s, ok2)
}
