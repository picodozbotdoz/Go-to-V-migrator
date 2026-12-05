// Yardstick "jsonl": the session-history path of one picoclaw turn. The
// gateway re-reads the session's JSONL file every turn (memory.read_messages)
// and decodes each line into a message with timestamps; that was ~40% of the
// per-reply instructions. Score: CPU ms.
package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"time"
)

type ToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Name     string `json:"name,omitempty"`
	Args     string `json:"arguments,omitempty"`
}

type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	CreatedAt  time.Time  `json:"created_at"`
	Meta       map[string]any `json:"meta,omitempty"`
}

func main() {
	var buf bytes.Buffer
	t0 := time.Date(2026, 12, 5, 4, 0, 0, 123456789, time.UTC)
	for i := 0; i < 200; i++ {
		m := Message{Role: "user", Content: fmt.Sprintf("bench message %d with some ordinary text, quotes \"x\" and a newline\n", i), CreatedAt: t0.Add(time.Duration(i) * time.Second)}
		if i%2 == 1 {
			m.Role = "assistant"
			m.Content = "Mock reply: ok. Here is a longer answer that looks like model output — with unicode é and more text."
			m.Meta = map[string]any{"model": "mock-1", "tokens": 42}
		}
		if i%10 == 3 {
			m.ToolCalls = []ToolCall{{ID: "call_1", Type: "function", Name: "read_file", Args: `{"path":"a.txt"}`}}
		}
		b, _ := json.Marshal(m)
		buf.Write(b)
		buf.WriteByte('\n')
	}
	data := buf.Bytes()
	total, chars := 0, 0
	var last time.Time
	for round := 0; round < 60; round++ {
		sc := bufio.NewScanner(bytes.NewReader(data))
		sc.Buffer(make([]byte, 1<<20), 1<<20)
		for sc.Scan() {
			var m Message
			if err := json.Unmarshal(sc.Bytes(), &m); err != nil {
				panic(err)
			}
			total++
			chars += len(m.Content) + len(m.ToolCalls)
			last = m.CreatedAt
		}
	}
	ts, _ := time.Parse(time.RFC3339Nano, "2026-12-05T04:03:20.5+02:00")
	fmt.Println(total, chars, last.Format(time.RFC3339Nano), ts.Format(time.RFC3339Nano), ts.Unix())
}
