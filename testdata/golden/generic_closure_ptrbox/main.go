package main

import "fmt"

type Params interface{ isParams() }

type Request interface {
	GetParams() Params
}

type ServerRequest[P Params] struct {
	Params P
}

func (r *ServerRequest[P]) GetParams() Params { return r.Params }

type InitParams struct{ Name string }

func (*InitParams) isParams() {}

type PingParams struct{ N int }

func (*PingParams) isParams() {}

type methodInfo struct {
	newRequest func(p Params) Request
}

func newMethodInfo[P Params]() methodInfo {
	return methodInfo{newRequest: func(p Params) Request {
		r := &ServerRequest[P]{}
		if p != nil {
			r.Params = p.(P)
		}
		return r
	}}
}

func newRequest[P Params](p Params) Request {
	r := &ServerRequest[P]{}
	if p != nil {
		r.Params = p.(P)
	}
	return r
}

func main() {
	x := newRequest[*InitParams](&InitParams{Name: "y"})
	y := newRequest[*PingParams](&PingParams{N: 5})
	fmt.Println(x.GetParams().(*InitParams).Name, y.GetParams().(*PingParams).N)
	closures()
}

func closures() {
	a := newMethodInfo[*InitParams]()
	b := newMethodInfo[*PingParams]()
	ra := a.newRequest(&InitParams{Name: "x"})
	rb := b.newRequest(&PingParams{N: 4})
	fmt.Println(ra.GetParams().(*InitParams).Name, rb.GetParams().(*PingParams).N)
}

func mapper[A, B any](f func(A) B) func([]A) []B {
	return func(xs []A) []B {
		var out []B
		for _, x := range xs {
			out = append(out, f(x))
		}
		return out
	}
}

func outer[T any](x T) string {
	g := mapper[T, string](func(v T) string { return fmt.Sprint("<", v, ">") })
	var xs []T
	xs = append(xs, x, x)
	return fmt.Sprint(g(xs))
}

func init() {
	fmt.Println(outer(3), outer("s"), len(outer(2.5)))
}

type pair[K comparable, V any] struct {
	k K
	v V
}

func (p *pair[K, V]) describer() func(prefix string) string {
	return func(prefix string) string { return fmt.Sprint(prefix, p.k, "=", p.v) }
}

func init() {
	fmt.Println((&pair[string, int]{"a", 1}).describer()("p:"), (&pair[int, bool]{2, true}).describer()("q:"))
}
