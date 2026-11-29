// Exact constant arithmetic with go/constant (backed by math/big).
package main

import (
	"fmt"
	"go/constant"
	"go/token"
	"math/big"
)

func main() {
	a := constant.MakeInt64(1 << 40)
	b := constant.BinaryOp(a, token.MUL, a)
	fmt.Println(b.ExactString(), b.Kind() == constant.Int)
	c := constant.Shift(constant.MakeInt64(1), token.SHL, 100)
	fmt.Println(c.String())
	q := constant.BinaryOp(constant.MakeInt64(1), token.QUO, constant.MakeInt64(3))
	fmt.Println(q.Kind() == constant.Float, q.ExactString())
	f, exact := constant.Float64Val(q)
	fmt.Println(f, exact)
	s := constant.MakeString("hi")
	fmt.Println(constant.StringVal(constant.BinaryOp(s, token.ADD, constant.MakeString("!"))))
	fmt.Println(constant.Compare(a, token.LSS, b), constant.Sign(constant.UnaryOp(token.SUB, a, 0)))
	v := constant.MakeFromLiteral("0x1p-2", token.FLOAT, 0)
	fmt.Println(v.ExactString())
	n, ok := constant.Int64Val(constant.MakeFromLiteral("12345678901234", token.INT, 0))
	fmt.Println(n, ok)
	x := new(big.Int)
	x.SetString("123456789012345678901234567890", 10)
	y := new(big.Int).Mul(x, x)
	fmt.Println(y.String(), y.BitLen())
	r := big.NewRat(3, 4)
	r.Add(r, big.NewRat(1, 6))
	fmt.Println(r.String())
}
