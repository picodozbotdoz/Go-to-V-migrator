// PMap robustness: operations on nil maps, deterministic ranging, nested
// PMap values mutated in place (two and three levels), aliasing through
// assignment and function parameters, maps in struct fields.
package main

import (
	"fmt"
	"sort"
)

type Node struct{ v int }

type Registry struct {
	byID map[*Node]int
}

func (r *Registry) Add(n *Node, v int) { r.byID[n] += v }

func (r Registry) Len() int { return len(r.byID) }

func bump(m map[*Node]int, k *Node) { m[k] += 10 }

func main() {
	a, b, c := &Node{1}, &Node{2}, &Node{3}

	// nil map: reads, len, delete are no-ops in Go
	var nilM map[*Node]string
	fmt.Println(len(nilM))
	if v, ok := nilM[a]; !ok {
		fmt.Println("nil lookup ok=", ok, "zero=", v == "")
	}
	delete(nilM, a)
	fmt.Println(len(nilM))

	// ranging a pointer-keyed map: collect then sort
	pm := map[*Node]int{a: 1, b: 2, c: 3}
	var lines []string
	for k, v := range pm {
		lines = append(lines, fmt.Sprint(k.v, "=", v))
	}
	sort.Strings(lines)
	for _, l := range lines {
		fmt.Println(l)
	}

	// aliasing: assignment shares the same map
	pm2 := pm
	pm2[a] = 99
	fmt.Println(pm[a], pm2[a], len(pm))

	// mutation through a function parameter
	bump(pm, b)
	fmt.Println(pm[b])

	// delete an absent key, then a present one
	delete(pm, c)
	fmt.Println(pm[c], len(pm))
	delete(pm, c)
	fmt.Println(len(pm))

	// nested map values mutated in place through the outer read
	nested := map[*Node]map[string]int{}
	inner := map[string]int{"x": 1}
	nested[a] = inner
	nested[a]["z"] = 7
	nested[a]["z"] += 3
	inner["w"] = 8 // the stored inner aliases the local
	fmt.Println(nested[a]["z"], nested[a]["x"], nested[a]["w"], inner["z"])
	got := nested[a]
	got["q"] = 4
	fmt.Println(nested[a]["q"], got["q"], len(nested))

	// replace a whole inner map: outer entry points at the new map
	inner2 := map[string]int{"k": 1}
	nested[b] = inner2
	nested[b] = map[string]int{"k": 2}
	fmt.Println(nested[b]["k"], inner2["k"], len(nested))

	// three levels of nesting, store through all of them
	deep := map[*Node]map[*Node]map[string]int{}
	deep[a] = map[*Node]map[string]int{}
	deep[a][b] = map[string]int{"k": 1}
	deep[a][b]["k"] = 9
	fmt.Println(deep[a][b]["k"], len(deep), len(deep[a]))

	// map in a struct field: method mutation, compound ops
	r := &Registry{byID: map[*Node]int{}}
	r.byID[a] = 1
	r.byID[a]++
	r.Add(b, 5)
	fmt.Println(r.Len(), r.byID[a], r.byID[b])

	// map values are references: copying the struct shares the field
	r2 := *r
	r2.byID[a] = 100
	fmt.Println(r.byID[a], r2.byID[a], r.Len())
}
