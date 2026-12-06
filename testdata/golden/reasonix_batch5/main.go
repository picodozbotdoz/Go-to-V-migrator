package main

import (
	"context"
	"encoding/json"
	"fmt"
	"reflect"
	"time"
)

type item struct {
	A int `json:"a"`
}

func listOf(n int) []item {
	out := make([]item, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, item{i})
	}
	return out
}

type rd struct {
	raw []byte
	pos int
	src []byte
}

func (r *rd) fill() {
	if r.pos > 0 && r.pos < len(r.raw) {
		copy(r.raw, r.raw[r.pos:])
	}
	r.raw = r.raw[:len(r.raw)-r.pos]
	r.pos = 0
	n := copy(r.raw[len(r.raw):cap(r.raw)], r.src)
	r.src = r.src[n:]
	r.raw = r.raw[:len(r.raw)+n]
}

type Fn func()

type Anchor string

type big struct{ n int }

func pick(a, b *big, first bool) (*big, *big) {
	if first {
		return a, b
	}
	return b, a
}

func expand(m map[string]int) map[string]int {
	out := map[string]int{}
	for k, v := range m {
		m = map[string]int{k + "1": v, k + "2": v * 10}
		for k2, v2 := range m {
			out[k2] = v2
		}
	}
	return out
}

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
	res := expand(map[string]int{"a": 1, "b": 2, "c": 3})
	fmt.Println(len(res), res["a1"], res["b2"], res["c1"])
	xs := []int{1, 2, 3}
	sum := 0
	for _, x := range xs {
		xs = []int{100}
		sum += x
	}
	fmt.Println(sum, xs)
	anchors := map[string]*big{}
	for _, a := range []Anchor{"x", "y"} {
		anchors[string(a)] = &big{len(a)}
	}
	fmt.Println(len(anchors), anchors["y"].n)
	p, q := pick(&big{1}, &big{2}, false)
	fmt.Println(p.n, q.n)
	b0, _ := json.Marshal(listOf(0))
	b2, _ := json.Marshal(listOf(2))
	fmt.Println(string(b0), string(b2), listOf(0) == nil)
	var iso struct {
		Providers []item `json:"providers"`
	}
	rv := reflect.ValueOf(&iso)
	fmt.Println(rv.Kind(), rv.Elem().Kind(), rv.Elem().NumField())
	_ = json.Unmarshal([]byte(`{"providers":[{"a":7}]}`), &iso)
	fmt.Println(len(iso.Providers), iso.Providers[0].A)
	r := &rd{raw: make([]byte, 0, 4), src: []byte("abcdefg")}
	for i := 0; i < 3; i++ {
		r.fill()
		fmt.Print(string(r.raw), cap(r.raw), ";")
		r.pos = len(r.raw)
	}
	fmt.Println()
}
