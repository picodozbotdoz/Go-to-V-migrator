package impl

import "github.com/picodozbotdoz/go-to-v-migrator/testdata/golden/anon_iface_hooks/base"

type Pico struct {
	*base.Base
	name string
}

func New(name string) *Pico { return &Pico{Base: &base.Base{}, name: name} }

func (p *Pico) Name() string { return p.name }

type Plain struct{}

func (Plain) Name() string { return "plain" }
