// Exercises the names.go identifier renames end-to-end through the sync and
// sync/atomic shims in a single goroutine: Lock -> lock_ (V keyword),
// RLock -> r_lock, TryLock -> try_lock, Once.Do -> do, WaitGroup.Add/Done/Wait,
// atomic.AddInt32 -> add_int32 (int32 -> rune), atomic.Int64 -> Int64 methods.
package main

import (
	"fmt"
	"sync"
	"sync/atomic"
)

// Guarded embeds sync.Mutex and promotes Lock/Unlock so call sites go through
// the shim exactly like promoted calls into a translated package.
type Guarded struct {
	sync.Mutex
	n int
}

func bump(g *Guarded, times int) int {
	for i := 0; i < times; i++ {
		g.Lock()
		g.n++
		g.Unlock()
	}
	return g.n
}

func main() {
	// Mutex critical section (no goroutines): lock_/unlock/try_lock.
	var mu sync.Mutex
	mu.Lock()
	mu.Unlock()
	if mu.TryLock() {
		fmt.Println("try_lock acquired")
		mu.Unlock()
	}

	// Promoted Lock/Unlock through an embedded Mutex.
	g := &Guarded{}
	fmt.Println("guarded:", bump(g, 3))

	// RWMutex read and write paths: r_lock/r_unlock/lock_/unlock.
	var rw sync.RWMutex
	rw.Lock()
	rw.Unlock()
	rw.RLock()
	fmt.Println("rlock section")
	rw.RUnlock()

	// Once runs its closure exactly once even when Do is called repeatedly.
	var once sync.Once
	for i := 0; i < 3; i++ {
		once.Do(func() { fmt.Println("once") })
	}

	// WaitGroup add/done/wait without goroutines.
	var wg sync.WaitGroup
	wg.Add(2)
	wg.Done()
	wg.Done()
	wg.Wait()
	fmt.Println("wg drained")

	// sync/atomic function forms on int32 (V rune) via address-taken locals.
	x := int32(1)
	atomic.AddInt32(&x, 41)
	atomic.StoreInt32(&x, 7)
	fmt.Println(atomic.LoadInt32(&x), atomic.AddInt32(&x, 1))

	// sync/atomic typed form on int64.
	var a atomic.Int64
	a.Store(100)
	fmt.Println(a.Add(23), a.Load())

	// sync/atomic typed form on uint32 with compare-and-swap.
	var u atomic.Uint32
	u.Store(5)
	fmt.Println(u.CompareAndSwap(5, 9), u.Load(), u.CompareAndSwap(5, 1), u.Load())

	// sync/atomic bool.
	var b atomic.Bool
	fmt.Println(b.Load())
	b.Store(true)
	fmt.Println(b.Load())

	fmt.Println("done")
}
