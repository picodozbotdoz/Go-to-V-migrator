package main

import (
	"fmt"
	"iter"
	"maps"
	"slices"
)

type g struct{ m map[string]int }

func (x *g) vals() iter.Seq[int] {
	if x.m == nil {
		return nil
	}
	return maps.Values(x.m)
}

func upTo(n int) iter.Seq[int] {
	return func(yield func(int) bool) {
		for i := 0; i < n; i++ {
			if !yield(i * i) {
				return
			}
		}
	}
}

func main() {
	for v := range upTo(4) {
		fmt.Println("sq", v)
	}
	x := &g{m: map[string]int{"a": 1, "b": 2}}
	s := 0
	for v := range x.vals() {
		s += v
	}
	fmt.Println(s, slices.Sorted(maps.Keys(x.m)))
}
