package main

import (
	"encoding/json"
	"fmt"
	"strings"
)

type Cfg struct {
	Name  string   `json:"name"`
	Port  int      `json:"port"`
	Tags  []string `json:"tags"`
	Inner *Inner   `json:"inner"`
}

type Inner struct {
	On bool `json:"on"`
}

type Other struct {
	X float64 `json:"x"`
}

func decodeStrict(data []byte, target any, label string) error {
	if err := json.Unmarshal(data, target); err != nil {
		return fmt.Errorf("%s: %w", label, err)
	}
	return nil
}

func load(data []byte, target any) error {
	return decodeStrict(data, target, "cfg")
}

func viaDecoder(s string, target any) error {
	return json.NewDecoder(strings.NewReader(s)).Decode(target)
}

func main() {
	var c Cfg
	err := load([]byte(`{"name":"pico","port":8080,"tags":["a","b"],"inner":{"on":true}}`), &c)
	fmt.Println(err, c.Name, c.Port, c.Tags, c.Inner.On)
	var o Other
	fmt.Println(load([]byte(`{"x":2.5}`), &o), o.X)
	fmt.Println(load([]byte(`{"x":`), &o) != nil)
	var o2 Other
	fmt.Println(viaDecoder(`{"x":1.25}`, &o2), o2.X)
}
