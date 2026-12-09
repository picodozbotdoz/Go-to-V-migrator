package transpiler

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"strings"
)

// Partial results: Go functions may return a value together with a
// non-nil error (io.ReadFull's short count, ReadString's last line at
// EOF). A V result holds one or the other, so such returns emit
// go2v.partial([v...], err): an error wrapper carrying the values. Call sites
// whose callee may return one unwrap it (go2v.partial_val/partial_err), and
// propagation strips it so an explicit `return 0, err` stays zero. Only
// (values..., error) signatures whose values are basic or slices take part.

// partialShimFuncs are shim functions that can return partial results.
var partialShimFuncs = map[string]bool{
	"io.ReadFull":    true,
	"io.ReadAtLeast": true,
	"io.ReadAll":     true,
	"io.Copy":        true,
	"io.CopyN":       true,
}

// partialSig reports whether sig is (T..., error) with values that can
// carry a partial result.
func partialSig(sig *types.Signature) bool {
	if sig == nil {
		return false
	}
	r := sig.Results()
	if r.Len() < 2 || !isErrorType(r.At(r.Len()-1).Type()) {
		return false
	}
	for i := 0; i < r.Len()-1; i++ {
		if !partialValueType(r.At(i).Type()) {
			return false
		}
	}
	return true
}

// partialWrap renders go2v.partial over the V result values vs.
func (t *pkgT) partialWrap(sig *types.Signature, vs []string, err string) string {
	t.imports["go2v"] = true
	var boxed []string
	for i, v := range vs {
		tt := sig.Results().At(i).Type()
		if b, ok := tt.Underlying().(*types.Basic); ok && b.Info()&types.IsString == 0 {
			v = t.vType(tt) + "(" + v + ")"
		}
		boxed = append(boxed, "go2v.pany("+v+")")
	}
	if isIdentLike(err) && strings.Contains(err, ".") {
		err = "IError(" + err + ")" // V 0.5.3 keeps a stale narrowing of an error field
	}
	return "go2v.partial([" + strings.Join(boxed, ", ") + "], " + err + ")"
}

// partialZeros is the or-block value list that unwraps carried values.
func (t *pkgT) partialZeros(sig *types.Signature) string {
	t.imports["go2v"] = true
	r := sig.Results()
	var zs []string
	for i := 0; i < r.Len()-1; i++ {
		if r.Len() > 2 && isErrorType(r.At(i).Type()) {
			zs = append(zs, "go2v.ErrV{}")
			continue
		}
		zs = append(zs, fmt.Sprintf("go2v.partial_val(err, %d, %s)", i, t.zeroValue(r.At(i).Type())))
	}
	return strings.Join(zs, ", ")
}

// partialValueType: unnamed basic and slice types (V aliases of named
// ones box badly into Any).
func partialValueType(tt types.Type) bool {
	switch u := tt.(type) {
	case *types.Basic:
		return u.Info()&types.IsUntyped == 0
	case *types.Slice:
		return true
	}
	return false
}

// mayPartial reports whether call can return a partial result.
func (t *pkgT) mayPartial(call ast.Expr) bool {
	c, isCall := ast.Unparen(call).(*ast.CallExpr)
	if !isCall {
		return false
	}
	tv, okT := t.info.Types[c.Fun]
	if !okT || tv.IsType() {
		return false
	}
	sig, _ := tv.Type.Underlying().(*types.Signature)
	if !partialSig(sig) {
		return false
	}
	var fn *types.Func
	switch f := ast.Unparen(c.Fun).(type) {
	case *ast.Ident:
		fn, _ = t.info.Uses[f].(*types.Func)
	case *ast.SelectorExpr:
		if s := t.info.Selections[f]; s != nil {
			fn, _ = s.Obj().(*types.Func)
			if types.IsInterface(s.Recv()) {
				return true // any implementer may
			}
		} else {
			fn, _ = t.info.Uses[f.Sel].(*types.Func)
		}
	case *ast.IndexExpr, *ast.IndexListExpr:
		return false // generic instantiation: no partial tracking
	}
	if fn == nil {
		return true // function value
	}
	if fn.Pkg() == nil {
		return false
	}
	path := fn.Pkg().Path()
	if t.isTranslated(path) {
		return t.prog.partialFunc(fn.Origin())
	}
	if t.isShim(path) {
		return partialShimFuncs[path+"."+fn.Name()]
	}
	return false
}

// partialFunc reports whether translated fn has a return statement that
// pairs a possibly non-zero value with a possibly non-nil error.
func (p *Program) partialFunc(fn *types.Func) bool {
	if p.partialFuncs == nil {
		p.partialFuncs = map[*types.Func]bool{}
		for _, pk := range p.Pkgs {
			if pk.Mode != modeTranslate || pk.Info == nil {
				continue
			}
			for _, f := range pk.Files {
				for _, d := range f.Decls {
					fd, isFn := d.(*ast.FuncDecl)
					if !isFn || fd.Body == nil {
						continue
					}
					obj, _ := pk.Info.Defs[fd.Name].(*types.Func)
					if obj == nil {
						continue
					}
					if sig, _ := obj.Type().(*types.Signature); partialSig(sig) && hasPartialReturn(pk.Info, fd.Body, sig.Results().At(0).Name() != "") {
						p.partialFuncs[obj] = true
					}
				}
			}
		}
	}
	return p.partialFuncs[fn]
}

// hasPartialReturn scans body (not nested function literals) for a
// partial return; with named results a bare return counts.
func hasPartialReturn(info *types.Info, body *ast.BlockStmt, named bool) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		switch s := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			if (len(s.Results) == 0 && named) || (len(s.Results) >= 2 && isPartialReturn(info, s.Results)) {
				found = true
			}
		}
		return true
	})
	return found
}

// isPartialReturn: `return v..., err` where some v may be non-zero and
// err non-nil.
func isPartialReturn(info *types.Info, results []ast.Expr) bool {
	err := results[len(results)-1]
	if id, ok := ast.Unparen(err).(*ast.Ident); ok && id.Name == "nil" {
		return false
	}
	for _, v := range results[:len(results)-1] {
		if !isZeroExpr(info, v) {
			return true
		}
	}
	return false
}

func isZeroExpr(info *types.Info, e ast.Expr) bool {
	e = ast.Unparen(e)
	if id, ok := e.(*ast.Ident); ok && id.Name == "nil" {
		return true
	}
	if tv, ok := info.Types[e]; ok && tv.Value != nil {
		switch tv.Value.Kind() {
		case constant.Int, constant.Float:
			return constant.Sign(tv.Value) == 0
		case constant.String:
			return constant.StringVal(tv.Value) == ""
		case constant.Bool:
			return !constant.BoolVal(tv.Value)
		}
	}
	if cl, ok := e.(*ast.CompositeLit); ok && len(cl.Elts) == 0 {
		return true
	}
	return false
}
