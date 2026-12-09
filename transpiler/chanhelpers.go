package transpiler

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// sendValue renders the value of a channel send (`ch <- v`). V's parser reads
// `ch <- a + b` as the send `ch <- a` followed by a leftover `+ b`, so any
// value that is not a plain identifier, dotted identifier or literal must be
// parenthesised.
func (t *pkgT) sendValue(e ast.Expr, ch ast.Expr) string {
	if ct, ok := t.typeOf(ch).Underlying().(*types.Chan); ok && types.IsInterface(ct.Elem()) && !types.Identical(ct.Elem(), t.typeOf(e)) {
		return t.valueExpr(e, ct.Elem(), false) // boxed into the element interface
	}
	if ct, ok := t.typeOf(ch).Underlying().(*types.Chan); ok && t.info.Types[e].IsNil() {
		return "(" + t.valueExpr(e, ct.Elem(), false) + ")" // typed nil
	}
	if t.derefdIdent(e) {
		// a *T param rendered `mut p T`: send its address
		return "unsafe { &" + t.expr(e) + " }"
	}
	s := t.expr(e)
	if !isIdentLike(s) {
		return "(" + s + ")"
	}
	if _, isPtr := t.typeOf(e).Underlying().(*types.Pointer); isPtr {
		if _, id := ast.Unparen(e).(*ast.Ident); id {
			return "unsafe { " + s + " }" // V: a pointer param "might refer to the stack"
		}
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
	go2v.sel_notify()
}
`

// ensureChSendHelper registers the send-on-closed helper in this package.
func (t *pkgT) ensureChSendHelper() {
	t.imports["go2v"] = true
	t.addHelper("chsend", chSendHelper)
}

// emitSend lowers a Go send statement through go2v_chsend, which restores
// Go's send-on-closed panic. Spawned-function bodies emit their sends
// through this same statement path, so go-routed channels are covered
// too. Select send arms cannot call helpers and stay inline; they remain
// divergent on closed channels.
func (t *pkgT) emitSend(s *ast.SendStmt) {
	ch := t.typeOf(s.Chan).Underlying().(*types.Chan)
	_, isPtr := ch.Elem().Underlying().(*types.Pointer)
	tps := map[*types.TypeParam]bool{}
	tparamsIn(ch.Elem(), tps)
	if isPtr || types.IsInterface(ch.Elem()) || len(tps) > 0 {
		// V generics turn chan &X into chan mut X, and reuse one
		// instance's interface cast for `ch <- v` in all: send inline
		c := t.expr(s.Chan)
		if !isIdentLike(c) {
			tmp := t.tmp("ch")
			t.pre = append(t.pre, tmp+" := "+c)
			c = tmp
		}
		v := t.valueExpr(s.Value, ch.Elem(), false)
		t.p("if %s.closed { panic('send on closed channel') }", c)
		t.p("%s <- %s", c, v)
		t.imports["go2v"] = true
		t.p("go2v.sel_notify()")
		return
	}
	t.ensureChSendHelper()
	t.p("go2v_chsend(%s, %s)", t.expr(s.Chan), t.valueExpr(s.Value, ch.Elem(), false))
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
func (t *pkgT) selectSendValue(e ast.Expr, ch ast.Expr) (prologue string, value string) {
	s := t.sendValue(e, ch)
	if isPlainIdent(s) {
		return "", s
	}
	tmp := t.tmp("sv")
	return tmp + " := " + s, tmp
}

// emitGo lowers a Go `go f(args)` statement to go2v.go_spawn(fn), which starts a
// green goroutine where go2v's scheduler is built in (gsched.c) and a V
// `spawn` thread elsewhere. A closure literal without arguments is passed
// as is; other calls are routed through a capturing closure: the closure
// has no arguments, and its captures give the goroutine the argument values
// evaluated at the go statement, as Go does.
func (t *pkgT) emitGo(s *ast.GoStmt) {
	call := s.Call
	t.imports["go2v"] = true
	if lit, isLit := ast.Unparen(call.Fun).(*ast.FuncLit); isLit && len(call.Args) == 0 && lit.Type.Results.NumFields() == 0 {
		t.p("go2v.go_spawn(%s)", t.expr(call.Fun))
		return
	}
	// Go evaluates call arguments at the go statement: bind calls among
	// them to temps first (`go p.Send(fn(err))` inside an or-block, where
	// V's err cannot be captured)
	if sig, ok := t.info.Types[ast.Unparen(call.Fun)].Type.(*types.Signature); ok && !call.Ellipsis.IsValid() {
		var nc *ast.CallExpr
		for i, a := range call.Args {
			ac, isCall := ast.Unparen(a).(*ast.CallExpr)
			if !isCall || t.info.Types[ac.Fun].IsType() || i >= sig.Params().Len() || (sig.Variadic() && i >= sig.Params().Len()-1) {
				continue
			}
			if nc == nil {
				c2 := *call
				c2.Args = append([]ast.Expr(nil), call.Args...)
				nc = &c2
				t.info.Types[nc] = t.info.Types[call]
			}
			pt := sig.Params().At(i).Type()
			tmp := t.tmp("garg")
			t.p("%s := %s", tmp, t.valueExpr(a, pt, false))
			id := t.synthIdent(tmp, pt)
			id.NamePos = call.Pos()
			nc.Args[i] = id
		}
		if nc != nil {
			call = nc
		}
	}
	caps := t.capturesOf(call)
	// interface-typed `mut` params are pointers to the caller's value in
	// C: the goroutine gets copies (Go evaluates arguments at go time)
	ren := map[string]string{}
	seen := map[types.Object]bool{}
	ast.Inspect(call, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		obj := t.info.Uses[id]
		if obj == nil || seen[obj] || !t.mutParam[obj] || !types.IsInterface(obj.Type()) {
			return true
		}
		seen[obj] = true
		nm := t.objName(obj)
		g := t.tmp("garg")
		t.p("mut %s := %s", g, nm)
		ren[nm] = g
		return true
	})
	for i, c := range caps {
		f := strings.Fields(c)
		if g, ok := ren[f[len(f)-1]]; ok {
			caps[i] = "mut " + g
		}
	}
	t.p("go2v.go_spawn(fn %s() {", capList(caps))
	t.ind++
	var line string
	if t.isResultCall(call) {
		sig := t.info.Types[ast.Unparen(call.Fun)].Type.Underlying().(*types.Signature)
		if z := t.resultZeros(sig); z != "" {
			line = fmt.Sprintf("_ := %s or { %s }", t.rawExpr(call), z)
		} else {
			line = t.rawExpr(call) + " or {}"
		}
	} else {
		line = t.expr(call)
	}
	for o, g := range ren {
		line = renameIdent(line, o, g)
	}
	t.p("%s", line)
	t.ind--
	t.p("})")
}

// selectNeedsPoll reports whether a select must be lowered through
// try_pop/try_push instead of V's native select: V's select skips closed
// receive arms when it has an `else` (Go fires them) and cannot express
// comma-ok receives at all.
func selectNeedsPoll(s *ast.SelectStmt) bool {
	for _, c := range s.Body.List {
		cc := c.(*ast.CommClause)
		switch comm := cc.Comm.(type) {
		case nil:
			return true
		case *ast.AssignStmt:
			if len(comm.Lhs) == 2 {
				return true
			}
		}
	}
	return false
}

// selRecv returns the channel operand of a select receive comm.
func selRecv(comm ast.Stmt) (ch ast.Expr, lhs []ast.Expr, tok token.Token) {
	switch c := comm.(type) {
	case *ast.ExprStmt:
		return ast.Unparen(c.X).(*ast.UnaryExpr).X, nil, token.ILLEGAL
	case *ast.AssignStmt:
		return ast.Unparen(c.Rhs[0]).(*ast.UnaryExpr).X, c.Lhs, c.Tok
	}
	return nil, nil, token.ILLEGAL
}

// emitPollSelect lowers a select through non-blocking channel operations,
// which reproduce Go's semantics exactly: every channel and send operand is
// evaluated once up front, arms are tried in source order (one valid Go
// schedule), a closed channel makes its receive arm ready with the zero
// value and ok=false, a send to a closed channel panics, and `default`
// runs only when no arm is ready. Without a default the attempts repeat,
// parked in go2v.sel_park (woken by channel sends and closes) between
// rounds, until an arm fires. Arm bodies run after the choice, in a dispatch chain whose `break` leaves
// the select like Go's.
func (t *pkgT) emitPollSelect(s *ast.SelectStmt) {
	sel := t.tmp("sel")
	t.p("mut %s := -1", sel)
	type arm struct {
		cc        *ast.CommClause
		ch, rv    string
		ok, sv    string
		send      bool
		lhs       []ast.Expr
		tok       token.Token
		isDefault bool
	}
	var arms []arm
	hasDefault := false
	for _, c := range s.Body.List {
		cc := c.(*ast.CommClause)
		a := arm{cc: cc}
		switch comm := cc.Comm.(type) {
		case nil:
			a.isDefault = true
			hasDefault = true
		case *ast.SendStmt:
			a.send = true
			a.ch = t.tmp("sc")
			t.p("%s := %s", a.ch, t.expr(comm.Chan))
			a.sv = t.tmp("sv")
			t.p("%s := %s", a.sv, t.sendValue(comm.Value, comm.Chan))
		default:
			ch, lhs, tok := selRecv(comm)
			a.ch, a.lhs, a.tok = t.tmp("sc"), lhs, tok
			t.p("%s := %s", a.ch, t.expr(ch))
			elem := t.typeOf(ch).Underlying().(*types.Chan).Elem()
			a.rv = t.tmp("rv")
			t.p("mut %s := %s", a.rv, t.zeroValue(elem))
			if len(lhs) == 2 {
				a.ok = t.tmp("rok")
				t.p("mut %s := false", a.ok)
			}
		}
		arms = append(arms, a)
	}
	t.imports["go2v"] = true
	blocking := !hasDefault
	hasSend := false
	for _, a := range arms {
		hasSend = hasSend || a.send
	}
	if blocking {
		t.p("mut %s_n := 0", sel)
		t.p("mut %s_w := go2v.SelWait{}", sel)
		t.p("for {")
		t.ind++
		t.p("%s_e := go2v.sel_epoch_now()", sel)
	}
	for i, a := range arms {
		switch {
		case a.isDefault:
		case a.send:
			t.p("if %s < 0 {", sel)
			t.ind++
			// explicit: V's own autoref of sv is wrong inside closures
			// that sit in struct literals (`&(voidptr)sv`) and for array
			// elements
			t.p("st := %s.try_push(&%s)", a.ch, a.sv)
			t.p("if st == .success { %s = %d; go2v.sel_notify() } else if st == .closed { panic('send on closed channel') }", sel, i)
			t.ind--
			t.p("}")
		default:
			t.p("if %s < 0 {", sel)
			t.ind++
			// via voidptr: V 0.5.3 derefs `mut rv` of a pointer element type
			t.p("st := go2v.chan_try_pop(voidptr(%s), voidptr(&%s))", a.ch, a.rv)
			if a.ok != "" {
				t.p("if st != .not_ready { %s = %d; %s = st == .success }", sel, i, a.ok)
			} else {
				t.p("if st != .not_ready { %s = %d }", sel, i)
			}
			t.ind--
			t.p("}")
		}
	}
	if blocking {
		t.p("if %s >= 0 { break }", sel)
		t.p("%s_n = go2v.sel_park(mut %s_w, %s_e, %s_n, %v)", sel, sel, sel, sel, hasSend)
		t.ind--
		t.p("}")
	} else {
		for i, a := range arms {
			if a.isDefault {
				t.p("if %s < 0 { %s = %d }", sel, sel, i)
			}
		}
	}
	t.withBreakWrapper(s.Body, func() {
		for i, a := range arms {
			kw := "} else if"
			if i == 0 {
				kw = "if"
			}
			if i == 0 {
				t.p("if %s == %d {", sel, i)
			} else {
				t.p("%s %s == %d {", kw, sel, i)
			}
			t.ind++
			if len(a.lhs) > 0 {
				vals := []string{a.rv, a.ok}
				if a.tok == token.DEFINE {
					t.predeclareBoxed(a.lhs)
				}
				for j, l := range a.lhs {
					if id, ok := l.(*ast.Ident); ok && id.Name == "_" {
						continue
					}
					if id, ok := l.(*ast.Ident); ok && a.tok == token.DEFINE && t.isNewDef(l) && !t.boxed[t.info.Defs[id]] {
						t.p("%s := %s", t.lhsName(l, true), vals[j])
					} else {
						v := vals[j]
						if j == 0 {
							if _, sl := t.typeOf(l).Underlying().(*types.Slice); sl {
								v = "unsafe { " + v + " }" // V rejects array = array
							}
						}
						t.p("%s = %s", t.lhsName(l, false), v)
					}
				}
			}
			t.stmtList(a.cc.Body)
			t.ind--
		}
		if len(arms) > 0 {
			t.p("}")
		}
	})
}

// openBreakWrapper opens `lbl: for {` around a switch or select whose body
// breaks out of it (V's `break` would leave the enclosing loop instead) and
// returns the function that closes it. Unlabeled continues inside the
// wrapper set a flag and break out; after the wrapper the flag continues
// the real loop, so the wrapper never swallows a Go `continue`.
func (t *pkgT) openBreakWrapper(body *ast.BlockStmt) func() {
	savedSw, savedCont := t.swBreak, t.swCont
	lbl := t.tmp("sw")
	cont := ""
	if hasLoopContinue(body) {
		cont = lbl + "_cont"
		t.p("mut %s := false", cont)
	}
	t.p("%s: for {", lbl)
	t.ind++
	t.swBreak, t.swCont = lbl, cont
	return func() {
		t.p("break")
		t.ind--
		t.p("}")
		t.swBreak, t.swCont = savedSw, savedCont
		if cont != "" {
			t.p("if %s {", cont)
			t.ind++
			if t.swCont != "" {
				t.p("%s = true", t.swCont)
				t.p("break %s", t.swBreak)
			} else {
				t.p("continue")
			}
			t.ind--
			t.p("}")
		}
	}
}

// withBreakWrapper runs emit inside a break wrapper when body needs one.
func (t *pkgT) withBreakWrapper(body *ast.BlockStmt, emit func()) {
	if switchHasBreak(body) {
		closeWrap := t.openBreakWrapper(body)
		emit()
		closeWrap()
		return
	}
	emit()
}

// hasLoopContinue reports whether body holds an unlabeled continue that
// targets a loop enclosing it.
func hasLoopContinue(b *ast.BlockStmt) bool {
	found := false
	ast.Inspect(b, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit, *ast.ForStmt, *ast.RangeStmt:
			return false
		case *ast.BranchStmt:
			if x.Tok == token.CONTINUE && x.Label == nil {
				found = true
			}
		}
		return true
	})
	return found
}

// emitLabeledOnce emits `lbl: for { stmt; break }` so a labeled break out
// of a switch or select works in V. Unlabeled continues inside reach the
// enclosing loop through a flag, as in openBreakWrapper.
func (t *pkgT) emitLabeledOnce(lbl string, st ast.Stmt) {
	savedSw, savedCont := t.swBreak, t.swCont
	cont := ""
	if hasLoopContinue(&ast.BlockStmt{List: []ast.Stmt{st}}) {
		cont = lbl + "_cont"
		t.p("mut %s := false", cont)
	}
	t.p("%s: for {", lbl)
	t.ind++
	t.swBreak, t.swCont = lbl, cont
	t.stmt(st)
	t.p("break")
	t.ind--
	t.p("}")
	t.swBreak, t.swCont = savedSw, savedCont
	if cont != "" {
		t.p("if %s {", cont)
		t.ind++
		if t.swCont != "" {
			t.p("%s = true", t.swCont)
			t.p("break %s", t.swBreak)
		} else {
			t.p("continue")
		}
		t.ind--
		t.p("}")
	}
}
