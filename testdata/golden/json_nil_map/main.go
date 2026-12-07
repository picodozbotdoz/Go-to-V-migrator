package main

import (
	"encoding/json"
	"fmt"
)

// Reasonix's replayableToolBatch: `{}` decodes to an empty but non-nil map,
// `null` leaves the map nil, and the code tells the two apart with == nil.
func objectArgs(s string) bool {
	var args map[string]json.RawMessage
	if json.Unmarshal([]byte(s), &args) != nil || args == nil {
		return false
	}
	return true
}

func main() {
	for _, s := range []string{`{}`, `null`, `{"a":1}`, `[1]`, ``} {
		fmt.Println(s, objectArgs(s))
	}
}
