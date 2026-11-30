// std4_regexp: regexp and regexp/syntax translated from Go's own source.
package main

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	reWord  = regexp.MustCompile(`\b(\w+)@(\w+)\.com\b`)
	reSpace = regexp.MustCompile(`\s+`)
	reNamed = regexp.MustCompile(`(?P<key>[a-z]+)=(?P<val>\d+)`)
)

func main() {
	s := "mail bob@example.com or alice@corp.com now"
	fmt.Println(reWord.MatchString(s))
	fmt.Println(reWord.FindString(s))
	fmt.Println(reWord.FindAllString(s, -1))
	fmt.Println(reWord.FindStringSubmatch(s))
	fmt.Println(reWord.FindAllStringSubmatchIndex(s, -1))
	fmt.Println(reWord.ReplaceAllString(s, "<$2:$1>"))
	fmt.Println(reSpace.Split("a  b \t c\nd", -1), len(reSpace.Split(" x ", -1)))
	fmt.Println(reSpace.ReplaceAllStringFunc("a  b", func(m string) string { return fmt.Sprint(len(m)) }))
	for _, m := range reNamed.FindAllStringSubmatch("a=1 bb=22 c=x", -1) {
		fmt.Println(m[reNamed.SubexpIndex("key")], m[reNamed.SubexpIndex("val")])
	}
	fmt.Println(reNamed.SubexpNames(), reNamed.NumSubexp(), reNamed.String())
	_, err := regexp.Compile(`a(b`)
	fmt.Println(err)
	fmt.Println(regexp.QuoteMeta("1+1=2?"), regexp.MustCompile(`(?i)HELLO`).MatchString("say hello"))
	re := regexp.MustCompile(`^(\d{4})-(\d{2})-(\d{2})$`)
	fmt.Println(re.ReplaceAllString("2026-11-30", "$3/$2/$1"), re.MatchString("2026-1-30"))
	fmt.Println(regexp.MustCompile(`[^a-z]+`).ReplaceAllLiteralString(strings.ToLower("Hello, World!"), "_"))
	ok, _ := regexp.MatchString(`^\p{L}+$`, "héllo")
	fmt.Println(ok, string(reWord.Find([]byte(s))))
}
