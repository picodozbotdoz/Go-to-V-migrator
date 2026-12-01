package main

import (
	"encoding/json"
	"fmt"
)

type A struct{ X int }
type B struct{ S string }

type handler func(raw []byte) (string, error)

func handlerFor[T, U any](h func(T) (U, error)) handler {
	return func(raw []byte) (string, error) {
		var in T
		var target any = &in
		if err := json.Unmarshal(raw, target); err != nil {
			return "", err
		}
		out, err := h(in)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("%v %v", in, out), nil
	}
}

func main() {
	ha := handlerFor(func(a A) (int, error) { return a.X * 2, nil })
	hb := handlerFor(func(b B) (string, error) { return "<" + b.S + ">", nil })
	for _, c := range []struct {
		h   handler
		raw string
	}{{ha, `{"X":21}`}, {hb, `{"S":"hi"}`}, {hb, `{"S":1}`}} {
		s, err := c.h([]byte(c.raw))
		fmt.Println(s, err)
	}
}
