// Features met transpiling DeepSeek-Reasonix (batch 3).
package main

import (
	"errors"
	"fmt"
	"maps"
	"sort"
	"strings"
	"sync"
)

type Kind int

const kindCount Kind = 4

type codeErr uint8

func (c codeErr) Error() string { return fmt.Sprintf("code %d", uint8(c)) }

type panelBuilder struct {
	strings.Builder
	marks int
}

type inner struct {
	sync.Mutex
	n int
}

type outer struct {
	inner
	sync.Mutex
	closed bool
}

func (o *outer) Close() error { o.closed = true; return nil }

type client struct {
	outer
	handles []string
}

func (c *client) close(h string) error { c.handles = append(c.handles, h); return nil }

type pool chan []byte

func (p pool) put(b []byte) {
	select {
	case p <- b:
	default:
	}
}

func (p pool) get() []byte {
	select {
	case b := <-p:
		return b
	default:
		return nil
	}
}

type opts struct{ names []string }

func list(o opts) []string { return o.names }

type ctxKey struct{}

func pick(k any, v any) any {
	if k == (ctxKey{}) {
		return v
	}
	return nil
}

type label string

func main() {
	// range over a named int
	var ks []Kind
	for k := range kindCount {
		ks = append(ks, k)
	}
	fmt.Println(ks)

	// append interface slices element-wise
	args := []any{1}
	extra := struct{ vals []any }{vals: []any{"a", 2.5}}
	args = append(args, extra.vals...)
	args = append(args, args...)
	fmt.Println(len(args), args)

	// range over a map literal of pointers
	var a, b int
	for key, p := range map[string]*int{"a": &a, "b": &b} {
		*p = len(key) + 1
	}
	fmt.Println(a, b)

	// struct literal inside a range expression
	for _, n := range list(opts{names: []string{"x", "y"}}) {
		fmt.Print(n, " ")
	}
	fmt.Println()

	// errors.As / AsType with a non-struct error type, via pointer too
	var err error = fmt.Errorf("wrap: %w", codeErr(7))
	var ce codeErr
	fmt.Println(errors.As(err, &ce), ce)

	// maps.Equal, sort.SearchStrings
	m1 := map[string]bool{"a": true, "b": false}
	m2 := map[string]bool{"b": false, "a": true}
	fmt.Println(maps.Equal(m1, m2))
	words := []string{"apple", "kiwi", "pear"}
	fmt.Println(sort.SearchStrings(words, "kiwi"), sort.SearchStrings(words, "zz"))

	// Fprintf into an embedded strings.Builder
	var pb panelBuilder
	fmt.Fprintf(&pb, "%s=%d;", "x", 3)
	pb.marks++
	fmt.Println(pb.String(), pb.marks)

	// promoted Lock resolved at the shallowest depth; close vs Close
	c := &client{}
	c.Lock()
	c.n = 5
	c.Unlock()
	c.close("h1")
	c.Close()
	fmt.Println(c.n, c.handles, c.closed)

	// named chan type with methods
	p := make(pool, 1)
	p.put([]byte("hi"))
	p.put([]byte("dropped"))
	fmt.Println(string(p.get()), p.get() == nil)

	// struct key literal into an any map; named string concatenation
	fmt.Println(pick(ctxKey{}, "v"))
	l := label("lbl")
	fmt.Println(string(l) + "!")

	// go statement arguments are evaluated before the goroutine starts
	done := make(chan string)
	x := "before"
	go func(s string) { done <- s }(x)
	x = "after"
	fmt.Println(<-done, x)
	fmt.Println(strings.ToValidUTF8("a\xffb", "?"))
}
