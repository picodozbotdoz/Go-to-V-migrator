// Package shape defines cross-package interface implementers whose pointer
// forms convert into interfaces from other packages.
package shape

type Shape interface{ Sum() int }

type Mover interface {
	Move(dx, dy int)
}

type Pt struct{ X, Y int }

func (p *Pt) Sum() int        { return p.X + p.Y }
func (p *Pt) Move(dx, dy int) { p.X += dx; p.Y += dy }

// NewPt returns a fresh point.
func NewPt(x, y int) *Pt { return &Pt{X: x, Y: y} }
