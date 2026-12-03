package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

type Fn struct {
	Name      string `json:"name,omitempty"`
	Arguments string `json:"arguments,omitempty"`
}

type Extra struct {
	Expl string `json:"tool_feedback_explanation,omitempty"`
}

type Call struct {
	ID    string `json:"id,omitempty"`
	Type  string `json:"type,omitempty"`
	Func  *Fn    `json:"function,omitempty"`
	Extra *Extra `json:"extra_content,omitempty"`
}

type Msg struct {
	Type    string         `json:"type"`
	Payload map[string]any `json:"payload,omitempty"`
}

func parse(raw string) ([]Call, bool) {
	var cs []Call
	if err := json.Unmarshal([]byte(raw), &cs); err != nil || len(cs) == 0 {
		return nil, false
	}
	return cs, true
}

func main() {
	payload := map[string]any{"content": "", "kind": "tool_calls"}
	if cs, ok := parse(`[{"id":"call_1","type":"function","function":{"name":"read_file","arguments":"{}"},"extra_content":{"tool_feedback_explanation":"x"}}]`); ok {
		payload["tool_calls"] = cs
	}
	m := Msg{Type: "message.create", Payload: payload}
	var sb strings.Builder
	err := json.NewEncoder(&sb).Encode(m)
	fmt.Printf("%q %v\n", sb.String(), err)
	b, err := json.Marshal(m)
	fmt.Println(string(b), err)
	json.NewEncoder(os.Stdout).Encode(payload["tool_calls"])
	var none []Call
	b, _ = json.Marshal(map[string]any{"nil": none, "byName": map[string]Fn{"b": {Name: "b"}, "a": {Name: "a"}}, "ptr": &Fn{Name: "p"}})
	fmt.Println(string(b))
}
