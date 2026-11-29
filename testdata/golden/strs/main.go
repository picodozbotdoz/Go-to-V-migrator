package main

import (
	"fmt"
	"strconv"
	"strings"
)

func reverse(s string) string {
	rs := []rune(s)
	for i, j := 0, len(rs)-1; i < j; i, j = i+1, j-1 {
		rs[i], rs[j] = rs[j], rs[i]
	}
	return string(rs)
}

func main() {
	s := "Hello, World"
	fmt.Println(len(s), s[0], s[7:], strings.ToUpper(s), strings.ToLower(s))
	fmt.Println(strings.Contains(s, "World"), strings.HasPrefix(s, "He"), strings.HasSuffix(s, "x"))
	fmt.Println(strings.Index(s, "o"), strings.LastIndex(s, "o"), strings.Index(s, "z"))
	parts := strings.Split("a,b,c", ",")
	fmt.Println(parts, len(parts), strings.Join(parts, "-"))
	fmt.Println(strings.Repeat("ab", 3), strings.TrimSpace("  pad  "), strings.Replace("aaa", "a", "b", -1))
	fmt.Println(strings.Fields(" x  y z "), strings.TrimPrefix("prefix-body", "prefix-"), strings.TrimSuffix("a.go", ".go"))
	var sb strings.Builder
	for i := 0; i < 3; i++ {
		sb.WriteString("n")
		sb.WriteString(strconv.Itoa(i))
	}
	fmt.Println(sb.String())
	n, err := strconv.Atoi("123")
	fmt.Println(n+1, err)
	_, err = strconv.Atoi("abc")
	fmt.Println(err != nil)
	for i, r := range "héllo" {
		fmt.Print(i, ":", string(r), " ")
	}
	fmt.Println()
	fmt.Println(reverse("stressed"))
	b := []byte("abc")
	b[0] = 'X'
	fmt.Println(string(b), b)
	msg := fmt.Sprintf("%s has %d items costing %.2f", "cart", 3, 9.5)
	fmt.Println(msg)
	fmt.Println("multi\tline\\" + `raw $x 'q'`)
	c := s[0]
	if c >= 'A' && c <= 'Z' {
		fmt.Println("upper", string(c))
	}
}
