package main

import (
	"errors"
	"fmt"
)

type perm struct{ name string }

// error slots that are not the final result
func exchange(n int) (authErr error, p *perm, err error) {
	defer func() { _ = n }()
	if n < 0 {
		return nil, nil, errors.New("bad input")
	}
	if n == 0 {
		return errors.New("denied"), nil, nil
	}
	return nil, &perm{name: fmt.Sprint("user", n)}, nil
}

func pair(n int) (error, int) {
	if n%2 == 1 {
		return errors.New("odd"), n
	}
	return nil, n * 2
}

func run(n int) error {
	authErr, p, err := exchange(n)
	if err != nil {
		return err
	}
	if authErr != nil {
		fmt.Println("auth failed:", authErr)
		return nil
	}
	fmt.Println("ok:", p.name)
	return nil
}

func main() {
	for _, n := range []int{-1, 0, 3} {
		if err := run(n); err != nil {
			fmt.Println("error:", err)
		}
	}
	for i := 1; i <= 2; i++ {
		e, v := pair(i)
		fmt.Println(e, v)
	}
}
