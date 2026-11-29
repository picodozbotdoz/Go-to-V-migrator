// Parses Go source with the translated go/parser and walks the AST.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"strings"
)

const src = `package demo

import "fmt"

type Point struct {
	X, Y int
	tag  string
}

// Dist returns the squared distance.
func (p *Point) Dist(q Point) int {
	dx, dy := p.X-q.X, p.Y-q.Y
	return dx*dx + dy*dy
}

func main() {
	pts := []Point{{1, 2, "a"}, {4, 6, "b"}}
	for i, p := range pts {
		if i > 0 {
			fmt.Println(p.Dist(pts[i-1]))
		}
	}
	switch n := len(pts); {
	case n > 1:
		fmt.Println("many")
	default:
		fmt.Println("few")
	}
}
`

func main() {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, "demo.go", src, parser.ParseComments)
	if err != nil {
		fmt.Println("error:", err)
		return
	}
	fmt.Println("package", f.Name.Name, "decls", len(f.Decls), "comments", len(f.Comments))
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.GenDecl:
			fmt.Println("gen", d.Tok, len(d.Specs))
		case *ast.FuncDecl:
			recv := ""
			if d.Recv != nil {
				recv = " (method)"
			}
			fmt.Printf("func %s%s params=%d at %s\n", d.Name.Name, recv, d.Type.Params.NumFields(), fset.Position(d.Pos()))
		}
	}
	counts := map[string]int{}
	depth, maxDepth := 0, 0
	ast.Inspect(f, func(n ast.Node) bool {
		if n == nil {
			depth--
			return false
		}
		depth++
		if depth > maxDepth {
			maxDepth = depth
		}
		name := fmt.Sprintf("%T", n)
		counts[strings.TrimPrefix(name, "*ast.")]++
		if id, ok := n.(*ast.Ident); ok && ast.IsExported(id.Name) {
			counts["exported"]++
		}
		return true
	})
	for _, k := range []string{"Ident", "BinaryExpr", "CallExpr", "SelectorExpr", "CompositeLit", "RangeStmt", "SwitchStmt", "CaseClause", "exported"} {
		fmt.Println(k, counts[k])
	}
	fmt.Println("max depth", maxDepth)
	_, err = parser.ParseFile(fset, "bad.go", "package x\nfunc (", 0)
	fmt.Println("bad:", err != nil)
}
