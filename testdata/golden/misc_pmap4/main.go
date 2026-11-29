// Named map types (PMaps) under methods, packages and generics: value- and
// pointer-receiver methods on named pointer/struct-keyed maps, the same
// across a package boundary, generic types instantiated with PMap fields,
// and generic functions over primitive-keyed maps.
//
// Generic FUNCTIONS taking map[K]V with pointer/interface K are not
// exercised: V instantiates them as plain maps and a &go2v.PMap argument
// does not unify with map[K]V (reported limitation).
package main

import (
	"fmt"

	"github.com/picodozbotdoz/go-to-v-migrator/testdata/golden/misc_pmap4/store"
)

type Node struct{ v int }

// named pointer-keyed map type with methods in the same package
type Index map[*Node]int

func (ix Index) Get(n *Node) (int, bool) {
	v, ok := ix[n]
	return v, ok
}

func (ix *Index) Set(n *Node, v int) { (*ix)[n] = v }

// Total ranges the map; the sum is order-independent.
func (ix Index) Total() int {
	s := 0
	for _, v := range ix {
		s += v
	}
	return s
}

// named struct-keyed map type with a value-receiver method
type Density map[Node]int

func (d Density) At(n Node) (int, bool) {
	v, ok := d[n]
	return v, ok
}

// generic type holding a PMap field, instantiated with several value types
type Cache[T any] struct {
	byID map[*Node]T
}

// generic function over a primitive-keyed map: works because V
// instantiates map[K]U to map[string]int / map[int]string at the call.
// Mutating generic functions (m[k] = v) are not exercised: the call site
// needs `f(mut m, ...)` and go2v does not emit the mut prefix for
// generic-instantiated params yet (reported). Reads inside generic bodies
// are avoided too: go2v's zero for a type-param map read is
// `U(go2v.Nil{})`, which V rejects for concrete U (reported; the correct V
// idiom is `U{}`).
func count[K comparable, V any](m map[K]V) int { return len(m) }

// byName inserts into a map[any]int via an any-typed key.
func byName(m map[any]int, k any, v int) { m[k] = v }

func main() {
	a, b, c := &Node{1}, &Node{2}, &Node{3}

	ix := Index{a: 10}
	ix.Set(b, 20)
	if v, ok := ix.Get(a); ok {
		fmt.Println("get", v, ok)
	}
	if _, ok := ix.Get(c); !ok {
		fmt.Println("missing c")
	}
	fmt.Println("total", ix.Total())

	// struct-keyed named map: equal keys collapse, content method reads
	d := Density{Node{v: 1}: 5}
	d[Node{v: 2}] = 6
	d[Node{v: 1}] = 55 // overwrite
	if v, ok := d.At(Node{v: 1}); ok {
		fmt.Println("density", v, ok)
	}
	if _, ok := d.At(Node{v: 9}); !ok {
		fmt.Println("density missing 9")
	}
	fmt.Println(len(d))

	// cross-package named map types
	sk := store.Stock{}
	a1 := &store.Item{SKU: "bolt", Qty: 3}
	a2 := &store.Item{SKU: "nut", Qty: 4}
	sk.Add(a1, 10)
	sk.Add(a2, 20)
	if v, ok := sk.Count(a1); ok {
		fmt.Println("stock", v, ok)
	}
	fmt.Println(sk.Names(), len(sk))

	pr := store.Prices{}
	it := store.Item{SKU: "bolt", Qty: 3}
	pr.Set(it, 15)
	pr.Set(store.Item{SKU: "nut", Qty: 4}, 25)
	pr.Set(store.Item{SKU: "bolt", Qty: 3}, 16) // equal value overwrites
	if v, ok := pr.PriceOf(store.Item{SKU: "bolt", Qty: 3}); ok {
		fmt.Println("price", v, ok)
	}
	fmt.Println(pr.Total(), len(pr))

	// generic type with PMap fields of different value types
	cs := Cache[string]{byID: map[*Node]string{}}
	cs.byID[a] = "alpha"
	ci := Cache[int]{byID: map[*Node]int{}}
	ci.byID[b] = 7
	fmt.Println("cache", cs.byID[a], ci.byID[b])

	// generic function over primitive-keyed maps
	words := map[string]int{"a": 1, "b": 2}
	words["c"] = 3
	words["b"] = 22
	fmt.Println("generic", words["b"], words["c"], count(words))
	nums := map[int]string{3: "three"}
	nums[4] = "four"
	fmt.Println("generic", nums[3], nums[4], count(nums))

	// any-typed keys inserted through a helper still hit direct lookups
	anys := map[any]int{}
	byName(anys, "w", 1)
	anys[Node{v: 4}] = 9
	fmt.Println(anys["w"], anys[Node{v: 4}], len(anys))
}
