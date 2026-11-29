package main

import (
	"fmt"
	"sort"
	"strings"
	"unicode"
)

const text = `The quick brown fox jumps over the lazy dog.
The dog sleeps; the fox runs! Quick, quick.`

type WordCount struct {
	Word  string
	Count int
}

func words(s string) []string {
	var out []string
	var cur []rune
	for _, r := range s {
		if unicode.IsLetter(r) {
			cur = append(cur, unicode.ToLower(r))
		} else if len(cur) > 0 {
			out = append(out, string(cur))
			cur = cur[:0]
		}
	}
	if len(cur) > 0 {
		out = append(out, string(cur))
	}
	return out
}

func topN(ws []string, n int) []WordCount {
	counts := map[string]int{}
	for _, w := range ws {
		counts[w]++
	}
	var list []WordCount
	for w, c := range counts {
		list = append(list, WordCount{w, c})
	}
	sort.Slice(list, func(i, j int) bool {
		if list[i].Count != list[j].Count {
			return list[i].Count > list[j].Count
		}
		return list[i].Word < list[j].Word
	})
	if len(list) > n {
		list = list[:n]
	}
	return list
}

func caesar(s string, shift int) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune('a' + (r-'a'+rune(shift))%26)
		case r >= 'A' && r <= 'Z':
			b.WriteRune('A' + (r-'A'+rune(shift))%26)
		default:
			b.WriteRune(r)
		}
	}
	return b.String()
}

func isPalindrome(s string) bool {
	var rs []rune
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			rs = append(rs, r)
		}
	}
	for i := 0; i < len(rs)/2; i++ {
		if rs[i] != rs[len(rs)-1-i] {
			return false
		}
	}
	return true
}

func main() {
	ws := words(text)
	fmt.Println(len(ws), ws[:4])
	for _, wc := range topN(ws, 4) {
		fmt.Printf("%-6s %d\n", wc.Word, wc.Count)
	}
	enc := caesar("Hello, World!", 3)
	fmt.Println(enc, caesar(enc, 23))
	for _, s := range []string{"A man, a plan, a canal: Panama", "hello", "No 'x' in Nixon"} {
		fmt.Println(isPalindrome(s), s)
	}
	lines := strings.Split(text, "\n")
	for i, l := range lines {
		fmt.Printf("%d: %d chars, %d words\n", i+1, len(l), len(strings.Fields(l)))
	}
	fmt.Println(strings.Count(text, "the"), strings.Index(text, "fox"), strings.ReplaceAll("a-b-c", "-", "+"))
}
