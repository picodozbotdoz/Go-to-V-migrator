package main

import (
	"fmt"
	"time"
)

type TS struct {
	id  string
	sem chan struct{}
	res chan int
	out chan *TS
}

func pending(m map[int]chan *TS, id int) bool {
	ch := m[id]
	return ch == nil
}

func acquire(ts *TS) string {
	if ts.sem == nil {
		return "no limit"
	}
	select {
	case ts.sem <- struct{}{}:
		return "acquired"
	case <-time.After(50 * time.Millisecond):
		return "timeout"
	}
}

func main() {
	root := &TS{id: "root"}
	fmt.Println(root.sem == nil, root.res == nil, acquire(root))
	child := &TS{id: "child", sem: make(chan struct{}, 1)}
	fmt.Println(child.sem == nil, acquire(child), acquire(child))
	var c chan string
	fmt.Println(c == nil, c != nil)
	select {
	case v := <-c:
		fmt.Println("got", v)
	default:
		fmt.Println("nil chan never ready")
	}
	c = make(chan string, 1)
	c <- "x"
	fmt.Println(c == nil, <-c)
	var z TS
	fmt.Println(z.sem == nil, z.out == nil)
	m := map[int]chan *TS{1: make(chan *TS)}
	fmt.Println(pending(m, 1), pending(m, 2))
}
