package main

import (
	"errors"
	"fmt"
)

var ErrBase = errors.New("base")
var ErrOther = errors.New("other")

// single-child wrapper using the slice Unwrap form (Go 1.20+), which both
// Go's errors.Is and the go_errors shim walk natively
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

// nested chain: outer -> inner -> ErrBase
func level(i int) error {
	switch i {
	case 0:
		return ErrBase
	case 1:
		return &WrapErr{Msg: "wrapped", Err: ErrBase}
	case 2:
		return &WrapErr{Msg: "outer", Err: &WrapErr{Msg: "inner", Err: ErrBase}}
	case 3:
		return &WrapErr{Msg: "unrelated", Err: ErrOther}
	}
	return nil
}

func main() {
	// errors.Is over chains
	fmt.Println("is:", errors.Is(level(0), ErrBase), errors.Is(level(1), ErrBase), errors.Is(level(2), ErrBase))
	fmt.Println("is miss:", errors.Is(level(1), ErrOther), errors.Is(level(3), ErrBase))
	fmt.Println("is nil:", errors.Is(nil, ErrBase), errors.Is(ErrBase, ErrBase))
	// New identity: same var -> true, fresh instances -> false
	fresh1 := errors.New("dup")
	fresh2 := errors.New("dup")
	fmt.Println("identity:", fresh1 == fresh1, fresh1 == fresh2, errors.New("dup") == fresh1)
	fmt.Println("is fresh:", errors.Is(fresh1, fresh2), errors.Is(level(1), errors.New("base")))
	// As with pointer target along the chain
	var w *WrapErr
	fmt.Println("as miss nil:", errors.As(level(0), &w), w == nil)
	fmt.Println("as hit:", errors.As(level(1), &w), w != nil, w.Msg)
	fmt.Println("as deep:", errors.As(level(2), &w), w.Msg)
	fmt.Println("as reuse miss:", errors.As(level(3), &w), w.Msg)
	var w2 *WrapErr
	fmt.Println("as fresh var:", errors.As(nil, &w2), w2 == nil)
	// target preserved on miss
	var w3 *WrapErr = &WrapErr{Msg: "kept", Err: nil}
	fmt.Println("as keeps:", errors.As(ErrBase, &w3), w3.Msg)
	// Join: message parity, nil handling, tree walking
	j := errors.Join(ErrBase, ErrOther)
	fmt.Println("join:")
	fmt.Println(j)
	fmt.Println("join nil:", errors.Join(nil, nil) == nil, errors.Join() == nil, errors.Join(nil, ErrBase) == ErrBase)
	fmt.Println("join is:", errors.Is(j, ErrBase), errors.Is(j, ErrOther), errors.Is(j, fresh1))
	jw := errors.Join(level(1), ErrOther)
	fmt.Println("join chain is:", errors.Is(jw, ErrBase), errors.Is(jw, ErrOther), errors.Is(jw, fresh2))
	// tree of joined wrapped chains, As through it
	jw2 := errors.Join(level(2), ErrOther)
	var w4 *WrapErr
	fmt.Println("join as:", errors.As(jw2, &w4), w4.Msg)
	// fmt of a wrapped error prints its own Error() only
	fmt.Println("fmt:", level(1).Error(), level(2).Error())
	// direct == on sentinels (same var identity)
	got := level(0)
	fmt.Println("eq:", got == ErrBase, got == ErrOther)
}
