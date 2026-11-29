package main

import (
	"fmt"
	"sync"
)

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func main() {
	// Go's private-slot ordering: Put a; Put b; Get; Get; Get -> a b nil
	p := &sync.Pool{}
	p.Put("a")
	p.Put("b")
	x1 := p.Get()
	x2 := p.Get()
	x3 := p.Get()
	fmt.Println(asString(x1), asString(x2), asString(x3))

	// the third Get returned the nil interface
	fmt.Println("third empty:", x3 == nil)

	// Put(nil) is ignored by Go, so the pool stays empty
	var q sync.Pool
	q.Put(nil)
	fmt.Println("after nil put:", q.Get() == nil)

	// private slot first (w), then shared in LIFO order: z y x
	r := &sync.Pool{}
	r.Put("w")
	r.Put("x")
	r.Put("y")
	r.Put("z")
	fmt.Println(asString(r.Get()), asString(r.Get()), asString(r.Get()), asString(r.Get()))
	fmt.Println("r drained:", r.Get() == nil)

	// concurrent Put/Get round-trips: each goroutine Gets immediately after
	// its own Put, so its value comes back from the private slot in every
	// implementation and in Go regardless of GC timing (a whole-pool drain
	// would NOT be deterministic here: Go's GC-driven victim cleanup may
	// drop pooled items between the barrier and a later Get)
	var wg sync.WaitGroup
	var pool sync.Pool
	results := make([]string, 5)
	for i := 1; i <= 4; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			pool.Put(fmt.Sprintf("v%d", id))
			results[id] = asString(pool.Get())
		}(i)
	}
	wg.Wait()
	fmt.Println("roundtrips", results[1] == "v1", results[2] == "v2", results[3] == "v3", results[4] == "v4")
}
