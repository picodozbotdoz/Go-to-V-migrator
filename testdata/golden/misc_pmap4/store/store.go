// Package store keeps stock counts keyed by item pointers and prices keyed
// by item values, as named map types with methods.
package store

import "sort"

// Item is fully exported so other packages can key map[Item]... by content.
type Item struct {
	SKU string
	Qty int
}

// Stock maps item pointers to counts.
type Stock map[*Item]int

// Count reads through a value-receiver method on a named pointer-keyed map.
func (s Stock) Count(i *Item) (int, bool) {
	v, ok := s[i]
	return v, ok
}

// Add mutates through a pointer-receiver method.
func (s *Stock) Add(i *Item, n int) { (*s)[i] += n }

// Names returns sorted SKUs so ranging stays deterministic.
func (s Stock) Names() []string {
	var out []string
	for it := range s {
		out = append(out, it.SKU)
	}
	sort.Strings(out)
	return out
}

// Prices maps item values (compared by fields) to unit prices.
type Prices map[Item]int

// PriceOf reads by content-equal item values.
func (p Prices) PriceOf(i Item) (int, bool) {
	v, ok := p[i]
	return v, ok
}

func (p *Prices) Set(i Item, v int) { (*p)[i] = v }

// Total sums all prices (ranged without key use; order-free sum).
func (p Prices) Total() int {
	s := 0
	for _, v := range p {
		s += v
	}
	return s
}
