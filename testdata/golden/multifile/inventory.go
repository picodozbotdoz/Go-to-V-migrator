package main

import (
	"fmt"
	"sort"
	"strings"
)

type Inventory struct {
	items map[string]int
}

func NewInventory() *Inventory {
	return &Inventory{items: map[string]int{}}
}

func (inv *Inventory) Add(name string, n int) {
	inv.items[name] += n
}

func (inv *Inventory) Count(name string) int {
	return inv.items[name]
}

func (inv *Inventory) Total() int {
	t := 0
	for _, n := range inv.items {
		t += n
	}
	return t
}

func describe(inv *Inventory) string {
	var names []string
	for k := range inv.items {
		names = append(names, k)
	}
	sort.Strings(names)
	var parts []string
	for _, k := range names {
		parts = append(parts, fmt.Sprintf("%s=%d", k, inv.items[k]))
	}
	return strings.Join(parts, ", ")
}
