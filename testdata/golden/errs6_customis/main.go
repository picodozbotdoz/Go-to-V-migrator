package main

import (
	"errors"
	"fmt"
)

var ErrBase = errors.New("base")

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
	target := &MatchErr{7, "x"}
	fmt.Println("direct:", errors.Is(&MatchErr{7, "y"}, target))
	fmt.Println("direct miss:", errors.Is(&MatchErr{8, "x"}, target))
	fmt.Println("direct same:", errors.Is(target, target))
	fmt.Println("chain:", errors.Is(&WrapErr{Msg: "w", Err: &MatchErr{7, "z"}}, target))
	fmt.Println("chain miss:", errors.Is(&WrapErr{Msg: "w", Err: &MatchErr{9, "q"}}, target))
	fmt.Println("wrapper node:", errors.Is(&WrapErr{Msg: "w", Err: ErrBase}, target))
	fmt.Println("join:", errors.Is(errors.Join(errors.New("a"), &MatchErr{7, "q"}), target))
	fmt.Println("join miss:", errors.Is(errors.Join(ErrBase, &MatchErr{9, "q"}), target))
	// As still finds the concrete node through the chain
	var me *MatchErr
	fmt.Println("as:", errors.As(&WrapErr{Msg: "w", Err: &MatchErr{7, "z"}}, &me), me.Code, me.Kind)
	// sentinel path unaffected
	fmt.Println("sentinel:", errors.Is(ErrBase, ErrBase), errors.Is(&MatchErr{7, "x"}, ErrBase))
}
