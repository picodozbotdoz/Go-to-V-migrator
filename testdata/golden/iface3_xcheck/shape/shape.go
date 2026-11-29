// Package shape defines interfaces and implementers used cross-package.
package shape

// Shape is implemented by value receiver types and pointer receiver types.
type Shape interface {
	Area() float64
	Name() string
}

// Mover is implemented only by pointer receiver types.
type Mover interface {
	Move(dx int)
	Pos() int
}

type Rect struct {
	W, H float64
}

func (r Rect) Area() float64 { return r.W * r.H }

func (r Rect) Name() string { return "rect" }

type Dot struct {
	R int
	X int
}

func (d *Dot) Area() float64 { return float64(d.R * d.R) }

func (d *Dot) Name() string { return "dot" }

func (d *Dot) Move(dx int) { d.X += dx }

func (d *Dot) Pos() int { return d.X }

// NewDot returns a fresh dot.
func NewDot(r int) *Dot { return &Dot{R: r} }
