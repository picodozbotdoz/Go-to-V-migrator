// Exercises the translated container/list package.
package main

import (
	"container/list"
	"fmt"
)

func show(name string, l *list.List) {
	fmt.Printf("%s len=%d [", name, l.Len())
	first := true
	for e := l.Front(); e != nil; e = e.Next() {
		if !first {
			fmt.Print(" ")
		}
		first = false
		fmt.Print(e.Value)
	}
	fmt.Println("]")
}

func main() {
	// zero-value list, lazily initialized
	var zero list.List
	zero.PushBack(1)
	zero.PushFront(0)
	show("zero", &zero)

	l := list.New()
	var back, mid, front *list.Element
	back = l.PushBack("b")
	front = l.PushFront("a")
	mid = l.InsertBefore("x", back)
	l.InsertAfter("y", mid)
	show("built", l)

	// move around
	l.MoveToFront(back)
	l.MoveToBack(front)
	m2 := l.PushBack("m2")
	l.MoveBefore(m2, front)
	m3 := l.PushBack("m3")
	l.MoveAfter(m3, mid)
	show("moved", l)

	// remove elements
	fmt.Println("removed:", l.Remove(back))
	fmt.Println("removed:", l.Remove(front))
	show("removed", l)
	// removing a foreign element is a no-op returning its value
	fmt.Println("foreign:", l.Remove(front))

	// range over values with any
	sum := 0
	for e := l.Front(); e != nil; e = e.Next() {
		if v, ok := e.Value.(int); ok {
			sum += v
		}
	}
	fmt.Println("sum:", sum)

	// Init clears
	l.Init()
	show("inited", l)
	fmt.Println("front nil:", l.Front() == nil, "back nil:", l.Back() == nil)
	fmt.Println("nil prev/next:", mid.Prev() == nil, mid.Next() == nil)

	// PushBackList / PushFrontList, including self
	a := list.New()
	a.PushBack(10)
	a.PushBack(20)
	a.PushBack(30)
	a.PushBackList(a)
	show("doubled", a)
	b := list.New()
	b.PushFrontList(a)
	show("copied", b)

	// Element and List are comparable via pointers
	fmt.Println("same:", a == b, a.Front() == b.Front())

	// int value round trip through any
	var v any = a.Back().Value
	fmt.Println("back value:", v.(int))
}
