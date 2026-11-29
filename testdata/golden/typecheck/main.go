// Type-check Go source with go/types and report what it finds.
package main

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"go/types"
	"sort"
)

const src = `package p

type Shape interface{ Area() float64 }

type Rect struct{ W, H float64 }

func (r Rect) Area() float64 { return r.W * r.H }

const N = 1 << 10

var shapes = []Shape{Rect{1, 2}, &Rect{3, 4}}

func Total() (sum float64) {
	for _, s := range shapes {
		sum += s.Area()
	}
	return
}

func Map[T, U any](xs []T, f func(T) U) []U {
	var out []U
	for _, x := range xs {
		out = append(out, f(x))
	}
	return out
}

var lens = Map([]string{"a", "bb"}, func(s string) int { return len(s) })
`

const bad = `package q

func f() int {
	var x string = 1
	return y
}
`

func check(name, code string) (*types.Package, *types.Info, []string) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, name+".go", code, 0)
	if err != nil {
		panic(err)
	}
	var errs []string
	conf := types.Config{Error: func(err error) { errs = append(errs, err.Error()) }}
	info := &types.Info{Defs: map[*ast.Ident]types.Object{}, Types: map[ast.Expr]types.TypeAndValue{}}
	// NewChecker instead of conf.Check: the package must survive type
	// errors, and translated (T, error) results cannot carry both
	pkg := types.NewPackage(name, name)
	_ = types.NewChecker(&conf, fset, pkg, info).Files([]*ast.File{f})
	return pkg, info, errs
}

func main() {
	pkg, info, errs := check("p", src)
	fmt.Println(pkg.Name(), len(errs))
	scope := pkg.Scope()
	for _, n := range scope.Names() {
		obj := scope.Lookup(n)
		fmt.Printf("%s: %s\n", n, obj.Type())
	}
	rect := scope.Lookup("Rect").Type()
	shape := scope.Lookup("Shape").Type().Underlying().(*types.Interface)
	fmt.Println(types.Implements(rect, shape), types.Implements(types.NewPointer(rect), shape))
	fmt.Println(scope.Lookup("N").(*types.Const).Val())
	var defs []string
	for id, obj := range info.Defs {
		if obj != nil {
			if _, ok := obj.(*types.Var); ok {
				defs = append(defs, id.Name+" "+obj.Type().String())
			}
		}
	}
	sort.Strings(defs)
	fmt.Println(defs)
	_, _, errs = check("q", bad)
	for _, e := range errs {
		fmt.Println(e)
	}
}
