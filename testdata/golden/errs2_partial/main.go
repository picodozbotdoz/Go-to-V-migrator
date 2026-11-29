package main

import (
	"errors"
	"fmt"
)

// returns a NON-ZERO partial value together with an error.
// Go: v == 5 and err != nil. V results carry either, so v becomes the
// zero value on the error path; correct output requires not reading v there.
func flaky(pick int) (int, error) {
	if pick == 1 {
		return 5, errors.New("partial boom")
	}
	if pick == 2 {
		return 9, errors.New("other boom")
	}
	return 7, nil
}

// struct partial
type Res struct {
	N   int
	Tag string
}

func partialStruct(pick int) (Res, error) {
	if pick == 1 {
		return Res{42, "kept"}, errors.New("dropped")
	}
	return Res{3, "ok"}, nil
}

func main() {
	// error path: only err is read (Go sees v=5; V drops it)
	v, err := flaky(1)
	if err != nil {
		fmt.Println("err path:", err)
	} else {
		fmt.Println("ok path:", v)
	}
	// success path
	v, err = flaky(0)
	if err != nil {
		fmt.Println("err path:", err)
	} else {
		fmt.Println("ok path:", v)
	}
	// reversed check: err == nil
	w, err := flaky(2)
	if err == nil {
		fmt.Println("ok:", w)
	} else {
		fmt.Println("bad:", err)
	}
	// blank value on error path
	if _, err := flaky(1); err != nil {
		fmt.Println("blank:", err)
	}
	// sequential fallible calls sharing one err var
	total := 0
	for i := 0; i < 3; i++ {
		n, err := flaky(i)
		if err != nil {
			fmt.Println("loop", i, "err:", err)
			continue
		}
		total += n
	}
	fmt.Println("total:", total)
	// struct partial, success path only
	r, err := partialStruct(0)
	fmt.Println(r, err)
	r, err = partialStruct(1)
	fmt.Println("struct err:", err)
	// err==nil used as a boolean expression
	_, err2 := flaky(1)
	fmt.Println("failed?", err2 != nil)
	_, err2 = flaky(0)
	fmt.Println("failed?", err2 != nil)
}
