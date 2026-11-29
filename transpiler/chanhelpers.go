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

// Select receive-arm parity, probed exhaustively on V 0.5.2 (final):
// V select recv arms accept only bare receives (`v := <-ch`, `v = <-ch`,
// `_ := <-ch`). The parser rejects every wrapper shape we could lower to —
// or-blocks inside an arm ("or block not allowed in `select` key"), comma-ok
// pairs ("only one expression allowed as `select` key") and helper calls
// ("select key: receive expression expected") — so a recv-arm counterpart
// of go2v_chsend is not expressible. Closed-channel behavior then splits by
// default-arm presence: with an `else`, closed recv arms are skipped even
// when buffered values remain (and the else does not pop them), while Go
// would fire the arm and drain; without an `else` (blocking or timeout
// form), closed recv arms fire like Go — buffered values pop in order and a
// closed+empty arm stays permanently ready binding the zero value — so the
// received VALUES match Go and only the comma-ok bit is unobtainable
// (`ch.closed` is true even when a buffered item was just delivered).
// Conclusion: Go's `case v, ok := <-ch:` is untranslatable to V select in
// general; translated programs needing comma-ok selects must be written
// with plain receives and or-blocks outside select.

// chSendHelper is emitted into each package that sends on a channel.
// V's send operator silently drops sends on closed channels while Go
// panics with "send on closed channel" (exit 1), and the divergence
// reaches stdout because Go never runs statements after the send.
// It lives in the using package rather than the go2v shim because V
// 0.5.2 miscompiles unrelated code in a build whenever the copied shim
// carries a chan-generic function that some program never instantiates.
const chSendHelper = `// go2v_chsend performs a Go channel send: ch <- v panics with
// "send on closed channel" when ch is closed (V's send operator would
// silently drop it, diverging from Go).
fn go2v_chsend[T](ch chan T, v T) {
	if ch.closed {
		panic('send on closed channel')
	}
	ch <- v
}
`

// ensureChSendHelper registers the send-on-closed helper in this package.
func (t *pkgT) ensureChSendHelper() {
	t.addHelper("chsend", chSendHelper)
}

// emitSend lowers a Go send statement through go2v_chsend, which restores
// Go's send-on-closed panic. Spawned-function bodies emit their sends
// through this same statement path, so go-routed channels are covered
// too. Select send arms cannot call helpers and stay inline; they remain
// divergent on closed channels.
func (t *pkgT) emitSend(s *ast.SendStmt) {
	t.ensureChSendHelper()
	t.p("go2v_chsend(%s, %s)", t.expr(s.Chan), t.expr(s.Value))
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
