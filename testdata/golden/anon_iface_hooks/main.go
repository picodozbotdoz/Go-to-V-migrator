package main

import (
	"fmt"

	"github.com/picodozbotdoz/go-to-v-migrator/testdata/golden/anon_iface_hooks/base"
	"github.com/picodozbotdoz/go-to-v-migrator/testdata/golden/anon_iface_hooks/impl"
)

func main() {
	l := &base.Log{}
	p := impl.New("pico")
	base.Wire(p, l)
	base.Wire(impl.Plain{}, l)
	p.Fire("hello")
	p.Fire("again")
	for _, s := range l.Lines {
		fmt.Println(s)
	}
}
