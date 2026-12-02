package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"sync"
)

var bufPool = sync.Pool{New: func() any { return bytes.NewBuffer(make([]byte, 0, 100)) }}

type W struct{ prefix string }

func (w W) Write(p []byte) (n int, err error) {
	buf := bufPool.Get().(*bytes.Buffer)
	defer func() {
		buf.Reset()
		bufPool.Put(buf)
	}()
	var evt map[string]interface{}
	d := json.NewDecoder(bytes.NewReader(p))
	d.UseNumber()
	if err := d.Decode(&evt); err != nil {
		return 0, fmt.Errorf("cannot decode event: %s", err)
	}
	keys := make([]string, 0, len(evt))
	for k := range evt {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(buf, "%s=%v(%T) ", k, evt[k], evt[k])
	}
	fmt.Println(w.prefix + buf.String())
	if inner, ok := evt["m"].(map[string]interface{}); ok {
		fmt.Println("inner", len(inner), inner["a"])
	}
	if l, ok := evt["l"].([]interface{}); ok {
		fmt.Println("list", len(l), l)
	}
	return len(p), nil
}

// nested map elements make map[string]interface{} a reference map
var nested = map[string]map[string]interface{}{}

func drop(m map[string]interface{}, k string) { delete(m, k) }

func nilMap(data string) {
	var m map[string]interface{}
	fmt.Println(m == nil)
	if err := json.Unmarshal([]byte(data), &m); err != nil {
		fmt.Println(err)
	}
	fmt.Println(m == nil, len(m), m["k"])
	var m2 map[string]interface{}
	d := json.NewDecoder(bytes.NewReader([]byte(data)))
	d.UseNumber()
	_ = d.Decode(&m2)
	fmt.Println(m2 == nil, m2["k"])
	drop(m2, "k")
	fmt.Println(len(m2))
	nested["x"] = m2
	fmt.Println(len(nested))
}

func main() {
	nilMap(`{"k":7}`)
	nilMap(`null`)
	w := W{prefix: "> "}
	w.Write([]byte(`{"level":"warn","time":"18:46","n":3,"f":1.5,"ok":true,"m":{"a":1},"l":[1,"x"],"z":null}` + "\n"))
	_, err := w.Write([]byte(`{bad`))
	fmt.Println(err)
}
