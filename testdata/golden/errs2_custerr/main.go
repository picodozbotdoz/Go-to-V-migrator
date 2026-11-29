package main

import (
	"errors"
	"fmt"
)

// value-receiver custom error
type CodeErr struct {
	Code int
	What string
}

func (e CodeErr) Error() string {
	return fmt.Sprintf("code %d: %s", e.Code, e.What)
}

// pointer-receiver custom error
type DeepErr struct {
	Depth int
}

func (e *DeepErr) Error() string {
	return fmt.Sprintf("too deep by %d", e.Depth)
}

// named int error type
type Stat int

func (s Stat) Error() string {
	return "stat " + fmt.Sprint(int(s))
}

var ErrBusy = errors.New("busy")
var ErrGone = errors.New("gone")

func pick(which int) error {
	switch which {
	case 1:
		return CodeErr{3, "low"}
	case 2:
		return &DeepErr{5}
	case 3:
		return ErrGone
	case 4:
		return Stat(7)
	case 5:
		return errors.New("fresh")
	}
	return nil
}

func main() {
	for i := 0; i <= 5; i++ {
		err := pick(i)
		fmt.Printf("%d: %v\n", i, err)
	}
	// sentinel identity (Go: same variable -> true)
	err := pick(3)
	fmt.Println("eq gone:", err == ErrGone)
	fmt.Println("eq busy:", err == ErrBusy)
	fmt.Println("nil eq:", err == nil)
	// errors as struct fields
	type holder struct {
		err error
	}
	h := holder{pick(2)}
	fmt.Println("field:", h.err)
	fmt.Println("field nil:", holder{}.err == nil)
	// error slices with nil entries
	sl := []error{nil, pick(1), pick(3)}
	for i, e := range sl {
		if e == nil {
			fmt.Println(i, "nil")
		} else {
			fmt.Println(i, e.Error())
		}
	}
	// type assertion on custom pointer error
	if d, ok := pick(2).(*DeepErr); ok {
		fmt.Println("deep depth:", d.Depth)
	}
	if _, ok := pick(1).(*DeepErr); ok {
		fmt.Println("unexpected deep")
	} else {
		fmt.Println("not deep")
	}
	// wrapping through an intermediate variable
	via := pick(3)
	fmt.Println("via:", via == ErrGone, via == ErrBusy)
	// method value on custom error
	ce := pick(1)
	fmt.Println("msg:", ce.Error())
}
