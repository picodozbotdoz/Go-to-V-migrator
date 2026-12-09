// V 0.5.3 checker workarounds: method values on pointer receivers, defer
// with a nil arg to a named func type, multi-return fn types, typed nil
// select sends, error field narrowing, maps.Clone of a param.
package main

import (
	"errors"
	"fmt"
	"maps"
	"strings"
)

type S struct{ n int }

func (s *S) inc() int { s.n++; return s.n }

func newS() *S {
	var s S
	f := s.inc
	f()
	return &s
}

func put(b *strings.Builder) {
	if b != nil {
		b.WriteString("put")
	}
}

type CE struct{ Code int }

func (c CE) Error() string { return c.String() }

func (c CE) String() string { return fmt.Sprint("code:", c.Code) }

type R struct {
	n   int
	cbs []func() int
}

func (r *R) get() int { return r.n }

func (r *R) setup() {
	r.cbs = append(r.cbs, r.get)
	r.n = 7
}

type Rel func(error)

func run(rel Rel) {
	defer rel(nil)
	fmt.Println("run")
}

type L struct{ calls int }

func (l *L) wait(newT func() (chan int, func() bool, func())) {
	c, stop, done := newT()
	l.calls++
	fmt.Println(len(c), stop(), l.calls)
	done()
}

func callWait(l *L) {
	nt := func() (chan int, func() bool, func()) {
		return make(chan int, 1), func() bool { return true }, func() { fmt.Println("done") }
	}
	l.wait(nt)
}

func addLine(err error) error {
	if err == nil {
		return err
	}
	return fmt.Errorf("line: %w", err)
}

type W struct{ err error }

func (w *W) f() error {
	if w.err != nil {
		return w.err
	}
	w.err = errors.New("e")
	g := func() { fmt.Println("g", w.err) }
	g()
	return nil
}

type M map[string]*int

func cl(m M) M {
	d := maps.Clone(m)
	for k, v := range d {
		x := *v + 1
		d[k] = &x
	}
	return d
}

func main() {
	r := &R{}
	r.setup()
	fmt.Println(r.cbs[0]())
	run(func(e error) { fmt.Println("rel", e) })
	callWait(&L{})
	ch := make(chan []byte, 1)
	select {
	case ch <- nil:
	default:
	}
	v := <-ch
	fmt.Println(v == nil, len(v))
	fmt.Println(addLine(nil), addLine(errors.New("x")))
	w := &W{}
	fmt.Println(w.f(), w.f())
	one := 1
	m := M{"a": &one}
	d := cl(m)
	fmt.Println(*m["a"], *d["a"])
	fmt.Println(newS().n)
	var sb strings.Builder
	put(&sb)
	put(nil)
	fmt.Println(sb.String())
	var e error = CE{3}
	fmt.Println(e.Error(), e)
}
