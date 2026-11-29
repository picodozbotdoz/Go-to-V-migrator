package main

import (
	"fmt"
	"sync"
)

func main() {
	var m sync.Map

	// Store + Load round-trip on string keys
	m.Store("name", "go2v")
	m.Store("count", 7)
	if v, ok := m.Load("name"); ok {
		fmt.Println("name:", v.(string))
	}
	if v, ok := m.Load("count"); ok {
		fmt.Println("count:", v.(int))
	}
	if _, ok := m.Load("missing"); !ok {
		fmt.Println("missing: absent")
	}

	// Delete, then LoadAndDelete comma-ok, then a second LoadAndDelete
	m.Delete("name")
	if _, ok := m.Load("name"); !ok {
		fmt.Println("name deleted")
	}
	if v, loaded := m.LoadAndDelete("count"); loaded {
		fmt.Println("land:", v.(int))
	}
	if _, ok := m.Load("count"); !ok {
		fmt.Println("count gone")
	}
	if _, loaded := m.LoadAndDelete("count"); !loaded {
		fmt.Println("land again: false")
	}

	// LoadOrStore stores the first time and reports the existing value after
	actual, loaded := m.LoadOrStore("k", 1)
	fmt.Println("los first loaded:", loaded, "actual:", actual.(int))
	actual2, loaded2 := m.LoadOrStore("k", 2)
	fmt.Println("los second loaded:", loaded2, "actual:", actual2.(int))

	// int keys do not collide with equal-looking strings
	m.Store(10, "ten")
	if v, ok := m.Load(10); ok {
		fmt.Println("int key:", v.(string))
	}
	if _, ok := m.Load("10"); !ok {
		fmt.Println("string 10 absent")
	}

	// Range: aggregates only, because Go does not specify visit order
	m.Store("r1", 1)
	m.Store("r2", 2)
	m.Store("r3", 3)
	strKeys := 0
	sumVals := 0
	m.Range(func(key, value any) bool {
		if _, ok := key.(string); ok {
			strKeys++
		}
		if iv, ok := value.(int); ok {
			sumVals += iv
		}
		return true
	})
	fmt.Println("range str keys", strKeys, "int vals", sumVals)

	// Range stops when the callback returns false
	visits := 0
	m.Range(func(key, value any) bool {
		visits++
		return false
	})
	fmt.Println("range stops at", visits)

	// concurrent Store/Load of disjoint keys behind a WaitGroup barrier;
	// every goroutine reads back exactly its own value, so the sum is fixed
	var sm sync.Map
	var wg sync.WaitGroup
	acks := make(chan int, 4)
	for i := 1; i <= 4; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			sm.Store(id, id*10)
			if v, ok := sm.Load(id); ok {
				acks <- v.(int)
			} else {
				acks <- -1
			}
		}(i)
	}
	wg.Wait()
	close(acks)
	seen := 0
	sum := 0
	okAll := true
	for a := range acks {
		seen++
		sum += a
		if a < 0 {
			okAll = false
		}
	}
	fmt.Println("concurrent seen", seen, "sum", sum, "all ok:", okAll)
}
