package main

import (
	"errors"
	"fmt"
)

// Every value is formatted twice: once through the static path (constant
// format string, concrete argument types) and once through the dynamic path
// (format string only known at run time). Both lines must be identical.
//
// Dynamic calls are non-variadic (fmt.Sprintf(f, value) with f a variable):
// values that travel inside []any through a variadic helper are already
// boxed opaquely and cannot be re-wrapped per type, so composites there
// degrade to %!v(?).

type P struct {
	A int
	B string
}

func dyn(f string, args ...any) string { return fmt.Sprintf(f, args...) }

func main() {
	sl := []int{1, 2, 3}
	ss := []string{"x", "y"}
	bs := []byte{104, 105}
	mp := map[string]int{"b": 2, "a": 1}
	p := P{7, "w"}
	e := errors.New("boom")
	var nest any = 6.75
	var ni any
	i := 42
	s := "ab"
	fl := 3.25
	g := float32(1.5)
	u := uint8(200)

	// variable (run-time) format strings
	fV := "%v"
	fS := "%s"
	fD := "%d"
	fQ := "%q"
	fX := "%x"
	fXU := "%X"
	fO := "%o"
	fB := "%b"
	fC := "%c"
	fTt := "%t"
	fT := "%T"
	fUu := "%U"
	fE := "%e"
	fG := "%g"
	fP2 := "%.2s"
	fW5 := "%5s"
	fPV := "%+v"
	fY := "%y"

	pairs := [][2]string{
		{
			fmt.Sprintf("%v|%s|%d|%q|%x|%X|%o|%b|%c|%t|%T|%U|%e", sl, sl, sl, sl, sl, sl, sl, sl, sl, sl, sl, 65, sl),
			fmt.Sprintf(fV, sl) + "|" + fmt.Sprintf(fS, sl) + "|" + fmt.Sprintf(fD, sl) + "|" + fmt.Sprintf(fQ, sl) + "|" + fmt.Sprintf(fX, sl) + "|" + fmt.Sprintf(fXU, sl) + "|" + fmt.Sprintf(fO, sl) + "|" + fmt.Sprintf(fB, sl) + "|" + fmt.Sprintf(fC, sl) + "|" + fmt.Sprintf(fTt, sl) + "|" + fmt.Sprintf(fT, sl) + "|" + fmt.Sprintf(fUu, 65) + "|" + fmt.Sprintf(fE, sl),
		},
		{
			fmt.Sprintf("%v|%s|%T|%d|%q|%x", ss, ss, ss, ss, ss, ss),
			fmt.Sprintf(fV, ss) + "|" + fmt.Sprintf(fS, ss) + "|" + fmt.Sprintf(fT, ss) + "|" + fmt.Sprintf(fD, ss) + "|" + fmt.Sprintf(fQ, ss) + "|" + fmt.Sprintf(fX, ss),
		},
		{
			fmt.Sprintf("%v|%s|%q|%d|%x|%T", bs, bs, bs, bs, bs, bs),
			fmt.Sprintf(fV, bs) + "|" + fmt.Sprintf(fS, bs) + "|" + fmt.Sprintf(fQ, bs) + "|" + fmt.Sprintf(fD, bs) + "|" + fmt.Sprintf(fX, bs) + "|" + fmt.Sprintf(fT, bs),
		},
		{
			fmt.Sprintf("%v|%s|%T|%d|%x", mp, mp, mp, mp, mp),
			fmt.Sprintf(fV, mp) + "|" + fmt.Sprintf(fS, mp) + "|" + fmt.Sprintf(fT, mp) + "|" + fmt.Sprintf(fD, mp) + "|" + fmt.Sprintf(fX, mp),
		},
		{
			fmt.Sprintf("%v|%+v|%s|%q|%x|%T", p, p, p, p, p, p),
			fmt.Sprintf(fV, p) + "|" + fmt.Sprintf(fPV, p) + "|" + fmt.Sprintf(fS, p) + "|" + fmt.Sprintf(fQ, p) + "|" + fmt.Sprintf(fX, p) + "|" + fmt.Sprintf(fT, p),
		},
		{
			fmt.Sprintf("%v|%s|%q|%x|%.2s|%5s", e, e, e, e, e, e),
			fmt.Sprintf(fV, e) + "|" + fmt.Sprintf(fS, e) + "|" + fmt.Sprintf(fQ, e) + "|" + fmt.Sprintf(fX, e) + "|" + fmt.Sprintf(fP2, e) + "|" + fmt.Sprintf(fW5, e),
		},
		{
			fmt.Sprintf("%v|%s|%d|%q|%x|%T|%+v|%y", i, i, i, i, i, i, i, i),
			fmt.Sprintf(fV, i) + "|" + fmt.Sprintf(fS, i) + "|" + fmt.Sprintf(fD, i) + "|" + fmt.Sprintf(fQ, i) + "|" + fmt.Sprintf(fX, i) + "|" + fmt.Sprintf(fT, i) + "|" + fmt.Sprintf(fPV, i) + "|" + fmt.Sprintf(fY, i),
		},
		{
			fmt.Sprintf("%v|%s|%d|%q|%x|%X|%T|%.2s|%05s|%y", s, s, s, s, s, s, s, s, s, s),
			fmt.Sprintf(fV, s) + "|" + fmt.Sprintf(fS, s) + "|" + fmt.Sprintf(fD, s) + "|" + fmt.Sprintf(fQ, s) + "|" + fmt.Sprintf(fX, s) + "|" + fmt.Sprintf(fXU, s) + "|" + fmt.Sprintf(fT, s) + "|" + fmt.Sprintf(fP2, s) + "|" + fmt.Sprintf(fW5, s) + "|" + fmt.Sprintf(fY, s),
		},
		{
			fmt.Sprintf("%v|%f|%g|%T|%s|%+v|%y", fl, fl, fl, fl, fl, fl, fl),
			fmt.Sprintf(fV, fl) + "|" + fmt.Sprintf("%f", fl) + "|" + fmt.Sprintf(fG, fl) + "|" + fmt.Sprintf(fT, fl) + "|" + fmt.Sprintf(fS, fl) + "|" + fmt.Sprintf(fPV, fl) + "|" + fmt.Sprintf(fY, fl),
		},
		{
			fmt.Sprintf("%v|%T|%d|%c|%y", g, g, g, g, g),
			fmt.Sprintf(fV, g) + "|" + fmt.Sprintf(fT, g) + "|" + fmt.Sprintf(fD, g) + "|" + fmt.Sprintf(fC, g) + "|" + fmt.Sprintf(fY, g),
		},
		{
			fmt.Sprintf("%v|%d|%c|%x|%o|%b|%q|%T|%s|%y", u, u, u, u, u, u, u, u, u, u),
			fmt.Sprintf(fV, u) + "|" + fmt.Sprintf(fD, u) + "|" + fmt.Sprintf(fC, u) + "|" + fmt.Sprintf(fX, u) + "|" + fmt.Sprintf(fO, u) + "|" + fmt.Sprintf(fB, u) + "|" + fmt.Sprintf(fQ, u) + "|" + fmt.Sprintf(fT, u) + "|" + fmt.Sprintf(fS, u) + "|" + fmt.Sprintf(fY, u),
		},
		{
			fmt.Sprintf("%v|%T|%d|%s|%y", nest, nest, nest, nest, nest),
			fmt.Sprintf(fV, nest) + "|" + fmt.Sprintf(fT, nest) + "|" + fmt.Sprintf(fD, nest) + "|" + fmt.Sprintf(fS, nest) + "|" + fmt.Sprintf(fY, nest),
		},
		{
			fmt.Sprintf("%v|%T|%s|%d|%y", ni, ni, ni, ni, ni),
			fmt.Sprintf(fV, ni) + "|" + fmt.Sprintf(fT, ni) + "|" + fmt.Sprintf(fS, ni) + "|" + fmt.Sprintf(fD, ni) + "|" + fmt.Sprintf(fY, ni),
		},
	}

	for _, pr := range pairs {
		fmt.Println(pr[0])
		fmt.Println(pr[1])
		fmt.Println(pr[0] == pr[1])
	}

	// variadic dynamic call with basic values only
	fmt.Println(dyn("%v %s %d %T", fl, s, i, i))

	// non-variadic dynamic call (two arguments, variable format)
	fmt.Println(fmt.Sprintf(fV+"="+fT, p, p))
	// %T of an error is not reproducible in V (Go prints *errors.errorString)
	fmt.Println(fmt.Sprintf(fV+"|"+fS+"|"+fQ, e, e, e))
}
