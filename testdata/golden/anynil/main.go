// any, nil interface values and interface-to-interface conversions.
package main

import "fmt"

type Named interface {
	Name() string
}

type Shape interface {
	Named
	Area() int
}

type Sq struct{ s int }

func (q *Sq) Area() int    { return q.s * q.s }
func (q *Sq) Name() string { return "sq" }
func (q *Sq) Grow(by int)  { q.s += by }

type Box struct {
	shape Shape
	tag   any
}

func find(xs []Shape, name string) Shape {
	for _, x := range xs {
		if x.Name() == name {
			return x
		}
	}
	return nil
}

func describe(v any) string {
	switch x := v.(type) {
	case nil:
		return "nil"
	case int:
		return fmt.Sprintf("int %d", x)
	case string:
		return "string " + x
	case Shape:
		return "shape " + x.Name()
	case []any:
		return fmt.Sprintf("list of %d", len(x))
	}
	return "other"
}

func main() {
	var s Shape
	fmt.Println(s == nil)
	sq := &Sq{3}
	s = sq
	fmt.Println(s != nil, s.Area())
	sq.Grow(1)
	fmt.Println(s.Area())
	var n Named = s
	fmt.Println(n.Name())

	var b Box
	fmt.Println(b.shape == nil, b.tag == nil)
	b.tag = 42
	fmt.Println(describe(b.tag), describe(nil), describe("hi"), describe(s), describe([]any{1, "a"}))

	found := find([]Shape{s}, "sq")
	missing := find([]Shape{s}, "x")
	fmt.Println(found != nil, missing == nil)
	var n2 Named = missing // a nil Shape converts to a nil Named
	fmt.Println(n2 == nil)

	m := map[string]any{"a": 1, "b": "two"}
	if v, ok := m["a"].(int); ok {
		fmt.Println("a is", v)
	}
	if _, ok := m["b"].(int); !ok {
		fmt.Println("b is not int")
	}
	fmt.Println(m["zz"] == nil)
	vals := []any{1, "x", nil, 2.5, true}
	cnt := 0
	for _, v := range vals {
		if v != nil {
			cnt++
		}
	}
	fmt.Println(cnt)
	var shapes []Shape
	shapes = append(shapes, nil, s)
	fmt.Println(len(shapes), shapes[0] == nil, shapes[1] == nil)
}
