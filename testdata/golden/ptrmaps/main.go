// Maps keyed by pointers and interfaces, func types as interface values,
// defers that change named results, and type switches with shared arms.
package main

import (
	"errors"
	"fmt"
)

type Node interface{ ID() int }

type Leaf struct{ id int }

func (l *Leaf) ID() int { return l.id }

type Pair struct{ a, b int }

func (p Pair) ID() int { return p.a*10 + p.b }

type Visitor interface{ Visit(n Node) bool }

type VisitFunc func(n Node) bool

func (f VisitFunc) Visit(n Node) bool { return f(n) }

func walk(v Visitor, ns []Node) int {
	seen := 0
	for _, n := range ns {
		if !v.Visit(n) {
			break
		}
		seen++
	}
	return seen
}

func safeDiv(a, b int) (q int, err error) {
	defer func() {
		if err != nil {
			err = errors.New("safeDiv: " + err.Error())
		} else {
			q *= 10
		}
	}()
	if b == 0 {
		return 0, errors.New("divide by zero")
	}
	return a / b, nil
}

func kind(v any) string {
	switch x := v.(type) {
	case *Leaf, Pair:
		return fmt.Sprintf("node %T", x)
	case int, int64:
		return "integer"
	case error:
		return "error " + x.Error()
	case nil:
		return "nil"
	}
	return "other"
}

func Max[T int | float64 | string](xs ...T) T {
	m := xs[0]
	for _, x := range xs[1:] {
		if x > m {
			m = x
		}
	}
	return m
}

func main() {
	a, b := &Leaf{1}, &Leaf{2}
	byPtr := map[*Leaf]string{a: "a"}
	byPtr[b] = "b"
	byPtr[a] += "!"
	fmt.Println(len(byPtr), byPtr[a], byPtr[b], byPtr[&Leaf{1}] == "")
	delete(byPtr, b)
	_, ok := byPtr[b]
	fmt.Println(len(byPtr), ok)

	counts := map[Node]int{}
	nodes := []Node{a, b, a, Pair{1, 2}, a}
	for _, n := range nodes {
		counts[n]++
	}
	total := 0
	for n, c := range counts {
		total += n.ID() * c
	}
	fmt.Println(len(counts), counts[a], counts[b], total)

	limit := 3
	seen := walk(VisitFunc(func(n Node) bool { return n.ID() < limit }), nodes)
	fmt.Println("visited", seen)

	q, err := safeDiv(7, 2)
	fmt.Println(q, err)
	q, err = safeDiv(1, 0)
	fmt.Println(q, err)

	fmt.Println(kind(a), kind(Pair{}), kind(3), kind(int64(4)), kind(errors.New("x")), kind(nil), kind("s"))
	fmt.Println(Max(3, 9, 2), Max("b", "c", "a"), Max(1.5, -2.0))
}
