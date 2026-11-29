package main

import "fmt"

type Node struct {
	Val  int
	Next *Node
}

type List struct {
	head *Node
	size int
}

func (l *List) Push(v int) {
	l.head = &Node{Val: v, Next: l.head}
	l.size++
}

func (l *List) Sum() int {
	s := 0
	for n := l.head; n != nil; n = n.Next {
		s += n.Val
	}
	return s
}

func incr(p *int) {
	*p = *p + 1
}

type Tree struct {
	Left, Right *Tree
	Val         int
}

func (t *Tree) Insert(v int) *Tree {
	if t == nil {
		return &Tree{Val: v}
	}
	if v < t.Val {
		t.Left = t.Left.Insert(v)
	} else {
		t.Right = t.Right.Insert(v)
	}
	return t
}

func (t *Tree) Walk(visit func(int)) {
	if t == nil {
		return
	}
	t.Left.Walk(visit)
	visit(t.Val)
	t.Right.Walk(visit)
}

func main() {
	l := &List{}
	for i := 1; i <= 4; i++ {
		l.Push(i)
	}
	fmt.Println(l.Sum(), l.size, l.head.Val)
	x := 5
	incr(&x)
	incr(&x)
	fmt.Println(x)
	var root *Tree
	for _, v := range []int{5, 3, 8, 1, 4} {
		root = root.Insert(v)
	}
	root.Walk(func(v int) { fmt.Print(v, " ") })
	fmt.Println()
	var np *Node
	fmt.Println(np == nil)
	pn := new(Node)
	pn.Val = 3
	fmt.Println(pn.Val, pn.Next == nil)
}
