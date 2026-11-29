package main

import (
	"errors"
	"fmt"
)

var ErrEmpty = errors.New("empty input")

// named results: bare return carries computed values + err
func grow(s string) (n int, label string, err error) {
	if s == "" {
		err = ErrEmpty
		return
	}
	n = len(s)
	label = "len=" + fmt.Sprint(len(s))
	return
}

// named results: propagate pattern with explicit values
func double(s string) (int, error) {
	n, label, err := grow(s)
	if err != nil {
		return 0, err
	}
	_ = label
	return n * 2, nil
}

// named err assigned but never returned explicitly; falls through bare return
func quiet(s string) (ok bool, err error) {
	_, _, err = grow(s)
	if err != nil {
		fmt.Println("quiet saw:", err)
		return false, nil
	}
	return true, nil
}

// named results where error return keeps zero values only (no partial read)
func sized(s string) (n int, err error) {
	n, _, err = grow(s)
	if err != nil {
		return 0, err
	}
	if n > 3 {
		err = errors.New("too long")
		n = 0
	}
	return
}

// named err checked after several assignments (Go semantics: err holds last)
func lastWin(items []string) (count int, err error) {
	for _, it := range items {
		_, _, err = grow(it)
		if err != nil {
			count++
		}
	}
	return
}

func main() {
	a, l, err := grow("hey")
	fmt.Println(a, l, err)
	a, l, err = grow("")
	fmt.Println(a, l, err)
	d, err := double("abcd")
	fmt.Println(d, err)
	d, err = double("")
	fmt.Println(d, err)
	ok, err := quiet("x")
	fmt.Println(ok, err)
	ok, err = quiet("")
	fmt.Println(ok, err)
	n, err := sized("abc")
	fmt.Println(n, err)
	n, err = sized("")
	fmt.Println(n, err)
	n, err = sized("toolong")
	fmt.Println(n, err)
	c, err := lastWin([]string{"a", "", "c"})
	fmt.Println(c, err)
	c, err = lastWin([]string{"a", "b"})
	fmt.Println(c, err)
}
