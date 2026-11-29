package transpiler

import (
	"go/ast"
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
