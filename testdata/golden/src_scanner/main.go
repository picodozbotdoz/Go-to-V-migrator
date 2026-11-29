// Exercises the translated text/scanner package: token loop, positions,
// modes, comments, numbers, strings, escapes and custom whitespace.
package main

import (
	"fmt"
	"strings"
	"text/scanner"
)

func tokenNames(src string, mode uint) {
	var s scanner.Scanner
	s.Init(strings.NewReader(src))
	s.Mode = mode
	toks := 0
	for {
		tok := s.Scan()
		if tok == scanner.EOF {
			break
		}
		name := scanner.TokenString(tok)
		text := s.TokenText()
		pos := s.Position
		fmt.Printf("%d %s %q @%d:%d:%d\n", tok, name, text, pos.Offset, pos.Line, pos.Column)
		toks++
		if toks > 40 {
			fmt.Println("...too many tokens")
			break
		}
	}
}

func main() {
	// full Go token set with positions and comments skipped (GoTokens default)
	tokenNames("alpha beta_2\n42 0x1f 1.5e3\n"+
		"'x' \"str\\n\" `raw`\n"+
		"// line comment\n"+
		"/* block\ncomment */ tail\n", scanner.GoTokens)

	fmt.Println("---idents only---")
	tokenNames("foo 12 bar-3", scanner.ScanIdents)

	fmt.Println("---ints only---")
	tokenNames("x=42, y=0b101 07 1.5", scanner.ScanInts)

	fmt.Println("---comments kept---")
	tokenNames("a // hey\n/*b*/ c\n", scanner.ScanComments)

	fmt.Println("---custom whitespace: keep spaces---")
	var s scanner.Scanner
	s.Init(strings.NewReader("a b\tc"))
	s.Mode = scanner.ScanIdents
	s.Whitespace = 1 << '\t'
	for {
		tok := s.Scan()
		if tok == scanner.EOF {
			break
		}
		fmt.Println(scanner.TokenString(tok), fmt.Sprintf("%q", s.TokenText()))
	}

	fmt.Println("---Next/Peek---")
	s.Init(strings.NewReader("hi"))
	fmt.Println(s.Peek(), s.Next(), s.Next(), s.Peek())
	fmt.Println(scanner.TokenString(s.Next()))

	fmt.Println("---Position.IsValid / Position.String---")
	var p scanner.Position
	fmt.Println(p.IsValid(), p.String(), p.Line)
	p = scanner.Position{Filename: "f.txt", Line: 3, Column: 7}
	fmt.Println(p.IsValid(), p.String())
	p2 := scanner.Position{Line: 1, Column: 1}
	fmt.Println(p2.String())

	fmt.Println("---TokenString of characters---")
	fmt.Println(scanner.TokenString('a'), scanner.TokenString('%'), scanner.TokenString(scanner.EOF))

	fmt.Println("---error counting (NUL and bad escapes)---")
	s.Init(strings.NewReader("\"a\\qb\" x\x00y"))
	s.Mode = scanner.GoTokens
	var msgs []string
	s.Error = func(sc *scanner.Scanner, msg string) {
		msgs = append(msgs, sc.Pos().String()+" "+msg)
	}
	for {
		tok := s.Scan()
		if tok == scanner.EOF {
			break
		}
		fmt.Println(scanner.TokenString(tok), fmt.Sprintf("%q", s.TokenText()), "errors:", s.ErrorCount)
	}
	for _, m := range msgs {
		fmt.Println("err:", m)
	}
	fmt.Println("final errors:", s.ErrorCount)

	fmt.Println("---Error callback reports---")
	s.Init(strings.NewReader("\"a\\qb\" x\x00y 1x 09"))
	s.Mode = scanner.GoTokens
	msgs = nil
	s.Error = func(sc *scanner.Scanner, msg string) {
		msgs = append(msgs, sc.Pos().String()+" "+msg)
	}
	for {
		tok := s.Scan()
		if tok == scanner.EOF {
			break
		}
		_ = tok
	}
	for _, m := range msgs {
		fmt.Println("err:", m)
	}
	fmt.Println("callback errors:", s.ErrorCount)

	fmt.Println("---IsIdentRune---")
	s.Init(strings.NewReader("a1 b-c _d"))
	s.Mode = scanner.ScanIdents
	s.IsIdentRune = func(ch rune, i int) bool {
		return ch >= 'a' && ch <= 'z' || ch == '-'
	}
	for {
		tok := s.Scan()
		if tok == scanner.EOF {
			break
		}
		fmt.Println(scanner.TokenString(tok), fmt.Sprintf("%q", s.TokenText()))
	}

	fmt.Println("---number scanning details---")
	s.Init(strings.NewReader("0x1p-2 1_000 0o17 1e+x 3."))
	s.Mode = scanner.ScanFloats | scanner.ScanInts
	msgs = nil
	s.Error = func(sc *scanner.Scanner, msg string) {
		msgs = append(msgs, sc.Pos().String()+" "+msg)
	}
	for {
		tok := s.Scan()
		if tok == scanner.EOF {
			break
		}
		fmt.Println(scanner.TokenString(tok), fmt.Sprintf("%q", s.TokenText()), "errors:", s.ErrorCount)
	}
	for _, m := range msgs {
		fmt.Println("err:", m)
	}
	fmt.Println("final errors:", s.ErrorCount)

	fmt.Println("---Error callback on numbers---")
	s.Init(strings.NewReader("1e+x 09 1_0"))
	s.Mode = scanner.ScanFloats | scanner.ScanInts
	msgs = nil
	s.Error = func(sc *scanner.Scanner, msg string) {
		msgs = append(msgs, sc.Pos().String()+" "+msg)
	}
	for {
		tok := s.Scan()
		if tok == scanner.EOF {
			break
		}
		_ = tok
	}
	for _, m := range msgs {
		fmt.Println("err:", m)
	}
	fmt.Println("callback errors:", s.ErrorCount)
}
