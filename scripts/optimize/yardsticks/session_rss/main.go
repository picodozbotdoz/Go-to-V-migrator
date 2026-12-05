// Yardstick "session_rss": the memory shape of the gateway under load.
// About 10 MB of live pointer data stays reachable (the gateway's tools,
// config and caches), while every turn appends to a session JSONL log,
// re-reads and decodes the whole log several times (memory.read_messages via
// get_history, ensure_session_metadata, promote_alias_history) and encodes
// the history into an LLM request. The garbage per turn decides how far the
// GC heap grows above the live data. Score: peak RSS MB (yard.sh SCORE=rss).
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type ToolCall struct {
	ID   string `json:"id"`
	Type string `json:"type"`
	Name string `json:"name,omitempty"`
	Args string `json:"arguments,omitempty"`
}

type Message struct {
	Role       string         `json:"role"`
	Content    string         `json:"content"`
	ToolCalls  []ToolCall     `json:"tool_calls,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
	CreatedAt  time.Time      `json:"created_at"`
	Meta       map[string]any `json:"meta,omitempty"`
}

type Request struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Tools    []string  `json:"tools"`
}

type node struct {
	name  string
	tags  []string
	next  *node
	attrs map[string]string
}

func readAll(log []byte) []Message {
	var out []Message
	sc := bufio.NewScanner(bytes.NewReader(log))
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		var m Message
		if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
			panic(err)
		}
		out = append(out, m)
	}
	return out
}

func main() {
	// live pointer data
	live := map[string]*node{}
	var prev *node
	for i := 0; i < 40000; i++ {
		n := &node{name: fmt.Sprintf("tool-%d", i), tags: []string{"a", "b", fmt.Sprint(i % 7)}, next: prev,
			attrs: map[string]string{"desc": strings.Repeat("x", 40+i%30)}}
		live[n.name] = n
		prev = n
	}
	tools := []string{}
	for i := 0; i < 20; i++ {
		tools = append(tools, fmt.Sprintf(`{"name":"tool_%d","description":"%s"}`, i, strings.Repeat("d", 200)))
	}
	var log bytes.Buffer
	t0 := time.Date(2026, 12, 5, 4, 0, 0, 123456789, time.UTC)
	total, reqBytes := 0, 0
	for turn := 0; turn < 150; turn++ {
		for k := 0; k < 2; k++ {
			m := Message{Role: "user", Content: fmt.Sprintf("bench message %d with some ordinary text, quotes \"x\" and a newline\n", turn), CreatedAt: t0.Add(time.Duration(turn) * time.Second)}
			if k == 1 {
				m.Role = "assistant"
				m.Content = "Mock reply: ok. Here is a longer answer that looks like model output — with unicode é and more text."
				m.Meta = map[string]any{"model": "mock-1", "tokens": 42}
			}
			if turn%10 == 3 && k == 1 {
				m.ToolCalls = []ToolCall{{ID: "call_1", Type: "function", Name: "read_file", Args: `{"path":"a.txt"}`}}
			}
			b, _ := json.Marshal(m)
			log.Write(b)
			log.WriteByte('\n')
		}
		var hist []Message
		for r := 0; r < 4; r++ {
			hist = readAll(log.Bytes())
			total += len(hist)
		}
		req, _ := json.Marshal(Request{Model: "mock-1", Messages: hist, Tools: tools})
		reqBytes += len(req)
	}
	n := 0
	for p := prev; p != nil; p = p.next {
		n += len(p.tags) + len(p.attrs["desc"])
	}
	fmt.Println(total, reqBytes, len(live), n)
}
