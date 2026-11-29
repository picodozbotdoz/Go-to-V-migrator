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
