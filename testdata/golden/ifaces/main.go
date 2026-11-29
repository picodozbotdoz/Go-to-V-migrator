package main

import (
	"fmt"
	"math"
)

type Shape interface {
	Area() float64
	Name() string
}

type Circle struct{ R float64 }
type Square struct{ S float64 }

func (c Circle) Area() float64  { return math.Pi * c.R * c.R }
func (c Circle) Name() string   { return "circle" }
func (s *Square) Area() float64 { return s.S * s.S }
func (s *Square) Name() string  { return "square" }

type Animal interface {
	Sound() string
}

type Dog struct{}

func (Dog) Sound() string { return "woof" }

func describe(s Shape) string {
	switch v := s.(type) {
	case Circle:
		return fmt.Sprintf("circle r=%.1f", v.R)
	case *Square:
		return fmt.Sprintf("square s=%.1f", v.S)
	default:
		return "unknown"
	}
}

func total(shapes []Shape) float64 {
	t := 0.0
	for _, s := range shapes {
		t += s.Area()
	}
	return t
}

type Base struct{ ID int }

func (b Base) Describe() string { return fmt.Sprintf("id=%d", b.ID) }

type User struct {
	Base
	Name string
}

func main() {
	shapes := []Shape{Circle{1}, &Square{2}}
	for _, s := range shapes {
		fmt.Printf("%s %.3f\n", s.Name(), s.Area())
		fmt.Println(describe(s))
	}
	fmt.Printf("%.3f\n", total(shapes))
	var a Animal = Dog{}
	fmt.Println(a.Sound())
	if c, ok := shapes[0].(Circle); ok {
		fmt.Println("is circle", c.R)
	}
	_, isSq := shapes[0].(*Square)
	fmt.Println(isSq)
	u := User{Base{7}, "ann"}
	fmt.Println(u.ID, u.Name, u.Describe())
}
