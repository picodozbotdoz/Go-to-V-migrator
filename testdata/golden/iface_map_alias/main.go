package main

import (
	"fmt"
	"sort"
)

// A tree of map[string]any built through aliases taken out of interfaces
// (the shape of BurntSushi/toml's parser).
type parser struct {
	mapping map[string]any
	context []string
}

func (p *parser) setValue(key string, value any) {
	hash := p.mapping
	for _, k := range p.context {
		tmp, ok := hash[k]
		if !ok {
			panic("context not established: " + k)
		}
		switch t := tmp.(type) {
		case []map[string]any:
			hash = t[len(t)-1]
		case map[string]any:
			hash = t
		}
	}
	hash[key] = value
}

func dump(m map[string]any, ind string) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if sub, ok := m[k].(map[string]any); ok {
			fmt.Println(ind + k + ":")
			dump(sub, ind+"  ")
			continue
		}
		fmt.Printf("%s%s = %v\n", ind, k, m[k])
	}
}

func main() {
	p := &parser{mapping: map[string]any{}}
	p.setValue("title", "t")
	p.setValue("sub", map[string]any{})
	p.context = []string{"sub"}
	p.setValue("name", "s")
	p.setValue("deep", map[string]any{})
	p.context = []string{"sub", "deep"}
	p.setValue("x", 1)
	m := p.mapping["sub"].(map[string]any)
	delete(m, "name")
	dump(p.mapping, "")
}
