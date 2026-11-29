package main

import (
	"errors"
	"fmt"
)

func main() {
	// error slice with a nil first element
	errs := []error{nil, errors.New("boom"), nil}
	for i, e := range errs {
		if e == nil {
			fmt.Println(i, "nil")
		} else {
			fmt.Println(i, e.Error())
		}
	}
	// nil element not first
	errs2 := []error{errors.New("bad"), nil}
	fmt.Println(errs2[0].Error(), errs2[1] == nil)
	// any slice with nil first
	anys := []any{nil, 1, "x"}
	fmt.Println(len(anys), anys[0] == nil, anys[1])
	// nested: slice of error slices, first element nil slice
	nested := [][]int{nil, {1, 2}}
	fmt.Println(len(nested[0]), len(nested[1]))
}
