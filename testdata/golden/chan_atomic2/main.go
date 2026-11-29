package main

import (
	"fmt"
	"sync"
	"sync/atomic"
)

func main() {
	// atomic.Value round-trip
	var v atomic.Value
	v.Store("first")
	fmt.Println("value load:", v.Load().(string))

	// concurrent Store/Load of the same type: which store wins is racy, so
	// only the count and the value type are asserted
	var wg sync.WaitGroup
	acks := make(chan string, 4)
	for i := 1; i <= 4; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			v.Store(fmt.Sprintf("v%d", id))
			acks <- v.Load().(string)
		}(i)
	}
	wg.Wait()
	close(acks)
	seen := 0
	prefixOK := true
	for a := range acks {
		seen++
		if len(a) < 2 || a[:1] != "v" {
			prefixOK = false
		}
	}
	fmt.Println("value seen", seen, "prefix ok:", prefixOK)

	// Int32 Swap and CompareAndSwap (previously missing on the Int types)
	var n atomic.Int32
	n.Store(5)
	old := n.Swap(9)
	fmt.Println("i32 swap old", old, "now", n.Load())
	fmt.Println("i32 cas 9->10:", n.CompareAndSwap(9, 10), "now", n.Load())
	fmt.Println("i32 cas 9->11:", n.CompareAndSwap(9, 11), "now", n.Load())

	// Int64
	var b atomic.Int64
	b.Store(1 << 40)
	fmt.Println("i64 swap old", b.Swap(2), "now", b.Load())
	fmt.Println("i64 cas 2->3:", b.CompareAndSwap(2, 3), "now", b.Load())

	// Uint types gain Swap for symmetry
	var u atomic.Uint32
	u.Store(7)
	fmt.Println("u32 swap", u.Swap(8), "now", u.Load())
	var u2 atomic.Uint64
	u2.Store(1 << 50)
	fmt.Println("u64 swap", u2.Swap(2), "now", u2.Load())
	fmt.Println("u64 cas 2->3:", u2.CompareAndSwap(2, 3), "now", u2.Load())

	// function forms on plain variables
	var x int32 = 3
	fmt.Println("fn swap i32", atomic.SwapInt32(&x, 6), "now", x)
	fmt.Println("fn cas i32 6->7:", atomic.CompareAndSwapInt32(&x, 6, 7), "now", x)
	fmt.Println("fn cas i32 6->8:", atomic.CompareAndSwapInt32(&x, 6, 8), "now", x)
	var y int64 = 300
	fmt.Println("fn swap i64", atomic.SwapInt64(&y, 400), "now", y)
	fmt.Println("fn cas i64 400->500:", atomic.CompareAndSwapInt64(&y, 400, 500), "now", y)

	// concurrent Add converges
	var c atomic.Int32
	c.Store(0)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.Add(1)
		}()
	}
	wg.Wait()
	fmt.Println("concurrent adds", c.Load())
}
