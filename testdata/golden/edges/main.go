package main

import (
	"fmt"
	"strings"
)

var registry = map[string]int{}
var order []string
var total int

func init() {
	registry["a"] = 1
	order = append(order, "init1")
}

func init() {
	order = append(order, "init2")
}

type Op func(int, int) int

type Item struct {
	Name  string
	Price float64
	Tags  map[string]bool
}

type Stack struct {
	items []int
}

func (s *Stack) Push(v int) { s.items = append(s.items, v) }

func (s *Stack) Pop() (int, bool) {
	if len(s.items) == 0 {
		return 0, false
	}
	v := s.items[len(s.items)-1]
	s.items = s.items[:len(s.items)-1]
	return v, true
}

func makeCounter() (func() int, func()) {
	count := 0
	inc := func() int {
		count++
		return count
	}
	reset := func() { count = 0 }
	return inc, reset
}

func process(xs []int) (evens, odds int) {
	for _, x := range xs {
		switch {
		case x < 0:
			continue
		case x%2 == 0:
			evens++
		default:
			odds++
		}
		if x > 100 {
			break
		}
	}
	return
}

func firstNeg(xs []int) int {
	idx := -1
	for i, x := range xs {
		switch {
		case x < 0:
			idx = i
		}
		if idx >= 0 {
			break
		}
	}
	return idx
}

func shadow(x int) int {
	if x > 0 {
		x := x * 10
		x++
		return x
	}
	return x
}

func apply(ops map[string]Op, a, b int) []string {
	var out []string
	for _, name := range []string{"add", "mul", "sub"} {
		if op, ok := ops[name]; ok {
			out = append(out, fmt.Sprintf("%s=%d", name, op(a, b)))
		}
	}
	return out
}

func main() {
	fmt.Println(registry, order)
	total += 5
	total *= 2
	fmt.Println(total)
	inc, reset := makeCounter()
	inc()
	inc()
	fmt.Println(inc())
	reset()
	fmt.Println(inc())
	s := &Stack{}
	for i := 0; i < 4; i++ {
		s.Push(i * i)
	}
	for {
		v, ok := s.Pop()
		if !ok {
			break
		}
		fmt.Print(v, " ")
	}
	fmt.Println()
	e, o := process([]int{1, 2, -3, 4, 5, 200, 7})
	fmt.Println(e, o, firstNeg([]int{3, 4, -1, -2}))
	fmt.Println(shadow(3), shadow(-3))
	ops := map[string]Op{
		"add": func(a, b int) int { return a + b },
		"mul": func(a, b int) int { return a * b },
	}
	fmt.Println(apply(ops, 6, 7))
	items := []*Item{{Name: "pen", Price: 1.5}, {Name: "book", Price: 12}}
	for _, it := range items {
		it.Price *= 2
		it.Tags = map[string]bool{"sale": it.Price > 5}
	}
	fmt.Println(items[0].Price, items[1].Price, items[1].Tags["sale"], *items[0])
	byName := map[string]Item{}
	for _, it := range items {
		byName[it.Name] = *it
	}
	fmt.Println(len(byName), byName["book"].Name)
	push := s.Push
	push(42)
	fmt.Println(s.items)
	words := strings.Fields("b a c")
	fmt.Printf("%T %T %T %v\n", words, s, total, len(words) > 2)
	a := [3]string{"x", "y", "z"}
	b := a
	b[0] = "changed"
	fmt.Println(a, b, a == [3]string{"x", "y", "z"})
	type local struct{ n int }
	l := local{3}
	fmt.Println(l.n, len(Stack{}.items) == 0)
	matrix := [2][2]int{{1, 2}, {3, 4}}
	fmt.Println(matrix[1][0], len(matrix))
	var sb strings.Builder
	fmt.Fprintf(&sb, "%d-%d", 1, 2)
	fmt.Println(sb.String())
}
