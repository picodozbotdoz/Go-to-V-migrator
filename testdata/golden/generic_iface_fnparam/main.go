package main

import "fmt"

// RowIter is a generic interface whose method takes a func of T: V shares
// such parameter types between instances, so go2v erases them.
type RowIter[T any] interface {
	Iter(fn func(T) (bool, error)) error
	AsList() ([]T, error)
}

type rowIterImpl[T any] struct {
	items []T
}

func (i *rowIterImpl[T]) Iter(fn func(T) (bool, error)) error {
	for _, x := range i.items {
		cont, err := fn(x)
		if err != nil {
			return err
		}
		if !cont {
			return nil
		}
	}
	return nil
}

func (i *rowIterImpl[T]) AsList() ([]T, error) {
	var out []T
	err := i.Iter(func(x T) (bool, error) {
		out = append(out, x)
		return true, nil
	})
	return out, err
}

func newIter[T any](items []T) RowIter[T] {
	return &rowIterImpl[T]{items: items}
}

func main() {
	a := newIter([]int{1, 2, 3})
	_ = a.Iter(func(x int) (bool, error) {
		fmt.Println("int", x)
		return x < 2, nil
	})
	b := newIter([]string{"x", "y"})
	_ = b.Iter(func(s string) (bool, error) {
		fmt.Println("str", s)
		return true, nil
	})
	l, _ := b.AsList()
	fmt.Println(l, len(l))
}
