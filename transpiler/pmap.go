package transpiler

import (
	"go/ast"
	"go/types"
)

// Maps keyed by pointers or interfaces.
//
// V map keys must be strings, numbers or voidptr, so such Go maps become
// &go2v.PMap[K, V], which keys entries by identity (go2v.ikey) and keeps the
// original keys for ranging. All map operations on them are method calls.

func isPMap(tt types.Type) (*types.Map, bool) {
	if tt == nil {
		return nil, false
	}
	m, ok := tt.Underlying().(*types.Map)
	if !ok {
		return nil, false
	}
	switch m.Key().Underlying().(type) {
	case *types.Pointer, *types.Interface:
		return m, true
	}
	return nil, false
}

func (t *pkgT) pmapArgs(m *types.Map) string {
	return "[" + t.vType(m.Key()) + ", " + t.elemType(m.Elem()) + "]"
}

func (t *pkgT) pmapType(m *types.Map) string {
	t.imports["go2v"] = true
	return "&go2v.PMap" + t.pmapArgs(m)
}

func (t *pkgT) pmapNew(m *types.Map) string {
	t.imports["go2v"] = true
	return "go2v.new_pmap" + t.pmapArgs(m) + "()"
}

// pmapIndex renders an rvalue m[k].
func (t *pkgT) pmapIndex(x *ast.IndexExpr, m *types.Map) string {
	return t.expr(x.X) + ".get(" + t.valueExpr(x.Index, m.Key(), false) + ", " + t.zeroValue(m.Elem()) + ")"
}

// pmapStore renders m[k] = val, reporting false when l is not a PMap index.
func (t *pkgT) pmapStore(l ast.Expr, val string) bool {
	ix, ok := ast.Unparen(l).(*ast.IndexExpr)
	if !ok {
		return false
	}
	m, ok := isPMap(t.typeOf(ix.X))
	if !ok {
		return false
	}
	t.p("%s.set(%s, %s)", t.expr(ix.X), t.valueExpr(ix.Index, m.Key(), false), val)
	return true
}

// pmapMethodFunc names the free function standing in for method m when its
// receiver is a named map type represented as a PMap.
func (t *pkgT) pmapMethodFunc(m *types.Func) (string, bool) {
	sig := m.Type().(*types.Signature)
	if sig.Recv() == nil {
		return "", false
	}
	named, ok := derefType(sig.Recv().Type()).(*types.Named)
	if !ok {
		return "", false
	}
	if _, ok := isPMap(named); !ok {
		return "", false
	}
	return snake(named.Obj().Name()) + "_" + t.objName(m), true
}

// pmapMethodCall renders a call of a method of a named PMap type.
func (t *pkgT) pmapMethodCall(c *ast.CallExpr, sel *ast.SelectorExpr, s *types.Selection) (string, bool) {
	m, ok := s.Obj().(*types.Func)
	if !ok {
		return "", false
	}
	fname, ok := t.pmapMethodFunc(m)
	if !ok {
		return "", false
	}
	if m.Pkg() != t.pkg {
		fname = t.modRef(m.Pkg()) + "." + fname
	}
	recv := t.expr(sel.X)
	if a := t.args(c, m.Type().(*types.Signature)); a != "" {
		recv += ", " + a
	}
	return fname + "(" + recv + ")", true
}
