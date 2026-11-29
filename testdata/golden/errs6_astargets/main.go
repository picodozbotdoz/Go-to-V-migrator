package main

import (
	"errors"
	"fmt"
)

var ErrBase = errors.New("base")

type WrapErr struct {
	Msg string
	Err error
}

func (w *WrapErr) Error() string { return w.Msg }

func (w *WrapErr) Unwrap() []error {
	if w.Err == nil {
		return nil
	}
	return []error{w.Err}
}

type box struct {
	W *WrapErr
	E error
}

func level(i int) error {
	switch i {
	case 0:
		return ErrBase
	case 1:
		return &WrapErr{Msg: "one", Err: ErrBase}
	case 2:
		return &WrapErr{Msg: "two", Err: ErrBase}
	}
	return nil
}

func main() {
	// struct field target
	var h box
	fmt.Println("field:", errors.As(level(1), &h.W), h.W != nil, h.W.Msg)
	// pointer-to-struct field target
	ps := &box{}
	fmt.Println("ptr field:", errors.As(level(2), &ps.W), ps.W.Msg)
	// slice element target
	sl := make([]*WrapErr, 2)
	fmt.Println("slice:", errors.As(level(1), &sl[1]), sl[1] != nil, sl[1].Msg)
	fmt.Println("slice miss:", errors.As(ErrBase, &sl[0]), sl[0] == nil, sl[1].Msg)
	// array element target
	var arr [2]*WrapErr
	fmt.Println("array:", errors.As(level(2), &arr[0]), arr[0].Msg)
	// error-interface field target: As sets it to the error itself
	var hb box
	lv := level(1)
	fmt.Println("iface field:", errors.As(lv, &hb.E), hb.E != nil, hb.E == lv)
	// miss keeps field target untouched
	fmt.Println("field miss:", errors.As(ErrBase, &h.W), h.W.Msg)
	// map-independent repeated index target with side-effect-free index expr
	idx := 0
	fmt.Println("idx var:", errors.As(level(1), &sl[idx]), sl[0].Msg)
	// var target still works
	var w *WrapErr
	fmt.Println("var:", errors.As(level(2), &w), w.Msg)
}
