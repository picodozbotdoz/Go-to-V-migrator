package main

import "fmt"

// Probes for fmt verbs on values whose dynamic type is only known at run
// time: values stored in `any` variables, returned from functions, nested
// inside composites, and reached through non-empty interfaces.
//
// Named types whose underlying type is basic (V aliases them) are absent on
// purpose: V cannot tell the alias from the underlying type inside an
// interface, so golden programs only mix V-distinct types.

type Point struct {
	X int
	Y int
}

func (p Point) String() string { return fmt.Sprintf("Point(%d,%d)", p.X, p.Y) }

type Tag struct {
	N string
}

func (t Tag) String() string { return "#" + t.N }

type Stringer interface{ String() string }

// pick returns a differently-typed value for each k, so the dynamic type of
// the result is decided at run time.
func pick(k int) any {
	switch k {
	case 0:
		return 42
	case 1:
		return "hello"
	case 2:
		return true
	case 3:
		return 3.25
	case 4:
		return int64(-7)
	case 5:
		return 'z'
	case 6:
		return byte(9)
	case 7:
		return float32(1.5)
	case 8:
		return []byte("hi")
	case 9:
		return uint64(3000000000)
	case 10:
		return int8(-3)
	case 11:
		return []int{1, 2, 3}
	case 12:
		return []string{"x", "y"}
	case 13:
		return map[string]int{"a": 1, "b": 2}
	case 14:
		return Point{X: 1, Y: 2}
	case 15:
		return uint16(60)
	case 16:
		return int16(300)
	case 17:
		return uint32(70)
	case 18:
		return Tag{N: "go"}
	}
	return nil
}

func show(x any) string { return fmt.Sprintf("<%v>", x) }

type Box struct {
	Tag string
	V   any
}

func main() {
	for k := 0; k < 19; k++ {
		v := pick(k)
		fmt.Println(k, v)
		fmt.Printf("v=%v s=%s T=%T\n", v, v, v)
	}

	// a nil any
	var z any
	fmt.Println(z)
	fmt.Printf("%v|%T|%s\n", z, z, z)

	// any holding a Stringer, reached via %v/%s
	var s any = Point{X: 4, Y: 9}
	fmt.Println(s)
	fmt.Printf("%s\n", s)

	// Stringer invoked through a non-empty interface value
	var st Stringer = Tag{N: "go"}
	fmt.Println(st)
	fmt.Printf("%v %s %T\n", st, st, st)

	// any passed through a function parameter
	fmt.Println(show(pick(11)))
	fmt.Println(show(pick(1)))

	// nested any inside a struct
	fmt.Println(Box{Tag: "t", V: 2.5})
	fmt.Printf("%+v\n", Box{Tag: "t", V: "inner"})
	fmt.Println(Box{Tag: "p", V: Point{X: 7, Y: 8}})

	// nested any inside a slice / map (nil element included)
	fmt.Println([]any{1, "two", 3.5, true})
	fmt.Println([]any{1, nil, "n"})
	m := map[string]any{"n": 1, "s": "x", "f": 2.5, "sl": []int{9, 8}}
	fmt.Println(m)

	// any holding an any
	var deep any = any(6.75)
	fmt.Println(deep)

	// verbs other than v/s on run-time integers
	var ni any = uint8(200)
	fmt.Printf("%d %c %x %o %b\n", ni, ni, ni, ni, ni)
	var sf any = "ab"
	fmt.Printf("%q %x\n", sf, sf)
}
