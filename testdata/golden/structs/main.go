package main

import "fmt"

type Point struct {
	X, Y int
}

type Rect struct {
	Min, Max Point
	Label    string
}

func (p Point) Add(q Point) Point {
	return Point{p.X + q.X, p.Y + q.Y}
}

func (p *Point) Scale(k int) {
	p.X *= k
	p.Y *= k
}

func (r Rect) Area() int {
	return (r.Max.X - r.Min.X) * (r.Max.Y - r.Min.Y)
}

type Counter struct {
	name  string
	count int
	tags  []string
}

func NewCounter(name string) *Counter {
	return &Counter{name: name}
}

func (c *Counter) Inc() {
	c.count++
}

func (c *Counter) Tag(t string) *Counter {
	c.tags = append(c.tags, t)
	return c
}

func (c *Counter) Name() string { return c.name }

func main() {
	p := Point{1, 2}
	q := Point{X: 10, Y: 20}
	s := p.Add(q)
	fmt.Println(s, s.X, s.Y)
	s.Scale(3)
	fmt.Printf("%v %+v\n", s, s)
	r := Rect{Min: Point{0, 0}, Max: Point{4, 5}, Label: "box"}
	fmt.Println(r.Area(), r)
	c := NewCounter("hits")
	for i := 0; i < 5; i++ {
		c.Inc()
	}
	c.Tag("a").Tag("b")
	fmt.Println(c.Name(), c.count, c.tags, len(c.tags))
	pp := &p
	pp.X = 99
	fmt.Println(p.X, pp.Y, *pp)
	copyP := p
	copyP.Y = -1
	fmt.Println(p, copyP)
	var zero Point
	fmt.Println(zero)
	anon := struct {
		A int
		B string
	}{1, "x"}
	fmt.Println(anon.A, anon.B)
}
