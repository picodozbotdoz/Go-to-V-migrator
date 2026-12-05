// RFC 3339 parsing must accept and reject exactly what Go does, through the
// fast path (canonical form) and the general layout parser.
package main

import (
	"fmt"
	"time"
)

func main() {
	inputs := []string{
		"2026-12-05T04:03:20Z",
		"2026-12-05T04:03:20.5+02:00",
		"2026-12-05T04:03:20.123456789-07:30",
		"2026-12-05T23:59:59Z",
		"2024-02-29T00:00:00Z",
		"2026-12-05T03:99:00Z",
		"2026-12-05T03:00:60Z",
		"2026-12-05T03:00:61Z",
		"2026-12-05T24:00:00Z",
		"2026-13-05T03:00:00Z",
		"2026-00-05T03:00:00Z",
		"2026-02-30T03:00:00Z",
		"2023-02-29T03:00:00Z",
		"2026-12-00T03:00:00Z",
		"2026-12-05T03:00:00+24:00",
		"2026-12-05T03:00:00+23:60",
		"2026-12-05T03:00:00+99:00",
		"2026-12-05T03:00:00+05:30",
		"2026-12-05T03:00:00.Z",
		"2026-12-05T03:00:00",
		"2026-12-05 03:00:00Z",
		"2026-12-05T03:00:00z",
		"2026-12-05T3:00:00Z",
		"2026-12-05T03:00:00+0530",
		"2026-12-05T03:00:00Zjunk",
		"",
	}
	for _, layout := range []string{time.RFC3339, time.RFC3339Nano} {
		for _, s := range inputs {
			t, err := time.Parse(layout, s)
			if err != nil {
				fmt.Printf("%q: error\n", s)
				continue
			}
			_, off := t.Zone()
			fmt.Printf("%q: %d %d %s off=%d\n", s, t.Unix(), t.Nanosecond(), t.UTC().Format(time.RFC3339Nano), off)
		}
	}
}
