package main

import "fmt"

type Element[T any] struct {
	next, prev *Element[T]
	list       *List[T]
	Value      T
}

func (e *Element[T]) Next() *Element[T] {
	if p := e.next; e.list != nil && p != &e.list.root {
		return p
	}
	return nil
}

type List[T any] struct {
	root Element[T]
	len  int
}

func (l *List[T]) Init() *List[T] {
	l.root.next = &l.root
	l.root.prev = &l.root
	l.len = 0
	return l
}

func New[T any]() *List[T] { return new(List[T]).Init() }

func (l *List[T]) Front() *Element[T] {
	if l.len == 0 {
		return nil
	}
	return l.root.next
}

func (l *List[T]) insert(e, at *Element[T]) *Element[T] {
	e.prev = at
	e.next = at.next
	e.prev.next = e
	e.next.prev = e
	e.list = l
	l.len++
	return e
}

func (l *List[T]) PushBack(v T) *Element[T] {
	return l.insert(&Element[T]{Value: v}, l.root.prev)
}

type ints struct {
	next, prev *ints
	v          int
}

func link(e, at *ints) {
	e.prev = at
	e.next = at.next
	e.prev.next = e
}

func main() {
	l := New[string]()
	l.PushBack("a")
	l.PushBack("b")
	for e := l.Front(); e != nil; e = e.Next() {
		fmt.Println(e.Value)
	}
	r := &ints{v: 1}
	r.next = r
	x := &ints{v: 2}
	link(x, r)
	fmt.Println(r.next.v, x.prev.v)
}
