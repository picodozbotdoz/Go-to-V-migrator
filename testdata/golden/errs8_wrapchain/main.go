package main

import (
	"errors"
	"fmt"
)

var ErrBase = errors.New("base")
var ErrOther = errors.New("other")

type MatchErr struct {
	Code int
	Kind string
}

func (m *MatchErr) Error() string { return fmt.Sprintf("match %d/%s", m.Code, m.Kind) }

// custom Is: matches by Code regardless of Kind and identity
func (m *MatchErr) Is(err error) bool {
	if cc, ok := err.(*MatchErr); ok {
		return cc.Code == m.Code
	}
	return false
}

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

func main() {
	// depth-1 Errorf: msg parity and traversal
	l1 := fmt.Errorf("level1 %w", ErrBase)
	fmt.Println(l1)
	fmt.Println("is l1:", errors.Is(l1, ErrBase), errors.Is(l1, ErrOther))
	// depth-2 and depth-3 chains
	l2 := fmt.Errorf("level2 [%w]", l1)
	fmt.Println(l2)
	fmt.Println("is l2:", errors.Is(l2, ErrBase))
	l3 := fmt.Errorf("level3 %w end", l2)
	fmt.Println(l3)
	fmt.Println("is l3:", errors.Is(l3, ErrBase))
	// multi-%w: joined chain semantics
	m := fmt.Errorf("multi %w and %w", ErrBase, ErrOther)
	fmt.Println(m)
	fmt.Println("is m:", errors.Is(m, ErrBase), errors.Is(m, ErrOther), errors.Is(m, errors.New("zz")))
	// custom Is target consulted through an Errorf wrapper
	fmt.Println("is custom:", errors.Is(fmt.Errorf("code %w", &MatchErr{7, "a"}), &MatchErr{7, "b"}), errors.Is(fmt.Errorf("code %w", &MatchErr{8, "a"}), &MatchErr{7, "b"}))
	// As through chains
	var me *MatchErr
	fmt.Println("as match:", errors.As(fmt.Errorf("wrapped %w", &MatchErr{3, "x"}), &me), me.Code, me.Kind)
	var w *WrapErr
	fmt.Println("as wrap:", errors.As(fmt.Errorf("w %w", &WrapErr{Msg: "in", Err: ErrBase}), &w), w.Msg)
	// Join of Errorf chains and Errorf over Join
	j := errors.Join(fmt.Errorf("j %w", ErrBase), ErrOther)
	fmt.Println("join:", errors.Is(j, ErrBase), errors.Is(j, ErrOther))
	ej := fmt.Errorf("top %w", errors.Join(ErrBase, ErrOther))
	fmt.Println("top join:", errors.Is(ej, ErrBase), errors.Is(ej, ErrOther))
	// errors.Unwrap single form: hit, nil arg, non-wrapper, slice-form and
	// joined wrappers yield nil (Go consults Unwrap() error only), and the
	// multi-%w wrapper likewise
	u1 := fmt.Errorf("single %w", ErrBase)
	fmt.Println("unwrap hit:", errors.Unwrap(u1) == ErrBase)
	fmt.Println("unwrap nil-arg:", errors.Unwrap(nil) == nil)
	fmt.Println("unwrap plain:", errors.Unwrap(ErrBase) == nil)
	fmt.Println("unwrap join:", errors.Unwrap(errors.Join(ErrBase, ErrOther)) == nil)
	fmt.Println("unwrap slicetype:", errors.Unwrap(&WrapErr{Msg: "s", Err: ErrBase}) == nil)
	fmt.Println("unwrap multi:", errors.Unwrap(m) == nil)
	fmt.Println("unwrap depth:", errors.Unwrap(l2) == l1)
	// no %w: plain message, no traversal
	p := fmt.Errorf("plain %s", "text")
	fmt.Println("plain:", p, errors.Is(p, ErrBase))
	// sentinel identity unaffected
	fmt.Println("eq:", l1 == l1, errors.Unwrap(u1) == errors.Unwrap(u1))
}
