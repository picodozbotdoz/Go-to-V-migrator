package main

import (
	"encoding/json"
	"fmt"
	"os"
	"time"
)

type Role string

type Tool struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Parameters  map[string]any `json:"parameters"`
}

type Message struct {
	Role      Role            `json:"role"`
	Content   string          `json:"content"`
	ToolCalls []ToolCall      `json:"tool_calls,omitempty"`
	Raw       json.RawMessage `json:"raw,omitempty"`
	Internal  string          `json:"-"`
	Score     float64         `json:"score"`
	Count     int64           `json:"count,string"`
}

type ToolCall struct {
	ID   string `json:"id"`
	Args *Args  `json:"args,omitempty"`
}

type Args struct {
	Path  string   `json:"path"`
	Lines []int    `json:"lines"`
	Flags []string `json:"flags,omitempty"`
}

type Base struct {
	ID      int       `json:"id"`
	Created time.Time `json:"created"`
}

type Config struct {
	Base
	Model    string            `json:"model"`
	Timeout  time.Duration     `json:"timeout"`
	Enabled  bool              `json:"enabled"`
	Headers  map[string]string `json:"headers,omitempty"`
	Fallback *Config           `json:"fallback,omitempty"`
	Untagged int
}

func main() {
	m := Message{Role: "assistant", Content: "hi <there> & \"you\"", Score: 0.5, Count: 42,
		ToolCalls: []ToolCall{{ID: "c1", Args: &Args{Path: "/tmp", Lines: []int{1, 2}}}, {ID: "c2"}},
		Raw:       json.RawMessage(`{"x": [1, 2]}`), Internal: "secret"}
	b, err := json.Marshal(m)
	fmt.Println(string(b), err)

	var back Message
	if err := json.Unmarshal(b, &back); err != nil {
		fmt.Println("error:", err)
	}
	fmt.Println(back.Role, back.Content, len(back.ToolCalls), back.ToolCalls[0].Args.Lines, back.ToolCalls[1].Args == nil, string(back.Raw), back.Count, back.Internal == "")

	t := Tool{Name: "read_file", Parameters: map[string]any{
		"type":     "object",
		"required": []any{"path"},
		"properties": map[string]any{
			"path": map[string]any{"type": "string", "maxLength": 4096},
		},
	}}
	out, _ := json.MarshalIndent(t, "", "  ")
	fmt.Println(string(out))

	c := Config{Base: Base{ID: 3, Created: time.Date(2024, 5, 6, 7, 8, 9, 0, time.UTC)}, Model: "gpt", Timeout: 30 * time.Second,
		Enabled: true, Headers: map[string]string{"b": "2", "a": "1"}, Fallback: &Config{Model: "small"}}
	cb, _ := json.Marshal(c)
	fmt.Println(string(cb))

	var c2 Config
	err = json.Unmarshal([]byte(`{"id": 9, "created": "2023-01-02T03:04:05Z", "MODEL": "big", "timeout": 1000, "enabled": true, "headers": {"k": "v"}, "fallback": {"model": "tiny"}, "extra": [1, {"a": null}], "Untagged": 5}`), &c2)
	fmt.Println(err, c2.ID, c2.Created.Year(), c2.Model, c2.Timeout, c2.Enabled, c2.Headers["k"], c2.Fallback.Model, c2.Untagged)

	// generic decoding into any
	var generic map[string]any
	json.Unmarshal([]byte(`{"n": 1.5, "s": "x", "b": false, "z": null, "arr": [1, "two"], "obj": {"k": 2}}`), &generic)
	fmt.Println(generic["n"], generic["s"], generic["b"], generic["z"], generic["arr"], generic["obj"])
	gb, _ := json.Marshal(generic)
	fmt.Println(string(gb))

	// errors
	var n int
	fmt.Println(json.Unmarshal([]byte(`"x"`), &n))
	fmt.Println(json.Unmarshal([]byte(`{"a":1,}`), &generic))
	fmt.Println(json.Unmarshal([]byte(``), &generic))
	var a Args
	err = json.Unmarshal([]byte(`{"path": 3, "lines": [1, 2]}`), &a)
	fmt.Println(err, a.Lines)
	var tc ToolCall
	fmt.Println(json.Unmarshal([]byte(`{"args": {"lines": ["x"]}}`), &tc))
	var small int8
	fmt.Println(json.Unmarshal([]byte(`300`), &small))

	// slices, maps of structs, Encoder
	list := []Args{{Path: "a"}, {Path: "b", Lines: []int{}}}
	lb, _ := json.Marshal(list)
	fmt.Println(string(lb))
	var list2 []Args
	json.Unmarshal(lb, &list2)
	fmt.Println(len(list2), list2[1].Path)
	byName := map[string]Args{"z": {Path: "zz"}, "a": {Path: "aa"}}
	mb, _ := json.Marshal(byName)
	fmt.Println(string(mb))
	ib, _ := json.Marshal(map[int]string{10: "ten", 9: "nine", 100: "hundred"})
	fmt.Println(string(ib))

	enc := json.NewEncoder(os.Stdout)
	enc.Encode(map[string]any{"ok": true, "items": []string{"x"}})
	enc.SetIndent("", "\t")
	enc.Encode(Args{Path: "p", Lines: []int{7}})
	fmt.Println(json.Valid([]byte(`{}`)), json.Valid([]byte(`{`)))
}
