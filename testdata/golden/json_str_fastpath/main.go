// JSON string literals: the plain-ASCII fast path and every slow-path case
// (escapes, \u, surrogates, raw UTF-8, invalid UTF-8, control characters),
// decoding and encoding.
package main

import (
	"encoding/json"
	"fmt"
)

func main() {
	srcs := []string{
		`"plain ascii text"`,
		`""`,
		`"tab\there \"q\" back\\slash \/ \b\f\n\r"`,
		`"prefix then é raw"`,
		`"é中😀 \ud800 lone"`,
		"\"bad \xff utf8\"",
		"\"ctrl \x01 char\"",
		`"unterminated`,
		`"bad escape \q"`,
		`"<html> & 'quotes'"`,
	}
	for _, s := range srcs {
		var v string
		if err := json.Unmarshal([]byte(s), &v); err != nil {
			fmt.Printf("%q: error\n", s)
			continue
		}
		b, _ := json.Marshal(v)
		fmt.Printf("%q -> %q -> %s\n", s, v, b)
	}
	// U+2028 is escaped by the encoder (printed with %s: fmt's %q of U+2028
	// is a separate, known gap)
	ls, _ := json.Marshal("line\u2028sep\u2029end")
	fmt.Println(string(ls))
	var m map[string]any
	err := json.Unmarshal([]byte(`{"a":"x","b":["y","z\n"],"c":{"d":"é"}}`), &m)
	b, _ := json.Marshal(m)
	fmt.Println(err, string(b))
}
