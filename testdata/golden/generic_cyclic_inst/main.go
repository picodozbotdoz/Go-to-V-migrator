// Generic struct whose field instantiates another generic type with the
// struct itself as type argument (go-ordered-map's Pair/list.Element).
package main

import "fmt"

type Element[T any] struct {
	next, prev *Element[T]
	list       *List[T]
	Value      T
}

type List[T any] struct {
	root Element[T]
	len  int
}

func NewList[T any]() *List[T] {
	l := &List[T]{}
	l.root.next = &l.root
	l.root.prev = &l.root
	return l
}

func (l *List[T]) PushBack(v T) *Element[T] {
	e := &Element[T]{Value: v, list: l}
	at := l.root.prev
	e.prev = at
	e.next = at.next
	at.next.prev = e
	at.next = e
	l.len++
	return e
}

func (e *Element[T]) Next() *Element[T] {
	if p := e.next; e.list != nil && p != &e.list.root {
		return p
	}
	return nil
}

type Pair[K comparable, V any] struct {
	Key     K
	Value   V
	element *Element[*Pair[K, V]]
}

type OrderedMap[K comparable, V any] struct {
	pairs map[K]*Pair[K, V]
	list  *List[*Pair[K, V]]
}

func New[K comparable, V any]() *OrderedMap[K, V] {
	return &OrderedMap[K, V]{pairs: map[K]*Pair[K, V]{}, list: NewList[*Pair[K, V]]()}
}

func (om *OrderedMap[K, V]) Set(k K, v V) {
	if p, ok := om.pairs[k]; ok {
		p.Value = v
		return
	}
	p := &Pair[K, V]{Key: k, Value: v}
	p.element = om.list.PushBack(p)
	om.pairs[k] = p
}

func (om *OrderedMap[K, V]) Oldest() *Pair[K, V] {
	if om.list.len == 0 {
		return nil
	}
	return om.list.root.next.Value
}

func (p *Pair[K, V]) Next() *Pair[K, V] {
	e := p.element.Next()
	if e == nil {
		return nil
	}
	return e.Value
}

func main() {
	om := New[string, int]()
	om.Set("b", 2)
	om.Set("a", 1)
	om.Set("c", 3)
	om.Set("b", 20)
	for p := om.Oldest(); p != nil; p = p.Next() {
		fmt.Println(p.Key, p.Value)
	}
	fmt.Println(len(om.pairs), om.pairs["a"].element.Value.Key)
}
