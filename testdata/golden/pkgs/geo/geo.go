// Package geo defines shapes used across packages.
package geo

import "fmt"

// Unit is the length unit used in descriptions.
const Unit = "cm"

// Kind classifies shapes.
type Kind int

const (
	KindRect Kind = iota + 1
	KindCircle
)

func (k Kind) String() string {
	switch k {
	case KindRect:
		return "rect"
	case KindCircle:
		return "circle"
	}
	return "unknown"
}

// Shape is implemented by all shapes.
type Shape interface {
	Area() float64
	Kind() Kind
}

type Rect struct {
	W, H float64
}

func (r Rect) Area() float64 { return r.W * r.H }
func (r Rect) Kind() Kind     { return KindRect }

type Circle struct {
	R     float64
	scale int
}

func NewCircle(r float64) *Circle { return &Circle{R: r, scale: 1} }

func (c *Circle) Area() float64 { return 3 * c.R * c.R * float64(c.scale) }
func (c *Circle) Kind() Kind     { return KindCircle }

// Scale doubles the circle's area factor.
func (c *Circle) Scale() { c.scale *= 2 }

var created int

// Describe formats a shape.
func Describe(s Shape) string {
	created++
	if s == nil {
		return "nothing"
	}
	return fmt.Sprintf("%s of %.1f %s2", s.Kind(), s.Area(), Unit)
}

// Described reports how many shapes were described.
func Described() int { return created }
