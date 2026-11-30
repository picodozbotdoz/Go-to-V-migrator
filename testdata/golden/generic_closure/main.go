package main

import (
	"errors"
	"fmt"
)

type key struct{ d int }

type valued interface{ val() int }

func mk[T valued](x T) (*key, error) {
	if x.val()%3 == 0 {
		return nil, errors.New("divisible by three")
	}
	return &key{d: x.val()}, nil
}

func check(f func() error) {
	if err := f(); err != nil {
		panic(err)
	}
}

// a generic function holding a closure, with `continue` in an error branch
func firstValid[T valued](xs []T) (*key, error) {
	for _, x := range xs {
		k, err := mk(x)
		if err != nil {
			continue
		}
		check(func() error {
			if k.d != x.val() {
				return errors.New("mismatch")
			}
			return nil
		})
		return k, nil
	}
	return nil, errors.New("none valid")
}

func pick(n int) (int, error) {
	if n < 0 {
		return 0, errors.New("negative")
	}
	return n * 10, nil
}

func get(f func() (*key, error), ok func(*key) bool) (*key, error) {
	k, err := f()
	if err != nil {
		return nil, err
	}
	if !ok(k) {
		return nil, errors.New("rejected")
	}
	return k, nil
}

// a closure captures a variable whose declaration propagates an error
func build[T valued](x T, n int) (*key, error) {
	q, err := pick(n)
	if err != nil {
		return nil, err
	}
	return get(func() (*key, error) {
		return mk(myInt(x.val() + q))
	}, func(k *key) bool { return k.d > q })
}

type myInt int

func (m myInt) val() int { return int(m) }

func main() {
	k, err := firstValid([]myInt{3, 6, 7, 8})
	fmt.Println(k.d, err)
	_, err = firstValid([]myInt{3, 9})
	fmt.Println(err)
	k, err = build(myInt(1), 3)
	fmt.Println(k.d, err)
	_, err = build(myInt(1), -1)
	fmt.Println(err)
}
