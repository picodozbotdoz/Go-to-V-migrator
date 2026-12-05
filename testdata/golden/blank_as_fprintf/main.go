// `_ = errors.As(...)`, fmt.Fprintf(&b, ...) on a custom writer, map[bool] literal index.
package main

import (
	"errors"
	"fmt"
	"os"
)

type AuthErr struct{ code string }

func (e *AuthErr) Error() string { return "auth " + e.code }

type pb struct{ s []byte }

func (p *pb) Write(b []byte) (int, error) { p.s = append(p.s, b...); return len(b), nil }

func check(err error) string {
	var ae *AuthErr
	_ = errors.As(err, &ae)
	code := "none"
	if ae != nil {
		code = ae.code
	}
	return code
}

func pick(b bool) string {
	return map[bool]string{true: "on", false: "off"}[b]
}

func main() {
	fmt.Println(check(fmt.Errorf("wrap: %w", &AuthErr{"x"})), check(errors.New("plain")))
	var b pb
	fmt.Fprintf(&b, "%s %d\n", "hi", 3)
	fmt.Print(string(b.s))
	fmt.Println(pick(true), pick(false))
	_ = os.Stdout
}
