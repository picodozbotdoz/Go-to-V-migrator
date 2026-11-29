// Package registry stores shapes by name.
package registry

import (
	"errors"
	"sort"

	"github.com/picodozbotdoz/go-to-v-migrator/testdata/golden/pkgs/geo"
)

var ErrMissing = errors.New("missing shape")

type Registry struct {
	items map[string]geo.Shape
}

func New() *Registry { return &Registry{items: map[string]geo.Shape{}} }

func (r *Registry) Add(name string, s geo.Shape) { r.items[name] = s }

func (r *Registry) Get(name string) (geo.Shape, error) {
	s, ok := r.items[name]
	if !ok {
		return nil, ErrMissing
	}
	return s, nil
}

func (r *Registry) Names() []string {
	var out []string
	for k := range r.items {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// Total sums the area of shapes of kind k (all kinds when k is 0).
func (r *Registry) Total(k geo.Kind) float64 {
	t := 0.0
	for _, s := range r.items {
		if k == 0 || s.Kind() == k {
			t += s.Area()
		}
	}
	return t
}
