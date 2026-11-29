package main

import (
	"fmt"
	"sort"
	"sync"
	"sync/atomic"
)

type registry struct {
	mu    sync.RWMutex
	items map[string]int
	hits  atomic.Int64
}

func newRegistry() *registry {
	return &registry{items: make(map[string]int)}
}

func (r *registry) Set(k string, v int) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.items[k] = v
}

func (r *registry) Get(k string) (int, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	r.hits.Add(1)
	v, ok := r.items[k]
	return v, ok
}

type counter struct {
	sync.Mutex
	n int
}

func (c *counter) inc() {
	c.Lock()
	c.n++
	c.Unlock()
}

type lazy struct {
	once sync.Once
	val  string
}

func (l *lazy) get() string {
	l.once.Do(func() {
		l.val = "computed"
		fmt.Println("computing once")
	})
	return l.val
}

func main() {
	r := newRegistry()
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r.Set(fmt.Sprintf("k%d", i), i*i)
		}()
	}
	wg.Wait()
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r.Get(fmt.Sprintf("k%d", i))
		}(i)
	}
	wg.Wait()
	v, ok := r.Get("k7")
	fmt.Println(v, ok, len(r.items), r.hits.Load())

	c := &counter{}
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.inc()
		}()
	}
	wg.Wait()
	fmt.Println("counter", c.n)

	l := &lazy{}
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			l.get()
		}()
	}
	wg.Wait()
	fmt.Println(l.get())

	ov := sync.OnceValue(func() int {
		fmt.Println("value once")
		return 42
	})
	fmt.Println(ov(), ov())

	var flag atomic.Bool
	var total atomic.Int32
	var u atomic.Uint64
	for i := 1; i <= 10; i++ {
		wg.Add(1)
		go func(n int32) {
			defer wg.Done()
			total.Add(n)
			u.Add(1)
			flag.Store(true)
		}(int32(i))
	}
	wg.Wait()
	fmt.Println(total.Load(), u.Load(), flag.Load(), total.CompareAndSwap(55, 0), total.Load())

	var m sync.Map
	m.Store("a", 1)
	m.Store("b", 2)
	actual, loaded := m.LoadOrStore("a", 9)
	fmt.Println(actual, loaded)
	var keys []string
	m.Range(func(k, v any) bool {
		keys = append(keys, fmt.Sprint(k, "=", v))
		return true
	})
	sort.Strings(keys)
	fmt.Println(keys)

	// results gathered from goroutines through a mutex-guarded slice
	var mu sync.Mutex
	var results []int
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			mu.Lock()
			results = append(results, i*10)
			mu.Unlock()
		}()
	}
	wg.Wait()
	sort.Ints(results)
	fmt.Println(results)

	// producer/consumer pipeline with a done channel
	jobs := make(chan int, 10)
	res := make(chan int, 10)
	for w := 0; w < 3; w++ {
		go func() {
			for j := range jobs {
				res <- j * 2
			}
		}()
	}
	for j := 1; j <= 9; j++ {
		jobs <- j
	}
	close(jobs)
	sum := 0
	for k := 0; k < 9; k++ {
		sum += <-res
	}
	fmt.Println("pipeline", sum)
}
