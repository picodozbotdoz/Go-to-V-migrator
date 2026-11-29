package main

import (
	"errors"
	"fmt"
)

var lastErr error
var g2 error

func f(bad bool) (int, error) {
	if bad {
		return 0, errors.New("bad")
	}
	return 1, nil
}

func eonly(bad bool) error {
	if bad {
		return errors.New("eonly-bad")
	}
	return nil
}

func main() {
	v, err := f(false)
	lastErr = err
	fmt.Println(v, lastErr)
	v, err = f(true)
	lastErr = err
	fmt.Println(v, lastErr)
	w, e2 := f(true)
	fmt.Println(w, e2, lastErr)
	g2 = eonly(true)
	fmt.Println("g2:", g2, g2 == nil)
	var g3 error = eonly(false)
	fmt.Println("g3:", g3, g3 == nil)
}
