package main

import (
	"fmt"
	"reflect"
)

type Secret struct{ v string }

func (s *Secret) String() string { return "***" + s.v }

type Box struct{ items []string }

func (b Box) Collect() []string { return b.items }
func (b Box) Pair() (int, string) { return len(b.items), "n" }

func main() {
	s := Secret{v: "k"}
	ptr := reflect.New(reflect.TypeOf(s))
	ptr.Elem().Set(reflect.ValueOf(s))
	r := ptr.MethodByName("String").Call(nil)
	fmt.Println(len(r), r[0].String())
	b := reflect.ValueOf(Box{items: []string{"a", "b"}})
	if m := b.MethodByName("Collect"); m.IsValid() {
		res := m.Call(nil)
		if vals, ok := res[0].Interface().([]string); ok {
			fmt.Println(vals)
		}
	}
	p := b.MethodByName("Pair").Call(nil)
	fmt.Println(p[0].Int(), p[1].String())
	fmt.Println(b.MethodByName("Missing").IsValid())
}
