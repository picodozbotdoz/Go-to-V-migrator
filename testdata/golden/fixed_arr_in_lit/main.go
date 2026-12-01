// Fixed-array struct fields inside enclosing literals (unicode.CaseRange
// tables) and next to closures (tidwall/pretty Style).
package main

import "fmt"

type CaseRange struct {
	Lo, Hi uint32
	Delta  [3]rune
}

var turkish = []CaseRange{
	{0x0049, 0x0049, [3]rune{0, 0x131 - 0x49, 0}},
	{0x0069, 0x0069, [3]rune{0x130 - 0x69, 0, 0x130 - 0x69}},
}

type Style struct {
	Key    [2]string
	Append func(dst []byte, c byte) []byte
}

var terminal = &Style{
	Key:    [2]string{"\x1b[1m", "\x1b[0m"},
	Append: func(dst []byte, c byte) []byte { return append(dst, c) },
}

func main() {
	local := []CaseRange{{1, 2, [3]rune{3, 4, 5}}}
	fmt.Println(turkish[0].Delta[1], turkish[1].Delta[2], local[0].Delta)
	fmt.Println(len(terminal.Key[0]), string(terminal.Append(nil, 'x')))
}
