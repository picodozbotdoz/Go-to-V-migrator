// Scans Go source with the translated go/scanner and go/token packages.
package main

import (
	"fmt"
	"go/scanner"
	"go/token"
)

const src = `package demo

import "fmt"

// Sum adds numbers.
func Sum(xs ...int) (total int) {
	for _, x := range xs {
		total += x << 1 &^ 0x3
	}
	s := "tab\there" + 'r' + 1.5e3
	return total // done
}
`

func main() {
	fset := token.NewFileSet()
	file := fset.AddFile("demo.go", fset.Base(), len(src))
	var s scanner.Scanner
	errs := 0
	s.Init(file, []byte(src), func(pos token.Position, msg string) { errs++ }, scanner.ScanComments)
	counts := map[string]int{}
	for {
		pos, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		p := fset.Position(pos)
		counts[tok.String()]++
		if tok.IsLiteral() || tok == token.COMMENT {
			fmt.Printf("%d:%d %s %q\n", p.Line, p.Column, tok, lit)
		} else if tok.IsKeyword() {
			fmt.Printf("%d:%d keyword %s\n", p.Line, p.Column, tok)
		} else {
			fmt.Printf("%d:%d %s prec=%d\n", p.Line, p.Column, tok, tok.Precedence())
		}
	}
	fmt.Println("lines:", file.LineCount(), "errors:", errs, "idents:", counts["IDENT"])
	fmt.Println(token.Lookup("func"), token.Lookup("foo"), token.IsExported("Sum"), token.IsIdentifier("2x"))
}
