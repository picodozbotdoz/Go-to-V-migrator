package main

import (
	"context"
	"fmt"
)

type keyA struct{}
type keyB struct{}
type intKey int
type pairKey struct {
	ns   string
	slot int
}

func main() {
	pk1, pk2 := new(int), new(int)
	ctx := context.Background()
	ctx = context.WithValue(ctx, keyA{}, "a")
	ctx = context.WithValue(ctx, intKey(7), "seven")
	ctx = context.WithValue(ctx, pairKey{"x", 1}, "pair")
	ctx = context.WithValue(ctx, pk1, "p1")
	ctx = context.WithValue(ctx, "plain", "str")
	fmt.Println(ctx.Value(keyA{}), ctx.Value(keyB{}))
	fmt.Println(ctx.Value(intKey(7)), ctx.Value(intKey(8)), ctx.Value(7))
	fmt.Println(ctx.Value(pairKey{"x", 1}), ctx.Value(pairKey{"x", 2}))
	fmt.Println(ctx.Value(pk1), ctx.Value(pk2))
	fmt.Println(ctx.Value("plain"), ctx.Value("other"))
}
