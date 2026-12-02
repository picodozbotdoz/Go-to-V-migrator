package main

import (
	"encoding/json"
	"fmt"
)

// nested map elements make map[string]any a reference map
var nested = map[string]map[string]any{}

type T struct{}

func (T) Name() string { return "t" }
func (T) Params() map[string]any {
	return map[string]any{"type": "object"}
}

func schema(t T) map[string]any {
	return map[string]any{
		"type": "function",
		"function": map[string]any{
			"name":       t.Name(),
			"parameters": t.Params(),
		},
	}
}

func main() {
	s := schema(T{})
	fn, ok := s["function"].(map[string]any)
	fmt.Println(ok, len(fn))
	name, _ := fn["name"].(string)
	params, ok2 := fn["parameters"].(map[string]any)
	fmt.Println(name, ok2, params["type"])
	nested["x"] = s
	fmt.Println(len(nested))
	body := map[string]any{"tools": []any{s}, "n": 1}
	out, err := json.Marshal(body)
	fmt.Println(string(out), err)
}
