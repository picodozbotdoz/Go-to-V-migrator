package main

import (
	"errors"
	"fmt"
)

type temporary interface {
	error
	Temporary() bool
}

type tempErr struct{ msg string }

func (e *tempErr) Error() string   { return e.msg }
func (e *tempErr) Temporary() bool { return true }

func main() {
	base := &tempErr{"boom"}
	wrapped := fmt.Errorf("ctx: %w", base)
	var te temporary
	if errors.As(wrapped, &te) {
		fmt.Println("as:", te.Temporary(), te.Error())
	}
	var te2 temporary
	fmt.Println(errors.As(errors.New("plain"), &te2), te2 == nil)
}
