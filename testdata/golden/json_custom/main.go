package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

type Level int

func (l Level) MarshalJSON() ([]byte, error) {
	names := []string{"low", "mid", "high"}
	if int(l) >= len(names) {
		return nil, errors.New("bad level")
	}
	return []byte(`"` + names[l] + `"`), nil
}

func (l *Level) UnmarshalJSON(b []byte) error {
	switch string(b) {
	case `"low"`:
		*l = 0
	case `"mid"`:
		*l = 1
	case `"high"`:
		*l = 2
	default:
		return fmt.Errorf("unknown level %s", b)
	}
	return nil
}

type Envelope struct {
	Type    string          `json:"type"`
	Payload json.RawMessage `json:"payload"`
}

type Text struct {
	Body  string `json:"body"`
	Level Level  `json:"level"`
}

type Image struct {
	URL    string `json:"url"`
	Width  int    `json:"width,omitzero"`
	Height int    `json:"height,omitempty"`
}

type Meta struct {
	Tags []string `json:"tags"`
}

type Item struct {
	*Meta
	Name    string    `json:"name"`
	When    time.Time `json:"when,omitzero"`
	Extra   any       `json:"extra,omitempty"`
	private int
}

func decode(raw string) (any, error) {
	var env Envelope
	if err := json.Unmarshal([]byte(raw), &env); err != nil {
		return nil, err
	}
	switch env.Type {
	case "text":
		var t Text
		if err := json.Unmarshal(env.Payload, &t); err != nil {
			return nil, err
		}
		return t, nil
	case "image":
		img := &Image{}
		if err := json.Unmarshal(env.Payload, img); err != nil {
			return nil, err
		}
		return *img, nil
	}
	return nil, fmt.Errorf("unknown type %q", env.Type)
}

func main() {
	for _, raw := range []string{
		`{"type":"text","payload":{"body":"hello","level":"high"}}`,
		`{"type":"image","payload":{"url":"http://x/y.png","width":0,"height":20}}`,
		`{"type":"text","payload":{"body":"x","level":"huge"}}`,
		`{"type":"video","payload":null}`,
	} {
		v, err := decode(raw)
		if err != nil {
			fmt.Println("error:", err)
			continue
		}
		b, _ := json.Marshal(v)
		fmt.Printf("%T %s\n", v, b)
	}

	_, err := json.Marshal(Text{Level: 7})
	fmt.Println(err)

	it := Item{Name: "n", Meta: &Meta{Tags: []string{"a"}}, Extra: map[string]any{"img": Image{URL: "u"}, "n": 3}}
	b, _ := json.Marshal(it)
	fmt.Println(string(b))
	b, _ = json.Marshal(Item{Name: "bare"})
	fmt.Println(string(b))
	var it2 Item
	json.Unmarshal([]byte(`{"name":"m","tags":["p","q"],"when":"2024-01-02T03:04:05Z"}`), &it2)
	fmt.Println(it2.Name, it2.Meta.Tags, it2.When.Format(time.DateOnly))

	// streaming decoder over several values
	dec := json.NewDecoder(strings.NewReader(`{"body":"one","level":"low"} {"body":"two","level":"mid"}
[1,2]`))
	for {
		var t Text
		if err := dec.Decode(&t); err != nil {
			if err == io.EOF {
				fmt.Println("eof")
			} else {
				fmt.Println("decode error:", err)
			}
			break
		}
		fmt.Println(t.Body, int(t.Level))
	}

	// anonymous structs and slices of maps
	resp := struct {
		Choices []map[string]any `json:"choices"`
		Usage   struct {
			Total int `json:"total_tokens"`
		} `json:"usage"`
	}{}
	err = json.Unmarshal([]byte(`{"choices":[{"message":{"role":"assistant","content":"hi"}}],"usage":{"total_tokens":12}}`), &resp)
	msg := resp.Choices[0]["message"].(map[string]any)
	fmt.Println(err, msg["content"], resp.Usage.Total)
	out, _ := json.Marshal(resp)
	fmt.Println(string(out))
}
