package main

import (
	"errors"
	"fmt"
)

type ID struct{ value any }

type Pair struct {
	A   ID
	Err error
	N   int
	Arr [2]any
}

var errX = errors.New("x")

func main() {
	a, b, c := ID{1}, ID{1}, ID{"1"}
	fmt.Println(a == b, a == c, a != c, ID{} == ID{})
	p := Pair{A: a, Err: errX, N: 2, Arr: [2]any{1, "s"}}
	q := Pair{A: b, Err: errX, N: 2, Arr: [2]any{1, "s"}}
	r := q
	r.Err = errors.New("x")
	s := q
	s.Arr[1] = "t"
	fmt.Println(p == q, p == r, p != s)
}
