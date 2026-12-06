package main

import "fmt"

// bbolt's Bucket: nodes is made only for writable transactions, and its
// nil-ness (not its length) is what node() asserts.
type node struct{ id int }

type bucket struct {
	nodes map[int]*node
	cache map[string]int
}

func newBucket(writable bool) *bucket {
	b := &bucket{}
	if writable {
		b.nodes = make(map[int]*node)
	}
	return b
}

func (b *bucket) node(id int) *node {
	if b.nodes == nil {
		panic("nodes map expected")
	}
	if n := b.nodes[id]; n != nil {
		return n
	}
	n := &node{id: id}
	b.nodes[id] = n
	return n
}

func (b *bucket) get(k string) int {
	if b.cache == nil { // lazy init keeps a V map
		b.cache = map[string]int{}
	}
	b.cache[k]++
	return b.cache[k]
}

func main() {
	w := newBucket(true)
	fmt.Println(w.nodes != nil, len(w.nodes), w.node(3).id, len(w.nodes))
	r := newBucket(false)
	fmt.Println(r.nodes == nil, len(r.nodes), r.get("a"), r.get("a"))
	if r.nodes == nil {
		fmt.Println("read-only bucket has no nodes")
	}
}
