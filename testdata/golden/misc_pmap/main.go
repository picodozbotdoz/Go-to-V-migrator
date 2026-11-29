// Maps keyed by structs, pointers and interfaces (go2v.PMap): equal struct
// keys collapse, pointer keys are identity, nil keys, delete, comma-ok,
// ranging with sorted output, nested maps aliasing, in-place field mutation.
package main

import (
	"fmt"
	"sort"
)

type Point struct{ x, y int }

type Node struct{ v int }

type Shape interface{ Area() int }

type Sq struct{ side int }

func (s Sq) Area() int { return s.side * s.side }

type Circle struct{ r int }

func (c *Circle) Area() int { return 3 * c.r * c.r }

func main() {
	// struct keys: equal structs are the same key
	pts := map[Point]string{}
	pts[Point{1, 2}] = "one-two"
	pts[Point{3, 4}] = "three-four"
	pts[Point{1, 2}] = "ONE-TWO" // overwrite
	v, ok := pts[Point{1, 2}]
	fmt.Println(v, ok, pts[Point{3, 4}], len(pts))
	w, ok2 := pts[Point{9, 9}]
	fmt.Println(w, ok2)
	pts[Point{}] = "zero"
	fmt.Println(pts[Point{}], pts[Point{3, 4}])

	// delete a struct key
	delete(pts, Point{3, 4})
	_, ok3 := pts[Point{3, 4}]
	fmt.Println(ok3, len(pts))

	// ranging: collect then sort so output is deterministic
	var xs []string
	for p, s := range pts {
		xs = append(xs, fmt.Sprint(p.x, p.y, "=", s))
	}
	sort.Strings(xs)
	for _, s := range xs {
		fmt.Println(s)
	}

	// pointer keys with delete and nil key lookups
	aNode, bNode := &Node{1}, &Node{2}
	nodes := map[*Node]string{}
	nodes[aNode] = "a"
	nodes[nil] = "null"
	fmt.Println(nodes[aNode], nodes[nil], len(nodes))
	if _, hit := nodes[bNode]; !hit {
		fmt.Println("b missing")
	}
	delete(nodes, aNode)
	if _, hit := nodes[aNode]; !hit {
		fmt.Println("a deleted")
	}
	fmt.Println(nodes[nil], len(nodes))
	delete(nodes, nil)
	fmt.Println(len(nodes))

	// nil map of pointer keys: reads are fine, writes need a real map
	var nilNodes map[*Node]int
	if n, got := nilNodes[aNode]; !got {
		fmt.Println("nilmap", n, got, len(nilNodes))
	}
	nilNodes = map[*Node]int{}
	nilNodes[aNode] = 3
	fmt.Println(nilNodes[aNode], len(nilNodes))

	// interface keys: struct values keyed by field contents
	shapes := map[Shape]string{}
	shapes[Sq{side: 2}] = "sq2"
	shapes[Sq{side: 3}] = "sq3"
	shapes[Sq{side: 2}] = "SQ2"
	fmt.Println(shapes[Sq{side: 2}], shapes[Sq{side: 3}], len(shapes))

	// pointer-holding interface keys are distinct by identity
	shapes[&Circle{r: 1}] = "c1a"
	shapes[&Circle{r: 1}] = "c1b"
	fmt.Println(len(shapes))

	// nil interface key
	var nilShape Shape
	shapes[nilShape] = "nothing"
	sh, gotSh := shapes[nilShape]
	fmt.Println(sh, gotSh, len(shapes))
	delete(shapes, nilShape)
	fmt.Println(len(shapes))

	// comma-ok on interface keys
	if s, hit := shapes[Sq{side: 3}]; hit {
		fmt.Println("hit", s, Sq{side: 3}.Area())
	}

	// nested maps: inner maps alias like Go references
	mm := map[string]map[string]int{}
	inner := map[string]int{"x": 1}
	mm["a"] = inner
	gotIn := mm["a"]
	gotIn["y"] = 2
	fmt.Println(mm["a"]["x"], inner["y"], gotIn["y"])
	if _, missing := mm["zz"]; !missing {
		fmt.Println("zz missing")
	}

	// pointer-keyed map of struct values, mutated in place
	held := map[*Node]*Point{}
	held[aNode] = &Point{5, 6}
	held[aNode].x = 7
	fmt.Println(held[aNode].x, held[aNode].y)
}
