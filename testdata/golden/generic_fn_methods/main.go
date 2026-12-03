package main

import (
	"fmt"
	"strconv"
)

type Conv[T any] func(int) (T, error)

func (c Conv[T]) Run(x int) (T, error) { return c(x) }

func (c Conv[T]) Twice(x int) []T {
	var out []T
	for i := 0; i < 2; i++ {
		a, _ := c(x + i)
		out = append(out, a)
	}
	return out
}

func toStr(x int) (string, error) { return strconv.Itoa(x * 2), nil }

func mk[T any](f func(int) (T, error)) []T { return Conv[T](f).Twice(3) }

func main() {
	v, err := Conv[string](toStr).Run(4)
	fmt.Println(v, err)
	fmt.Println(mk(toStr))
}
