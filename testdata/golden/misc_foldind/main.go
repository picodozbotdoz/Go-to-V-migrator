package main

import (
	"errors"
	"fmt"
)

func half(n int) (int, error) {
	if n == 0 {
		return 0, errors.New("zero divisor")
	}
	return 100 / n, nil
}

func main() {
	total := 0
	for i := 0; i < 4; i++ {
		v, err := half(i)
		if err != nil {
			fmt.Println("bad", i, err)
			continue
		}
		total += v
	}
	fmt.Println("total", total)

	v, err := half(2)
	if err != nil {
		fmt.Println("unexpected", err)
		return
	}
	fmt.Println("v", v)

	w, err := half(0)
	if err != nil {
		fmt.Println("caught", err)
	} else {
		fmt.Println("w", w)
	}
	fmt.Println("done")
}
