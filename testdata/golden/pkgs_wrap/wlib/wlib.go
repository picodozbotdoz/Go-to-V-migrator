// Package wlib provides a wrapped error used across a package boundary so
// the go_errors shim is exercised over translated cross-package error trees.
package wlib

import "errors"

// ErrBase is the sentinel at the bottom of the chain.
var ErrBase = errors.New("wlib-base")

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

// New wraps err under msg.
func New(msg string, err error) error { return &WrapErr{Msg: msg, Err: err} }

// Base returns the sentinel error.
func Base() error { return ErrBase }
