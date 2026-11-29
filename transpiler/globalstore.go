package transpiler

import (
	"go/ast"
	"go/types"
)

// Cross-module writes to exported package variables. V forbids pub globals,
// so go2v gives every exported __global a pub accessor pair (emitted next to
// the declaration in emitGlobalVar):
//
//	pub fn go2v_g_<name>() T       { return <name> }
//	pub fn go2v_g_<name>_set(v T)  { <name> = v }
//
// Reads are routed through the getter in expr.go's reference rendering;
// assignments go through globalStore here (the analogue of pmapStore).

// foreignGlobalObj reports whether e is a reference to another package's
// exported package-level variable that go2v gave an accessor pair, and
// returns that variable.
func (t *pkgT) foreignGlobalObj(e ast.Expr) (*types.Var, bool) {
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		v, ok := t.info.Uses[x].(*types.Var)
		if ok && v.Pkg() != nil && v.Pkg() != t.pkg && v.Parent() == v.Pkg().Scope() && t.prog.globalFns[v] {
			return v, true
		}
	case *ast.SelectorExpr:
		id, ok := x.X.(*ast.Ident)
		if !ok {
			return nil, false
		}
		if _, ok := t.info.Uses[id].(*types.PkgName); !ok {
			return nil, false
		}
		v, ok := t.info.Uses[x.Sel].(*types.Var)
		if ok && t.prog.globalFns[v] {
			return v, true
		}
	}
	return nil, false
}

// globalStore renders a store to a foreign exported global through its
// setter, reporting false when l is not one. val is the complete V
// expression to store; compound assignments pass "<getter> + (<rhs>)".
func (t *pkgT) globalStore(l ast.Expr, val string) bool {
	v, ok := t.foreignGlobalObj(l)
	if !ok {
		return false
	}
	t.p("%s.go2v_g_%s_set(%s)", t.modRef(v.Pkg()), t.objName(v), val)
	return true
}

// anyForeignGlobal reports whether any target of a parallel assignment is a
// foreign exported global (such targets must store sequentially).
func (t *pkgT) anyForeignGlobal(lhs []ast.Expr) bool {
	for _, l := range lhs {
		if _, ok := t.foreignGlobalObj(l); ok {
			return true
		}
	}
	return false
}
