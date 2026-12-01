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
	if len(fmt.Sprint()) > 0 {
		closures()
	}
}

func closures() {
	a := newMethodInfo[*InitParams]()
	b := newMethodInfo[*PingParams]()
	ra := a.newRequest(&InitParams{Name: "x"})
	rb := b.newRequest(&PingParams{N: 4})
	fmt.Println(ra.GetParams().(*InitParams).Name, rb.GetParams().(*PingParams).N)
}
