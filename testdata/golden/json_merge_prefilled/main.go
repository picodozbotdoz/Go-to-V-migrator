package main

import (
	"encoding/json"
	"fmt"
)

type Tool struct {
	Enabled bool   `json:"enabled"`
	Max     int    `json:"max"`
}
type Tools struct {
	ReadFile Tool `json:"read_file"`
	Exec     *Tool `json:"exec"`
	Names    map[string]Tool `json:"names"`
}
type Cfg struct {
	Name  string `json:"name"`
	Tools Tools  `json:"tools"`
	Model string `json:"model"`
}

func decodeAny(data []byte, target any) error {
	var raw any
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

func defaults() *Cfg {
	return &Cfg{Name: "def", Tools: Tools{ReadFile: Tool{Enabled: true, Max: 3}, Exec: &Tool{Enabled: true}}, Model: "m"}
}

func main() {
	d := defaults()
	var tmp Cfg
	if err := decodeAny([]byte(`{"name":"y"}`), &tmp); err != nil {
		fmt.Println(err)
	}
	if err := decodeAny([]byte(`{"name":"y"}`), d); err != nil {
		fmt.Println(err)
	}
	fmt.Println(tmp.Name, d.Name, d.Tools.ReadFile, *d.Tools.Exec, d.Model)

	c := &Cfg{Name: "def", Tools: Tools{ReadFile: Tool{Enabled: true, Max: 3}, Exec: &Tool{Enabled: true}, Names: map[string]Tool{"a": {Enabled: true}}}, Model: "m"}
	if err := json.Unmarshal([]byte(`{"name":"x","tools":{"names":{"b":{"max":2}}}}`), c); err != nil {
		fmt.Println(err)
	}
	fmt.Println(c.Name, c.Tools.ReadFile, *c.Tools.Exec, len(c.Tools.Names), c.Model)
	if err := json.Unmarshal([]byte(`{"tools":{"read_file":{"max":9}}}`), c); err != nil {
		fmt.Println(err)
	}
	fmt.Println(c.Name, c.Tools.ReadFile, *c.Tools.Exec, len(c.Tools.Names), c.Model)
}
