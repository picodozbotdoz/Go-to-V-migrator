package main

import "fmt"

type handler interface{ handle() string }

type binder[T handler, S any] interface {
	bind(s S) T
	disconnect(T)
}

type Sess struct{ n int }

func (s *Sess) handle() string { return fmt.Sprint("sess", s.n) }

type St struct{ k int }

type Client struct{ c int }

func (c *Client) bind(s *St) *Sess { c.c++; return &Sess{s.k + c.c} }
func (c *Client) disconnect(*Sess)  { c.c = 100 }

func connect[H handler, S any](b binder[H, S], s S) (H, error) {
	h := b.bind(s)
	if h.handle() == "" {
		b.disconnect(h)
	}
	return h, nil
}

func main() {
	c := &Client{}
	h, err := connect(c, &St{5})
	fmt.Println(h.handle(), err, c.c)
	h, _ = connect[*Sess, *St](c, &St{7})
	fmt.Println(h.n, c.c)
}
