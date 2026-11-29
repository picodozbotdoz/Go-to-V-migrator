package transpiler

import (
	"go/ast"
	"go/types"
)

// sendValue renders the value of a channel send (`ch <- v`). V's parser reads
// `ch <- a + b` as the send `ch <- a` followed by a leftover `+ b`, so any
// value that is not a plain identifier, dotted identifier or literal must be
// parenthesised.
func (t *pkgT) sendValue(e ast.Expr) string {
	s := t.expr(e)
	if !isIdentLike(s) {
		return "(" + s + ")"
	}
	return s
}

// emitSend lowers a Go send statement to the go2v.chsend runtime helper,
// which restores Go's send-on-closed-channel panic (V's send operator
// silently drops sends on closed channels). Spawned-function bodies emit
// their sends through this same statement path, so `go`-routed channels
// are covered too. Select send arms cannot call helpers and stay inline;
// they remain divergent on closed channels.
func (t *pkgT) emitSend(s *ast.SendStmt) {
	t.imports["go2v"] = true
	t.p("go2v.chsend(%s, %s)", t.expr(s.Chan), t.expr(s.Value))
}

// isPlainIdent reports whether s is a bare V identifier (no dots, no digits
// first), the only send value V select arms pass through unchanged.
func isPlainIdent(s string) bool {
	for i, r := range s {
		if r == '_' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (i > 0 && r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return s != ""
}

// selectSendValue renders the value of a select send arm. V 0.5.2 pushes
// garbage when the arm value is anything but a bare identifier, so other
// values are hoisted into a temporary declared just before the select; the
// caller emits the returned prologue first.
func (t *pkgT) selectSendValue(e ast.Expr) (prologue string, value string) {
	s := t.sendValue(e)
	if isPlainIdent(s) {
		return "", s
	}
	tmp := t.tmp("sv")
	return tmp + " := " + s, tmp
}

// emitGo lowers a Go `go f(args)` statement. V's `spawn` rejects calls with
// mutable non-reference arguments, so calls other than closure literals are
// routed through a capturing closure: the closure has no spawn-time arguments,
// and its captures give the spawned thread the argument values evaluated at
// the go statement, as Go does.
func (t *pkgT) emitGo(s *ast.GoStmt) {
	call := s.Call
	if _, isLit := ast.Unparen(call.Fun).(*ast.FuncLit); isLit {
		t.p("spawn %s", t.expr(call))
		return
	}
	caps := t.capturesOf(call)
	t.p("spawn fn %s() {", capList(caps))
	t.ind++
	if t.isResultCall(call) {
		sig := t.info.Types[ast.Unparen(call.Fun)].Type.Underlying().(*types.Signature)
		if z := t.resultZeros(sig); z != "" {
			t.p("_ := %s or { %s }", t.rawExpr(call), z)
		} else {
			t.p("%s or {}", t.rawExpr(call))
		}
	} else {
		t.p("%s", t.expr(call))
	}
	t.ind--
	t.p("}()")
}
