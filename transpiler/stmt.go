package transpiler

import (
	"bytes"
	"go/ast"
	"go/token"
	"go/types"
	"regexp"
	"strings"
	"unicode/utf8"
)

func decodeRune(s string) (rune, int) { return utf8.DecodeRuneInString(s) }

func (t *pkgT) stmtList(list []ast.Stmt) {
	for i := 0; i < len(list); i++ {
		s := list[i]
		if t.consumed[s] {
			continue
		}
		if ls, ok := s.(*ast.LabeledStmt); ok {
			if obj, ok2 := t.redoAt(list, i); ok2 {
				// Go jumps backward to the label; V's goto misjumps across
				// blocks, so run [i..end] as a labeled loop: falling in
				// enters it, each goto becomes `continue label` (labeled, so
				// switch-lowering pseudo-loops cannot capture it).
				vlbl := t.objName(obj)
				t.p("%s: for {", vlbl)
				t.ind++
				saved := t.redoVLabel
				t.redoVLabel = vlbl
				t.redoWrapped = true
				t.stmt(ls.Stmt)
				for _, rs := range list[i+1:] {
					if t.consumed[rs] {
						continue
					}
					t.stmt(rs)
				}
				t.redoVLabel = saved
				t.ind--
				t.p("}")
				return
			}
		}
		t.stmt(s)
		if _, ret := s.(*ast.ReturnStmt); ret {
			// skip dead code up to the next label: V reads a bare
			// `return` followed by `goto x` as returning that expression
			for i+1 < len(list) {
				if _, lb := list[i+1].(*ast.LabeledStmt); lb {
					break
				}
				i++
			}
		}
	}
}

func (t *pkgT) block(list []ast.Stmt) {
	t.ind++
	t.stmtList(list)
	t.ind--
}

// redoAt reports whether the LabeledStmt at list[i] is the target of backward
// gotos later in the same list, in a shape that can safely become a
// `for { ... continue ... }` wrapper: every goto to the label lies outside
// any loop, no other labels/gotos or labeled branches are involved, and the
// list ends in a return so the loop cannot fall off its end.
func (t *pkgT) redoAt(list []ast.Stmt, i int) (types.Object, bool) {
	ls, ok := list[i].(*ast.LabeledStmt)
	if !ok {
		return nil, false
	}
	obj := t.info.Defs[ls.Label]
	if obj == nil {
		return nil, false
	}
	if !terminates(list[i:]) {
		// the wrapper loop must not fall off its end
		return nil, false
	}
	if len(t.gotosTo(list, 0, i, obj)) > 0 {
		return nil, false
	}
	sites := t.gotosTo(list, i, len(list), obj)
	if len(sites) == 0 {
		return nil, false
	}
	if !t.redoSafeStmts(list[i:], obj) {
		return nil, false
	}
	return obj, true
}

// gotosTo collects GotoStmts targeting obj within list[lo:hi].
func (t *pkgT) gotosTo(list []ast.Stmt, lo, hi int, obj types.Object) []*ast.BranchStmt {
	var out []*ast.BranchStmt
	for k := lo; k < hi; k++ {
		ast.Inspect(list[k], func(n ast.Node) bool {
			if g, ok := n.(*ast.BranchStmt); ok && g.Tok == token.GOTO && g.Label != nil && t.objName(t.info.Uses[g.Label]) == t.objName(obj) {
				out = append(out, g)
			}
			return true
		})
	}
	return out
}

// redoSafeStmts checks the region that will become the wrapper loop body:
// no goto may sit inside a loop (V's continue would bind to that loop
// instead), no goto may leave for another label, and no labeled break or
// continue may appear (the wrapper would capture it).
func (t *pkgT) redoSafeStmts(list []ast.Stmt, obj types.Object) bool {
	var walkStmt func(s ast.Stmt, inLoop bool) bool
	var walkStmts func(list []ast.Stmt, inLoop bool) bool
	walkStmts = func(list []ast.Stmt, inLoop bool) bool {
		for _, s := range list {
			if !walkStmt(s, inLoop) {
				return false
			}
		}
		return true
	}
	walkStmt = func(s ast.Stmt, inLoop bool) bool {
		switch st := s.(type) {
		case *ast.BranchStmt:
			if st.Tok == token.GOTO {
				// a goto inside a loop would re-bind V's continue to that
				// loop; gotos to other labels are not handled here
				used := t.info.Uses[st.Label]
				return !inLoop && used != nil && t.objName(used) == t.objName(obj)
			}
			if st.Tok == token.FALLTHROUGH {
				return true
			}
			// labeled break/continue would mis-bind; unlabeled ones outside
			// an inner loop would bind to the wrapper loop
			return st.Label == nil && inLoop
		case *ast.LabeledStmt:
			return walkStmt(st.Stmt, inLoop)
		case *ast.BlockStmt:
			return walkStmts(st.List, inLoop)
		case *ast.IfStmt:
			return walkStmts(st.Body.List, inLoop) && (st.Else == nil || walkStmt(st.Else, inLoop))
		case *ast.ForStmt:
			return walkStmts(st.Body.List, true)
		case *ast.RangeStmt:
			return walkStmts(st.Body.List, true)
		case *ast.SwitchStmt:
			for _, c := range st.Body.List {
				if cc, ok := c.(*ast.CaseClause); ok && !walkStmts(cc.Body, inLoop) {
					return false
				}
			}
			return true
		case *ast.TypeSwitchStmt:
			for _, c := range st.Body.List {
				if cc, ok := c.(*ast.CaseClause); ok && !walkStmts(cc.Body, inLoop) {
					return false
				}
			}
			return true
		case *ast.SelectStmt:
			for _, c := range st.Body.List {
				if cc, ok := c.(*ast.CommClause); ok && !walkStmts(cc.Body, inLoop) {
					return false
				}
			}
			return true
		}
		return true
	}
	return walkStmts(list, false)
}

func (t *pkgT) stmt(s ast.Stmt) {
	switch s := s.(type) {
	case *ast.ExprStmt:
		t.emitExprStmt(s.X)
	case *ast.AssignStmt:
		if t.droppedShimFieldAssign(s) {
			return
		}
		t.emitAssign(s)
	case *ast.IncDecStmt:
		if se, ok := ast.Unparen(s.X).(*ast.StarExpr); ok {
			// *p++: V would read *(p++)
			t.lvalue = true
			x := t.expr(se.X)
			t.lvalue = false
			t.p("unsafe { (*%s)%s }", x, s.Tok.String())
			return
		}
		if ix, ok := ast.Unparen(s.X).(*ast.IndexExpr); ok {
			if _, pm := t.isPMap(t.typeOf(ix.X)); pm {
				op := "+"
				if s.Tok.String() == "--" {
					op = "-"
				}
				t.pmapStore(ix, t.expr(ix)+" "+op+" 1")
				return
			}
		}
		if _, ok := t.foreignGlobalObj(s.X); ok {
			op := "+"
			if s.Tok.String() == "--" {
				op = "-"
			}
			t.globalStore(s.X, t.expr(s.X)+" "+op+" 1")
			return
		}
		x := t.expr(s.X)
		if strings.HasPrefix(x, "&") {
			// `&T(p).f--` parses as an expression statement in V
			t.p("%s %s= 1", x, s.Tok.String()[:1])
			return
		}
		t.p("%s%s", x, s.Tok.String())
	case *ast.DeclStmt:
		t.emitGenDecl(s.Decl.(*ast.GenDecl), false)
	case *ast.ReturnStmt:
		t.emitReturn(s)
	case *ast.IfStmt:
		t.emitIf(s, false)
	case *ast.ForStmt:
		t.emitFor(s, "")
	case *ast.RangeStmt:
		t.emitRange(s, "")
	case *ast.BlockStmt:
		t.p("{")
		t.block(s.List)
		t.p("}")
	case *ast.SwitchStmt:
		t.emitSwitch(s)
	case *ast.TypeSwitchStmt:
		t.emitTypeSwitch(s)
	case *ast.BranchStmt:
		lbl := ""
		if s.Label != nil {
			lbl = " " + t.objName(t.info.Uses[s.Label])
		}
		switch s.Tok {
		case token.BREAK:
			if s.Label == nil && t.swBreak != "" {
				t.p("break %s", t.swBreak)
				return
			}
			t.p("break%s", lbl)
		case token.CONTINUE:
			if s.Label == nil && t.swCont != "" {
				// leave the break wrapper; the code after it continues
				t.p("%s = true", t.swCont)
				t.p("break %s", t.swBreak)
				return
			}
			t.p("continue%s", lbl)
		case token.GOTO:
			if t.redoVLabel != "" && lbl == " "+t.redoVLabel {
				t.p("continue %s", t.redoVLabel) // re-enter the wrapper loop
				return
			}
			t.warn(s, "goto may miscompile in V (backward jumps and jumps over declarations are broken)")
			t.p("goto%s", lbl)
		case token.FALLTHROUGH:
			t.warn(s, "fallthrough not supported here")
		}
	case *ast.LabeledStmt:
		lbl := t.objName(t.info.Defs[s.Label])
		switch inner := s.Stmt.(type) {
		case *ast.ForStmt:
			t.emitFor(inner, lbl)
		case *ast.RangeStmt:
			t.emitRange(inner, lbl)
		case *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
			// V labels only loops: `break L` out of a labeled switch leaves
			// a one-pass loop carrying the label
			t.emitLabeledOnce(lbl, s.Stmt)
		default:
			t.p("%s:", lbl)
			t.stmt(s.Stmt)
		}
	case *ast.DeferStmt:
		t.emitDefer(s)
	case *ast.GoStmt:
		t.emitGo(s)
	case *ast.SendStmt:
		t.emitSend(s)
	case *ast.EmptyStmt:
	case *ast.SelectStmt:
		t.emitSelect(s)
		if selectTerminates(s) {
			// Go: a select whose every arm terminates ends the block; V
			// would report a missing return
			t.p("panic('unreachable')")
		}
	default:
		t.warn(s, "unsupported statement %T", s)
		t.p("// UNSUPPORTED %T", s)
	}
}

// ---- expression statements ----

func (t *pkgT) emitExprStmt(e ast.Expr) {
	if t.isResultCall(e) {
		sig := t.info.Types[ast.Unparen(e).(*ast.CallExpr).Fun].Type.Underlying().(*types.Signature)
		zeros := t.resultZeros(sig)
		if zeros == "" {
			t.p("%s or {}", t.rawExpr(e))
		} else {
			t.p("_ := %s or { %s }", t.stripTemplateOr(t.rawExpr(e)), zeros)
		}
		return
	}
	if u, ok := ast.Unparen(e).(*ast.UnaryExpr); ok && u.Op == token.ARROW {
		// a bare channel receive used as a statement: V requires the value
		// to be used, so bind it to a throwaway
		t.p("_ := %s", t.expr(e))
		return
	}
	x := t.expr(e)
	if isIdentLike(x) && !strings.HasSuffix(x, ")") {
		// a call lowered to a value (errors.As -> its ok temp): V rejects
		// an unused expression
		t.p("_ = %s", x)
		return
	}
	t.p("%s", x)
}

func (t *pkgT) resultZeros(sig *types.Signature) string {
	r := sig.Results()
	var zs []string
	for i := 0; i < r.Len()-1; i++ {
		if r.Len() > 2 && isErrorType(r.At(i).Type()) {
			t.imports["go2v"] = true
			zs = append(zs, "go2v.ErrV{}") // see resultString
			continue
		}
		zs = append(zs, t.zeroValue(r.At(i).Type()))
	}
	return strings.Join(zs, ", ")
}

// ---- assignment ----

func (t *pkgT) isNewDef(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	if !ok {
		return false
	}
	obj, def := t.info.Defs[id]
	if def && t.boxDeclared[obj] {
		return false
	}
	return def && id.Name != "_"
}

func (t *pkgT) lhsName(e ast.Expr, define bool) string {
	if id, ok := e.(*ast.Ident); ok {
		if id.Name == "_" {
			return "_"
		}
		obj := t.info.Defs[id]
		if obj == nil {
			obj = t.info.Uses[id]
		}
		if define && t.isNewDef(e) {
			return t.mutKw(obj) + t.objName(obj)
		}
		return t.expr(e)
	}
	return t.lvalueExpr(e)
}

// lvalueExpr renders an assignment target.
func (t *pkgT) lvalueExpr(e ast.Expr) string {
	saved := t.lvalue
	t.lvalue = true
	s := t.expr(e)
	t.lvalue = saved
	return s
}

func (t *pkgT) emitAssign(s *ast.AssignStmt) {
	if pat := t.patterns[s]; pat != nil {
		t.emitPattern(pat)
		return
	}
	define := s.Tok == token.DEFINE
	if s.Tok == token.ASSIGN && len(s.Rhs) == 1 && len(s.Lhs) == 1 {
		_, ls := ast.Unparen(s.Lhs[0]).(*ast.StarExpr)
		_, rs := ast.Unparen(s.Rhs[0]).(*ast.StarExpr)
		if ls && rs {
			t.derefStructCopy = true
			defer func() { t.derefStructCopy = false }()
		}
	}
	if define && len(s.Rhs) == 1 && len(s.Lhs) == 1 {
		if st, star := ast.Unparen(s.Rhs[0]).(*ast.StarExpr); star {
			t.derefCopy = true
			defer func() { t.derefCopy = false }()
			if id, ok := ast.Unparen(st.X).(*ast.Ident); ok {
				if v, ok := t.info.Uses[id].(*types.Var); ok && t.mutParam[v] && !t.copyParm[v] {
					// x := *p of a `mut p T` param: V types p as &T, so a
					// plain copy would alias the caller's struct
					t.derefStructCopy = true
					defer func() { t.derefStructCopy = false }()
				}
			}
		}
	}
	if len(s.Rhs) == 1 && t.allBlankIdents(s.Lhs) {
		if c, ok := ast.Unparen(s.Rhs[0]).(*ast.CallExpr); ok {
			if tv, ok := t.info.Types[c.Fun]; !ok || !tv.IsType() {
				// _, _ = f(): a call statement (mapped methods such as
				// strings.Builder.write_rune return nothing in V)
				if id, ok := ast.Unparen(c.Fun).(*ast.Ident); ok {
					if b, ok := t.info.Uses[id].(*types.Builtin); ok && b.Name() == "append" {
						t.p("_ = %s", t.expr(c)) // _ = append(dst[:0], x...)
						return
					}
				}
				t.emitExprStmt(c)
				return
			}
		}
	}
	if t.emitBufWriteAssign(s, define) {
		return
	}
	// result call with error
	if len(s.Rhs) == 1 && len(s.Lhs) >= 1 && t.isResultCall(s.Rhs[0]) {
		t.emitResultAssign(s.Lhs, s.Rhs[0], define)
		return
	}
	// comma-ok forms
	if len(s.Lhs) == 2 && len(s.Rhs) == 1 {
		switch r := ast.Unparen(s.Rhs[0]).(type) {
		case *ast.IndexExpr:
			t.emitCommaOkMap(s, r, define)
			return
		case *ast.TypeAssertExpr:
			t.emitCommaOkAssert(s, r, define)
			return
		case *ast.UnaryExpr:
			if r.Op == token.ARROW {
				t.emitCommaOkRecv(s, r, define)
				return
			}
		}
	}
	switch s.Tok {
	case token.DEFINE, token.ASSIGN:
		if len(s.Lhs) == 1 && len(s.Rhs) == 1 {
			// x = append(x, ...)
			if !define && t.emitAppendAssign(s.Lhs[0], s.Rhs[0]) {
				return
			}
			// x = x[:n] — Go may extend the slice within its cap; V cannot
			// slice beyond len, so grow explicitly first
			if !define {
				if sl, ok := ast.Unparen(s.Rhs[0]).(*ast.SliceExpr); ok && sl.High != nil && t.isSelfReslice(s.Lhs[0], sl.X) {
					t.emitSelfReslice(s.Lhs[0], sl)
					return
				}
			}
			lt := t.typeOf(s.Lhs[0])
			if define {
				obj := t.info.Defs[s.Lhs[0].(*ast.Ident)]
				if obj == nil {
					obj = t.info.Uses[s.Lhs[0].(*ast.Ident)]
					if obj != nil && !t.isNewDef(s.Lhs[0]) {
						t.p("%s = %s", t.expr(s.Lhs[0]), t.valueExpr(s.Rhs[0], obj.Type(), true))
						return
					}
				}
				if obj == nil {
					t.p("_ = %s", t.expr(s.Rhs[0]))
					return
				}
				if isErrorType(obj.Type()) && !t.errVar[obj] {
					t.p("_ = %s", t.expr(s.Rhs[0]))
					return
				}
				val := t.castIfNeeded(t.valueExpr(s.Rhs[0], obj.Type(), t.mut[obj]), obj.Type())
				if _, isSt := obj.Type().Underlying().(*types.Struct); isSt && t.mut[obj] && !strings.HasPrefix(val, "unsafe {") {
					if _, isID := ast.Unparen(s.Rhs[0]).(*ast.Ident); isID {
						val = "unsafe { " + stripUnsafe(val) + " }" // a mutable copy of a struct whose pointers alias (Go shallow copy)
					}
				}
				if _, isMap := obj.Type().Underlying().(*types.Map); isMap && !strings.HasPrefix(val, "unsafe {") {
					if _, isSel := ast.Unparen(s.Rhs[0]).(*ast.SelectorExpr); isSel {
						if _, pm := t.isPMap(obj.Type()); !pm {
							val = "unsafe { " + stripUnsafe(val) + " }" // Go map values alias; V refuses to copy a mut field's map
						}
					}
				}
				_, star := ast.Unparen(s.Rhs[0]).(*ast.StarExpr)
				_, ptrIdent := ast.Unparen(s.Rhs[0]).(*ast.Ident)
				ptrIdent = ptrIdent && t.isPtrExpr(s.Rhs[0])
				if (star || ptrIdent) && (t.mut[obj] || t.boxed[obj]) && !strings.HasPrefix(val, "unsafe {") {
					skipWrap := false
					if se, ok := ast.Unparen(s.Rhs[0]).(*ast.StarExpr); ok {
						if id, ok2 := ast.Unparen(se.X).(*ast.Ident); ok2 {
							if u := t.info.Uses[id]; u != nil && t.derefdVal[u] {
								skipWrap = true // V mut value receiver: *s is a plain read
							}
						}
					}
					if ptrIdent && t.derefdIdent(s.Rhs[0]) && val == t.expr(s.Rhs[0]) {
						// a := p for a `mut p T` param: V 0.5.3 copies the value
						val = "unsafe { &" + val + " }"
						skipWrap = true
					}
					if !skipWrap {
						val = "unsafe { " + stripUnsafe(val) + " }" // mutable copy of a pointee
					}
				}
				if _, isPtr := obj.Type().Underlying().(*types.Pointer); (isPtr || isMapType(obj.Type())) && t.mut[obj] && !strings.HasPrefix(val, "unsafe {") && !strings.Contains(val, " or {") && !strings.HasSuffix(val, "!") {
					wrap := false
					switch r := ast.Unparen(s.Rhs[0]).(type) {
					case *ast.CallExpr:
						if isMapType(obj.Type()) {
							// V 0.5.3: a map returned by a generic call over an
							// immutable map param "aliases mutable data"
							fe := ast.Unparen(r.Fun)
							if ix, ok := fe.(*ast.IndexExpr); ok {
								fe = ix.X
							} else if ix, ok := fe.(*ast.IndexListExpr); ok {
								fe = ix.X
							}
							if id := selIdent(fe); id != nil {
								_, wrap = t.info.Instances[id]
							}
							break
						}
						// (method calls only: V 0.5.3 miscompiles a package
						// call with an interface cast inside unsafe {})
						if sel, ok := ast.Unparen(r.Fun).(*ast.SelectorExpr); ok {
							_, wrap = t.info.Selections[sel]
						}
					case *ast.IndexExpr:
						wrap = isMapType(t.typeOf(r.X))
					}
					if wrap {
						// V 0.5.3: writing through a pointer read from an
						// immutable map or receiver "aliases mutable data"
						val = "unsafe { " + val + " }"
					}
				}
				if boxReadRe.MatchString(val) {
					val = "(" + val + ")" // V 0.5.3: `x := box.v` captured by a closure is typed int
				}
				t.p("%s", t.defineLine(obj, val))
				return
			}
			if id, ok := s.Lhs[0].(*ast.Ident); ok && id.Name == "_" {
				t.p("_ = %s", t.expr(s.Rhs[0]))
				return
			}
			if _, isPtr := lt.Underlying().(*types.Pointer); isPtr && t.derefdIdent(s.Rhs[0]) && t.fn != nil && t.fn.sig != nil && sigGeneric(t.fn.sig) {
				// a *T param rendered `mut e T`: V generics need the address
				t.emitStore(s.Lhs[0], "&"+t.expr(s.Rhs[0]))
				return
			}
			t.emitStore(s.Lhs[0], t.valueExpr(s.Rhs[0], lt, true))
			return
		}
		// multi assignment
		if len(s.Rhs) == 1 {
			if pos := t.tupleErrPos(s.Rhs[0]); pos != nil {
				t.emitTupleAssignErrV(s.Lhs, t.rawExpr(s.Rhs[0]), define, pos)
				return
			}
		}
		if !define && len(s.Rhs) == 1 && len(s.Lhs) > 1 {
			// v, ok = f() with an interface v and a concrete result
			if tu, ok := t.typeOf(s.Rhs[0]).(*types.Tuple); ok && tu.Len() == len(s.Lhs) && t.ifaceResultStore(s.Lhs, s.Rhs[0], t.expr(s.Rhs[0]), false) {
				return
			}
		}
		if !define && len(s.Rhs) == 1 && len(s.Lhs) > 1 && t.anyDeref(s.Lhs) {
			t.emitTupleAssign(s.Lhs, t.expr(s.Rhs[0]), false) // *p, b = f()
			return
		}
		if define {
			t.predeclareBoxed(s.Lhs)
		}
		var lhs, rhs []string
		anyNew, anyOld := false, false
		for _, l := range s.Lhs {
			if id, ok := l.(*ast.Ident); ok && define && t.isNewDef(l) && t.boxed[t.info.Defs[id]] {
				anyOld = true // predeclared box
			} else if define && t.isNewDef(l) {
				anyNew = true
			} else if id, ok := l.(*ast.Ident); !ok || id.Name != "_" {
				anyOld = true
			}
		}
		if define && !anyNew && anyOld {
			define = false
		}
		if define && anyNew && anyOld {
			for _, l := range s.Lhs {
				if t.isNewDef(l) && !t.boxed[t.info.Defs[l.(*ast.Ident)]] {
					obj := t.info.Defs[l.(*ast.Ident)]
					t.p("mut %s := %s", t.objName(obj), t.zeroValue(obj.Type()))
				}
			}
			define = false
		}
		if !define && len(s.Rhs) == len(s.Lhs) && (t.anyDeref(s.Lhs) || t.tupleCallOnTarget(s) || t.anyForeignGlobal(s.Lhs) || t.anyFixedArray(s.Lhs) || t.anyPMapIndex(s.Lhs) || t.anySelfMethodCall(s)) {
			// V rejects derefs in parallel assignment, foreign globals must
			// store through their setters, and call results cannot be
			// assigned twice: go through temps
			var tmps []string
			for i, r := range s.Rhs {
				tmp := t.tmp("pa")
				tmps = append(tmps, tmp)
				t.p("%s := %s", tmp, t.valueExpr(r, t.typeOf(s.Lhs[i]), true))
			}
			for i, l := range s.Lhs {
				if id, ok := l.(*ast.Ident); ok && id.Name == "_" {
					continue
				}
				t.emitStore(l, tmps[i])
			}
			return
		}
		for _, l := range s.Lhs {
			lhs = append(lhs, t.lhsName(l, define))
		}
		if len(s.Rhs) == 1 {
			rhs = append(rhs, t.expr(s.Rhs[0]))
		} else {
			wrapped := false
			for i, r := range s.Rhs {
				v := t.valueExpr(r, t.typeOf(s.Lhs[i]), true)
				wrapped = wrapped || strings.HasPrefix(v, "unsafe {")
				rhs = append(rhs, v)
			}
			if (wrapped || anySliceExpr(s.Rhs)) && !define {
				// (slicing too: `h, p = h[:i], h[i+1:]` reslices the new h)
				// V's parallel assignment does not see through unsafe { }
				// and stores sequentially (a, b = b, a loses a): use temps
				var tmps []string
				for _, v := range rhs {
					tmp := t.tmp("pa")
					t.p("%s := %s", tmp, v)
					if strings.HasPrefix(v, "unsafe {") {
						tmp = "unsafe { " + tmp + " }"
					}
					tmps = append(tmps, tmp)
				}
				for i, l := range s.Lhs {
					if id, ok := l.(*ast.Ident); ok && id.Name == "_" {
						continue
					}
					t.emitStore(l, tmps[i])
				}
				return
			}
		}
		op := "="
		if define {
			op = ":="
		}
		t.p("%s %s %s", strings.Join(lhs, ", "), op, strings.Join(rhs, ", "))
	case token.AND_NOT_ASSIGN:
		if _, isStar := ast.Unparen(s.Lhs[0]).(*ast.StarExpr); isStar {
			l := t.expr(s.Lhs[0])
			t.p("unsafe { %s = %s & ~(%s) }", l, l, t.expr(s.Rhs[0]))
			return
		}
		t.p("%s &= ~(%s)", t.expr(s.Lhs[0]), t.expr(s.Rhs[0]))
	default:
		if ix, ok := ast.Unparen(s.Lhs[0]).(*ast.IndexExpr); ok {
			if _, pm := t.isPMap(t.typeOf(ix.X)); pm {
				op := strings.TrimSuffix(s.Tok.String(), "=")
				t.pmapStore(ix, t.expr(ix)+" "+op+" ("+t.valueExpr(s.Rhs[0], t.typeOf(s.Lhs[0]), false)+")")
				return
			}
		}
		if _, ok := t.foreignGlobalObj(s.Lhs[0]); ok {
			op := strings.TrimSuffix(s.Tok.String(), "=")
			t.globalStore(s.Lhs[0], t.expr(s.Lhs[0])+" "+op+" ("+t.valueExpr(s.Rhs[0], t.typeOf(s.Lhs[0]), false)+")")
			return
		}
		// compound assigns on named primitive aliases (type Sum32 = u32)
		// compile to broken C in V 0.5.2; desugar to a plain assignment
		if s.Tok != token.ASSIGN && s.Tok != token.DEFINE {
			if _, named := t.typeOf(s.Lhs[0]).(*types.Named); named {
				if _, basic := t.typeOf(s.Lhs[0]).Underlying().(*types.Basic); basic {
					op := strings.TrimSuffix(s.Tok.String(), "=")
					l := t.expr(s.Lhs[0])
					r := t.valueExpr(s.Rhs[0], t.typeOf(s.Lhs[0]), false)
					if _, isStar := ast.Unparen(s.Lhs[0]).(*ast.StarExpr); isStar {
						t.p("unsafe { %s = %s %s %s }", l, l, op, r) // V writes through pointers only in unsafe
						return
					}
					t.p("%s = %s %s %s", l, l, op, r)
					return
				}
			}
		}
		// Go compound-assigns through a pointer-to-array (Go auto-derefs,
		// e.g. fnv's s[1] ^= c): V has no `^=` and reads through the
		// pointer need unsafe, so desugar to a plain assignment.
		if s.Tok != token.ASSIGN && s.Tok != token.DEFINE {
			if st, isStar := ast.Unparen(s.Lhs[0]).(*ast.StarExpr); isStar {
				if _, isPtr := t.typeOf(st.X).Underlying().(*types.Pointer); isPtr && s.Tok != token.AND_NOT_ASSIGN {
					// *p op= v: V modifies through a pointer only in unsafe
					t.p("unsafe { %s %s %s }", stripUnsafe(t.expr(s.Lhs[0])), s.Tok.String(), stripUnsafe(t.valueExpr(s.Rhs[0], t.typeOf(s.Lhs[0]), false)))
					return
				}
			}
			if ix, ok := ast.Unparen(s.Lhs[0]).(*ast.IndexExpr); ok {
				arrPtr := isArrayPtr(t.typeOf(ix.X))
				if se, deref := ast.Unparen(ix.X).(*ast.StarExpr); deref && isArrayPtr(t.typeOf(se.X)) {
					arrPtr = true
				}
				if arrPtr {
					// p[i] op= v on *[N]T: renders as (*p)[i] op= v
					t.p("%s %s %s", t.expr(s.Lhs[0]), s.Tok.String(), t.valueExpr(s.Rhs[0], t.typeOf(s.Lhs[0]), false))
					return
				}
				if _, deref := ast.Unparen(ix.X).(*ast.StarExpr); deref {
					// (*p)[i] op= v: V indexes through a pointer only in unsafe
					t.p("unsafe { %s[%s] %s %s }", t.expr(ix.X), t.expr(ix.Index), s.Tok.String(), t.valueExpr(s.Rhs[0], t.typeOf(s.Lhs[0]), false))
					return
				}
				if p, ok2 := t.typeOf(ix.X).(*types.Pointer); ok2 {
					if _, isArr := p.Elem().Underlying().(*types.Array); isArr {
						l := t.expr(ix.X) + "[" + t.expr(ix.Index) + "]"
						op := strings.TrimSuffix(s.Tok.String(), "=")
						r := t.valueExpr(s.Rhs[0], t.typeOf(s.Lhs[0]), false)
						t.p("%s = unsafe { %s } %s %s", l, l, op, r)
						return
					}
				}
			}
		}
		t.p("%s %s %s", t.expr(s.Lhs[0]), s.Tok.String(), t.valueExpr(s.Rhs[0], t.typeOf(s.Lhs[0]), false))
	}
}

// isSelfReslice reports whether l is a slice resliced from itself (Go:
// x = x[:n]). Go may extend within the slice's cap; V rejects slicing
// beyond len, so the caller routes these through a grow-then-slice helper.
func (t *pkgT) isSelfReslice(l, base ast.Expr) bool {
	if _, ok := t.typeOf(l).Underlying().(*types.Slice); !ok {
		return false
	}
	ls := t.lhsName(l, false)
	return ls != "_" && ls == t.expr(base)
}

// emitSelfReslice lowers Go's x = x[lo:hi] for slices, extending with zero
// elements first when hi runs past the current length (Go caps this at cap;
// silently extending matches the common reuse idiom).
func (t *pkgT) emitSelfReslice(l ast.Expr, sl *ast.SliceExpr) {
	st := t.typeOf(l).Underlying().(*types.Slice)
	fn := t.resliceFn(st)
	intOf := func(e ast.Expr) string {
		s := t.expr(e)
		if b, ok := t.typeOf(e).Underlying().(*types.Basic); ok && b.Info()&types.IsInteger != 0 && b.Kind() == types.Int {
			return s
		}
		return "int(" + s + ")"
	}
	lo := "0"
	if sl.Low != nil {
		lo = intOf(sl.Low)
	}
	base := "mut " + t.expr(sl.X)
	t.emitStore(l, fn+"("+base+", "+lo+", "+intOf(sl.High)+")")
}

// emitStore assigns val to an lvalue.
// hoistMapIndexInLHS binds map reads used as slice/array indexes on the
// left side (`out[at[k]].f = v`) to temps: V's cgen turns the inner map
// read into a map store with no value.
func (t *pkgT) hoistMapIndexInLHS(l ast.Expr) ast.Expr {
	switch x := ast.Unparen(l).(type) {
	case *ast.SelectorExpr:
		if _, isPkg := t.info.Uses[identOf(x.X)].(*types.PkgName); isPkg {
			return l
		}
		nx := t.hoistMapIndexInLHS(x.X)
		if nx != x.X {
			cp := *x
			cp.X = nx
			return &cp
		}
	case *ast.IndexExpr:
		if _, isMap := t.typeOf(x.X).Underlying().(*types.Map); isMap {
			return l
		}
		nx := t.hoistMapIndexInLHS(x.X)
		idx := x.Index
		if mi, ok := ast.Unparen(x.Index).(*ast.IndexExpr); ok {
			if _, isMap := t.typeOf(mi.X).Underlying().(*types.Map); isMap {
				tmp := t.tmp("mi")
				it := t.typeOf(x.Index)
				t.p("%s := %s", tmp, t.expr(x.Index))
				idx = t.synthIdent(tmp, it)
			}
		}
		if nx != x.X || idx != x.Index {
			cp := *x
			cp.X, cp.Index = nx, idx
			return &cp
		}
	}
	return l
}

func (t *pkgT) emitStore(l ast.Expr, val string) {
	for strings.HasPrefix(val, "unsafe { unsafe { ") && strings.HasSuffix(val, " } }") {
		val = val[len("unsafe { ") : len(val)-2] // V rejects nested unsafe
	}
	if t.pmapStore(l, val) {
		return
	}
	if ix, ok := ast.Unparen(l).(*ast.IndexExpr); ok {
		if mt, isMap := t.typeOf(ix.X).Underlying().(*types.Map); isMap {
			if _, isCall := ast.Unparen(ix.Index).(*ast.CallExpr); isCall {
				// `m[string(k)] = v`: V's cgen garbles a cast key in an
				// index store (`&(string[]){*((string *)(&k)) = }`)
				tmp := t.tmp("mk")
				t.p("%s := %s", tmp, t.valueExpr(ix.Index, mt.Key(), true))
				cp := *ix
				cp.Index = t.synthIdent(tmp, mt.Key())
				l = &cp
			}
		}
	}
	l = t.hoistMapIndexInLHS(l)
	if sel, ok := ast.Unparen(l).(*ast.SelectorExpr); ok {
		// a shim package variable that V declares const (time.Local,
		// net.DefaultResolver): assigned through the shim's setter
		if v, ok := t.info.Uses[sel.Sel].(*types.Var); ok && v.Pkg() != nil && t.isShim(v.Pkg().Path()) {
			if pk := t.prog.byPath[v.Pkg().Path()]; pk != nil && shimHasFn(pk.VMod, "set_"+snake(v.Name())) {
				t.imports[pk.VMod] = true
				t.p("%s.set_%s(%s)", pk.VMod, snake(v.Name()), val)
				return
			}
		}
	}
	if t.globalStore(l, val) {
		return
	}
	if st, ok := ast.Unparen(l).(*ast.StarExpr); ok && t.derefdIdent(st.X) {
		t.p("%s = %s", t.expr(st.X), val)
		return
	}
	if st, ok := ast.Unparen(l).(*ast.StarExpr); ok {
		if strings.HasPrefix(val, "unsafe { ") && strings.HasSuffix(val, " }") {
			val = val[len("unsafe { ") : len(val)-2]
		}
		target := t.lvalueExpr(st.X)
		if _, isCall := ast.Unparen(st.X).(*ast.CallExpr); isCall || strings.Contains(target, "(") && strings.HasSuffix(target, ")") {
			// V cannot deref a call result on the left side
			tmp := t.tmp("sp")
			t.p("%s := %s", tmp, target)
			target = tmp
		}
		t.p("unsafe { *%s = %s }", stripUnsafe(strings.ReplaceAll(target, "unsafe { nil }", "nil")), stripUnsafe(strings.ReplaceAll(val, "unsafe { nil }", "nil")))
		return
	}
	if _, isPtr := t.typeOf(l).(*types.Pointer); isPtr && isIdentLike(val) {
		switch ast.Unparen(l).(type) {
		case *ast.Ident:
			// a pointer param stored in a local: V cannot prove it is on
			// the heap
			if obj := t.objOfName(val); obj == nil || !t.paramSet[obj] {
				break
			}
			t.p("unsafe { %s = %s }", t.lvalueExpr(l), val)
			return
		case *ast.IndexExpr, *ast.SelectorExpr:
			// V cannot prove the pointer escapes to the heap; strip nested
			// unsafe{nil} - V rejects unsafe inside unsafe
			t.p("unsafe { %s = %s }",
				strings.ReplaceAll(t.lvalueExpr(l), "unsafe { nil }", "nil"),
				strings.ReplaceAll(val, "unsafe { nil }", "nil"))
			return
		}
	}
	t.p("%s = %s", t.lvalueExpr(l), val)
}

func (t *pkgT) typeOf(e ast.Expr) types.Type {
	if id, ok := e.(*ast.Ident); ok {
		if obj := t.info.Defs[id]; obj != nil {
			return obj.Type()
		}
		if obj := t.info.Uses[id]; obj != nil {
			return obj.Type()
		}
	}
	if tv, ok := t.info.Types[e]; ok {
		return tv.Type
	}
	return nil
}

func (t *pkgT) emitAppendAssign(l, r ast.Expr) bool {
	c, ok := ast.Unparen(r).(*ast.CallExpr)
	if !ok || !t.isBuiltin(c.Fun, "append") || len(c.Args) < 2 {
		return false
	}
	if !sameExpr(l, c.Args[0]) {
		return false
	}
	if ix, ok := ast.Unparen(l).(*ast.IndexExpr); ok {
		if _, pm := t.isPMap(t.typeOf(ix.X)); pm {
			return false // PMap reads return copies
		}
	}
	target := t.expr(l)
	format := "%s << %s"
	if st, star := ast.Unparen(l).(*ast.StarExpr); star && !t.derefdIdent(st.X) {
		// V appends through a pointer to an array without an explicit deref
		target = t.expr(st.X)
		format = "unsafe { %s << %s }"
	}
	st := t.typeOf(c.Args[0]).Underlying().(*types.Slice)
	if c.Ellipsis.IsValid() {
		arg := c.Args[1]
		if tv := t.info.Types[arg]; tv.Type != nil {
			if b, ok := tv.Type.Underlying().(*types.Basic); ok && b.Info()&types.IsString != 0 {
				t.p(format, target, t.expr(arg)+".bytes()")
				return true
			}
			if tp, ok := tv.Type.(*types.TypeParam); ok && typeSetHasString(tp) {
				t.imports["go2v"] = true
				t.p(format, target, "go2v.str_bytes("+t.expr(arg)+")")
				return true
			}
		}
		if types.IsInterface(st.Elem()) {
			// []any << xs: V's escape check rejects the array (or the
			// struct holding it) as a stack value; push element-wise
			it := t.tmp("ae")
			src := t.expr(arg)
			if src == target {
				src += ".clone()" // append(xs, xs...)
			}
			t.p("for %s in %s {", it, src)
			t.p("\t"+format, target, it)
			t.p("}")
			return true
		}
		src := t.expr(arg)
		if strings.Contains(src, "(") {
			// V 0.5.3 pushes a generic []T call result (`a << view(b, i, j)`)
			// as one element; through a temp it appends the elements
			tmp := t.tmp("as")
			t.p("%s := %s", tmp, src)
			src = tmp
		}
		t.p(format, target, src)
		return true
	}
	for _, a := range c.Args[1:] {
		v := t.valueExpr(a, st.Elem(), false)
		if strings.HasPrefix(v, "fn ") {
			// V 0.5.3 frees a closure literal pushed straight into an array
			tmp := t.tmp("cl")
			t.p("%s := %s", tmp, v)
			v = tmp
		}
		if strings.HasPrefix(format, "unsafe") && strings.Contains(v, "unsafe {") {
			// V rejects nested unsafe blocks
			tmp := t.tmp("av")
			t.p("%s := %s", tmp, v)
			v = tmp
		}
		if _, isSlice := st.Elem().Underlying().(*types.Slice); isSlice {
			v = "[" + v + "]"
			t.p(format, target, v)
			continue
		}
		t.p(format, target, v)
	}
	return true
}

func sameExpr(a, b ast.Expr) bool {
	return types.ExprString(a) == types.ExprString(b)
}

func (t *pkgT) emitCommaOkMap(s *ast.AssignStmt, r *ast.IndexExpr, define bool) {
	if define {
		t.predeclareBoxed(s.Lhs)
	}
	mt, ok := t.typeOf(r.X).Underlying().(*types.Map)
	if !ok {
		t.warn(s, "unexpected comma-ok index")
		return
	}
	m := t.expr(r.X)
	k := t.valueExpr(r.Index, mt.Key(), false)
	vl, okl := s.Lhs[0], s.Lhs[1]
	if _, pm := t.isPMap(mt); pm {
		// (emitTupleAssign handles a mix of new and redeclared names)
		t.emitTupleAssign([]ast.Expr{vl, okl}, m+".lookup("+k+", "+t.zeroValue(mt.Elem())+")", define)
		return
	}
	okName := t.lhsName(okl, define)
	if define && !t.isNewDef(okl) && okName != "_" {
		// redeclared
	}
	op := "="
	if define {
		op = ":="
	}
	if okName != "_" {
		if define && !t.isNewDef(okl) {
			t.p("%s = %s in %s", okName, k, m)
		} else {
			t.p("%s %s %s in %s", okName, op, k, m)
		}
	}
	vName := t.lhsName(vl, define)
	if vName != "_" {
		o := op
		if define && !t.isNewDef(vl) {
			o = "="
		}
		z := t.zeroValue(mt.Elem())
		if _, isPtr := mt.Elem().(*types.Pointer); isPtr && hasTypeParam(mt.Elem()) {
			z = "unsafe { nil }" // V mis-instantiates &G[T](nil) in generic or-blocks
		}
		t.p("%s %s %s[%s] or { %s }", vName, o, m, k, z)
	}
}

func (t *pkgT) emitCommaOkAssert(s *ast.AssignStmt, r *ast.TypeAssertExpr, define bool) {
	x := t.expr(r.X)
	if _, simple := ast.Unparen(r.X).(*ast.Ident); !simple || t.mut[t.identObj(r.X)] || t.errVar[t.identObj(r.X)] {
		tmp := t.tmp("ta")
		t.p("%s := %s", tmp, x)
		x = tmp
	}
	ty := t.typeOf(r.Type)
	if st := t.typeOf(r.X); true {
		cond := t.ifaceTest(x, st, ty)
		t.assignOrDefine(s.Lhs[1], cond, define)
		ext := t.ifaceExtract(x, st, ty)
		if strings.HasPrefix(ext, "go2v.any_as[") {
			// an if-expression's type is fixed by the first instance of a
			// generic fn; a call result is not
			t.assignOrDefine(s.Lhs[0], "go2v.any_as_or"+strings.TrimPrefix(ext, "go2v.any_as"), define)
			return
		}
		t.assignOrDefine(s.Lhs[0], "if "+cond+" { "+ext+" } else { "+t.zeroValue(ty)+" }", define)
		return
	}
	tyName := t.matchTypeName(ty)
	box, boxed := t.errBoxOf(ty)
	if boxed && isErrorType(t.typeOf(r.X)) {
		tyName = box
	} else {
		boxed = false
	}
	op := "="
	if define {
		op = ":="
	}
	okName := t.lhsName(s.Lhs[1], define)
	vName := t.lhsName(s.Lhs[0], define)
	if okName != "_" {
		t.p("%s %s %s is %s", okName, op, x, tyName)
	}
	if vName != "_" {
		val := x
		if _, isPtr := ty.(*types.Pointer); !isPtr && !isBasicU(ty) && !types.IsInterface(ty) {
			val = "*" + x // smart casts of interfaces yield references
		}
		if boxed {
			val = x + ".v"
		}
		t.p("%s %s if %s is %s { %s } else { %s }", vName, op, x, tyName, val, t.zeroValue(ty))
	}
}

func (t *pkgT) emitCommaOkRecv(s *ast.AssignStmt, r *ast.UnaryExpr, define bool) {
	// Go's `a, b := <-ch` may redeclare only part of the pair; each side gets
	// `:=` only when it is genuinely new, `=` otherwise.
	vDefine := define && t.isNewDef(s.Lhs[0])
	okDefine := define && t.isNewDef(s.Lhs[1])
	op := "="
	if vDefine {
		op = ":="
	}
	okOp := "="
	if okDefine {
		okOp = ":="
	}
	okName := t.lhsName(s.Lhs[1], okDefine)
	vName := t.lhsName(s.Lhs[0], vDefine)
	ct := t.typeOf(r.X).Underlying().(*types.Chan)
	tmpOk := t.tmp("ok")
	t.p("mut %s := true", tmpOk)
	t.p("%s %s <-%s or { %s = false; %s }", vName, op, t.expr(r.X), tmpOk, t.zeroValue(ct.Elem()))
	if okName != "_" {
		t.p("%s %s %s", okName, okOp, tmpOk)
	}
}

// emitResultAssign handles `a, b, err := call()` for calls returning error.
func (t *pkgT) emitResultAssign(lhs []ast.Expr, call ast.Expr, define bool) {
	sig := t.info.Types[ast.Unparen(call).(*ast.CallExpr).Fun].Type.Underlying().(*types.Signature)
	errL := lhs[len(lhs)-1]
	vals := lhs[:len(lhs)-1]
	errName := ""
	// `result, err = f(result, err)`: the call reads the error variable, so
	// it is cleared only after a successful call, not before it
	obj0 := t.identObj(errL)
	readsErr := false
	if obj0 != nil && !(define && t.isNewDef(errL)) {
		ast.Inspect(call, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && t.info.Uses[id] == obj0 {
				readsErr = true
			}
			return !readsErr
		})
	}
	okFlag := ""
	clearErr := func(name string) {
		if readsErr {
			okFlag = t.tmp("eok")
			t.p("mut %s := true", okFlag)
			return
		}
		t.p("%s = IError(none)", name)
	}
	if obj := obj0; obj != nil && t.boxed[obj] {
		errName = t.objName(obj) + ".v"
		if define && t.isNewDef(errL) && !t.boxDeclared[obj] {
			t.p("%s", t.defineLine(obj, "IError(none)"))
		} else {
			clearErr(errName)
		}
	} else if obj != nil && t.errVar[obj] {
		errName = t.objName(obj)
		if define && t.isNewDef(errL) {
			t.p("mut %s := IError(none)", errName)
		} else {
			clearErr(errName)
		}
	} else if obj != nil && !t.errVar[obj] {
		// error variable is never read
	} else if _, ok := errL.(*ast.Ident); !ok {
		// field or index target
		errName = t.expr(errL)
		t.p("%s = IError(none)", errName)
	}
	onErr := ""
	zeros := t.resultZeros(sig)
	if t.mayPartial(call) {
		t.imports["go2v"] = true
		if errName != "" {
			onErr = errName + " = go2v.partial_err(err); "
		}
		zeros = t.partialZeros(sig)
	} else if errName != "" {
		onErr = errName + " = err; "
	}
	if okFlag != "" {
		onErr = okFlag + " = false; " + onErr
		defer t.p("if %s { %s = IError(none) }", okFlag, errName)
	}
	orBlock := " or { " + onErr + zeros + " }"
	if zeros == "" {
		orBlock = " or { " + strings.TrimSuffix(onErr, "; ") + " }"
		if onErr == "" {
			orBlock = " or {}"
		}
	}
	c := t.rawExpr(call)
	if strings.HasSuffix(c, " or { 0 }") {
		c = t.stripTemplateOr(c) // the template's own error swallowing
	}
	if len(vals) == 0 {
		t.p("%s%s", c, orBlock)
		return
	}
	if pos := t.tupleErrPos(call); pos != nil {
		t.emitTupleAssignErrV(vals, c+orBlock, define, pos)
		return
	}
	if t.ifaceResultStore(vals, call, c+orBlock, define) {
		return
	}
	t.emitTupleAssign(vals, c+orBlock, define)
}

// emitTupleAssign assigns a (multi-)value expression to targets.
func (t *pkgT) emitTupleAssign(vals []ast.Expr, rhs string, define bool) {
	if define {
		t.predeclareBoxed(vals)
	}
	allBlank := true
	anyNew, anyOld := false, false
	for _, v := range vals {
		if id, ok := v.(*ast.Ident); !ok || id.Name != "_" {
			allBlank = false
		}
		if define && t.isNewDef(v) {
			anyNew = true
		} else if id, ok := v.(*ast.Ident); !ok || id.Name != "_" {
			anyOld = true
		}
	}
	if allBlank {
		if len(vals) == 1 {
			t.p("_ := %s", rhs)
		} else {
			t.p("%s := %s", strings.Repeat("_, ", len(vals)-1)+"_", rhs)
		}
		return
	}
	if define && anyNew && anyOld {
		for _, l := range vals {
			if t.isNewDef(l) {
				obj := t.info.Defs[l.(*ast.Ident)]
				t.p("mut %s := %s", t.objName(obj), t.zeroValue(obj.Type()))
			}
		}
		define = false
	}
	if define && !anyNew {
		define = false
	}
	if len(vals) == 1 {
		pmIdx := false
		if ix, ok := ast.Unparen(vals[0]).(*ast.IndexExpr); ok {
			_, pmIdx = t.isPMap(t.typeOf(ix.X))
		}
		if _, isStar := ast.Unparen(vals[0]).(*ast.StarExpr); isStar || pmIdx {
			// *p = f() or {...}: V needs the deref store in unsafe
			tmp := t.tmp("sv")
			t.p("%s := %s", tmp, rhs)
			t.emitStore(vals[0], tmp)
			return
		}
	}
	if !define && len(vals) > 1 {
		hasStar := false
		for _, v := range vals {
			if _, isStar := ast.Unparen(v).(*ast.StarExpr); isStar {
				hasStar = true
			}
		}
		if hasStar {
			// *p, b = f(): V needs deref stores in unsafe; go through temps
			var tmps []string
			for _, v := range vals {
				if id, ok := v.(*ast.Ident); ok && id.Name == "_" {
					tmps = append(tmps, "_")
				} else {
					tmps = append(tmps, t.tmp("sv"))
				}
			}
			t.p("%s := %s", strings.Join(tmps, ", "), rhs)
			for i, v := range vals {
				if tmps[i] != "_" {
					val := tmps[i]
					if lt := t.typeOf(v); lt != nil {
						switch lt.Underlying().(type) {
						case *types.Slice, *types.Map:
							val = "unsafe { " + val + " }" // V: array2 = array1
						}
					}
					t.emitStore(v, val)
				}
			}
			return
		}
	}
	var names []string
	for _, v := range vals {
		names = append(names, t.lhsName(v, define))
	}
	op := "="
	if define {
		op = ":="
	}
	t.p("%s %s %s", strings.Join(names, ", "), op, rhs)
}

// stripTemplateOr removes a trailing `or { zero }` that a mapped-method
// template appended to a result call, so the V propagate shorthand
// `call!` can be attached to the bare call.
func (t *pkgT) stripTemplateOr(c string) string {
	if orIdx := strings.LastIndex(c, " or {"); orIdx >= 0 && strings.HasSuffix(c, "}") {
		return c[:orIdx]
	}
	return c
}

// emitPattern emits a folded `call or { body }` form.
func (t *pkgT) emitPattern(pat *errPattern) {
	as := pat.assign
	call := as.Rhs[0]
	vals := as.Lhs[:len(as.Lhs)-1]
	define := as.Tok == token.DEFINE
	c := t.rawExpr(call)
	var rhs string
	partial := t.mayPartial(call)
	if partial {
		t.imports["go2v"] = true
	}
	if t.isPropagateOnly(pat.ifs.Body, pat.errObj) {
		if partial {
			// strip the carried value: Go returned it zeroed here
			rhs = t.stripTemplateOr(c) + " or { return go2v.partial_err(err) }"
		} else {
			rhs = t.stripTemplateOr(c) + "!"
		}
	} else {
		saved := t.out
		savedInd := t.ind
		callPre := t.pre // statements the call needs go before it, not in the body
		t.pre = nil
		t.out = &bytes.Buffer{}
		t.ind = savedInd + 1
		if t.fn.errRename == nil {
			t.fn.errRename = map[types.Object]string{}
		}
		t.fn.errRename[pat.errObj] = "err"
		if partial {
			pe := t.tmp("perr")
			t.p("%s := go2v.partial_err(err)", pe)
			t.fn.errRename[pat.errObj] = pe
		}
		t.stmtList(pat.ifs.Body.List)
		delete(t.fn.errRename, pat.errObj)
		body := t.out.String()
		t.out = saved
		t.ind = savedInd
		t.pre = append(callPre, t.pre...)
		rhs = c + " or {\n" + body + strings.Repeat("\t", savedInd) + "}"
	}
	if len(vals) == 0 {
		t.p("%s", rhs)
		return
	}
	if pos := t.tupleErrPos(call); pos != nil {
		t.emitTupleAssignErrV(vals, rhs, define, pos)
		return
	}
	if t.ifaceResultStore(vals, call, rhs, define) {
		return
	}
	t.emitTupleAssign(vals, rhs, define)
}

// ifaceResultStore renders x, err = f() storing f's concrete result into an
// interface x: converted through a temp (pointers go in their box), or V
// stores the raw pointer and lists it among the interface's variants.
func (t *pkgT) ifaceResultStore(vals []ast.Expr, call ast.Expr, rhs string, define bool) bool {
	tu, ok := t.typeOf(call).(*types.Tuple)
	if ok && len(vals) > 1 && (len(vals) == tu.Len()-1 || len(vals) == tu.Len()) && !define {
		// r.a, r.b = os.Pipe(): concrete results into interface targets
		conv := false
		for i, v := range vals {
			lt := t.typeOf(v)
			if id, ok := v.(*ast.Ident); ok && id.Name == "_" {
				continue
			}
			conv = conv || lt != nil && types.IsInterface(lt) && !types.IsInterface(tu.At(i).Type())
		}
		if !conv {
			return false
		}
		var tmps []string
		for i := range vals {
			tmps = append(tmps, t.tmp("cr"))
			_ = i
		}
		t.p("%s := %s", strings.Join(tmps, ", "), rhs)
		for i, v := range vals {
			if id, ok := v.(*ast.Ident); ok && id.Name == "_" {
				continue
			}
			rt := tu.At(i).Type()
			id := ast.NewIdent(tmps[i])
			vr := types.NewVar(call.Pos(), t.pkg, tmps[i], rt)
			t.info.Uses[id] = vr
			t.info.Types[id] = types.TypeAndValue{Type: rt}
			t.nm.names[vr] = tmps[i]
			t.emitStore(v, t.valueExpr(id, t.typeOf(v), false))
		}
		return true
	}
	if len(vals) != 1 || !ok || tu.Len() != 2 || define && t.isNewDef(vals[0]) {
		return false
	}
	lt, rt := t.typeOf(vals[0]), tu.At(0).Type()
	if lt == nil || !types.IsInterface(lt) || types.IsInterface(rt) {
		return false
	}
	tmp := t.tmp("cr")
	t.p("%s := %s", tmp, rhs)
	id := ast.NewIdent(tmp)
	v := types.NewVar(call.Pos(), t.pkg, tmp, rt)
	t.info.Uses[id] = v
	t.info.Types[id] = types.TypeAndValue{Type: rt}
	t.nm.names[v] = tmp
	t.emitStore(vals[0], t.valueExpr(id, lt, false))
	return true
}

// ---- return ----

func (t *pkgT) emitReturn(s *ast.ReturnStmt) {
	ctx := t.fn
	if ctx != nil && ctx.parent == nil && len(s.Results) == 1 && headerRefSig(ctx.sig) {
		if _, isCall := ast.Unparen(s.Results[0]).(*ast.CallExpr); !isCall {
			t.p("return unsafe { &%s }", t.expr(s.Results[0]))
			return
		}
	}
	if len(s.Results) == 1 && ctx != nil && !ctx.defersBeforeReturn && len(ctx.named) == 0 {
		if c, ok := ast.Unparen(s.Results[0]).(*ast.CallExpr); ok && len(c.Args) == 1 {
			if se, ok := c.Fun.(*ast.SelectorExpr); ok {
				if m, ok := t.info.Uses[se.Sel].(*types.Func); ok && (t.stdMethodKey(m) == "bytes.Buffer.WriteString" || t.stdMethodKey(m) == "strings.Builder.WriteString") {
					// `return b.WriteString(s)`: V's Builder.write_string
					// returns nothing
					tmp := t.tmp("ws")
					t.p("%s := %s", tmp, t.expr(c.Args[0]))
					saved := c.Args[0]
					c.Args[0] = t.synthIdent(tmp, types.Typ[types.String])
					t.stmt(&ast.ExprStmt{X: c})
					c.Args[0] = saved
					t.p("return %s.len", tmp)
					return
				}
			}
		}
	}
	if ctx != nil && ctx.parent != nil {
		// `return &f` of a closure-local struct: V refuses the address of
		// a closure's stack value; f is dead after return, so copy it
		for _, r := range s.Results {
			if u, ok := ast.Unparen(r).(*ast.UnaryExpr); ok && u.Op == token.AND {
				if id, ok := ast.Unparen(u.X).(*ast.Ident); ok {
					if v, ok := t.info.Uses[id].(*types.Var); ok && v.Parent() != nil && v.Parent() != t.pkg.Scope() {
						if _, st := v.Type().Underlying().(*types.Struct); st && !t.boxed[v] {
							if t.retAddr == nil {
								t.retAddr = map[*ast.UnaryExpr]bool{}
							}
							t.retAddr[u] = true
						}
					}
				}
			}
		}
	}
	if ctx.defersBeforeReturn && !ctx.inDeferReturn {
		// Go evaluates results, runs defers (which may modify named results),
		// then returns the named results.
		if len(s.Results) > 0 {
			var lhs []ast.Expr
			for _, r := range ctx.named {
				nm := r.Name()
				if nm == "_" {
					nm = "ret_" // blank result: a non-blank ident so the store isn't dropped (renamed via Uses)
				}
				id := ast.NewIdent(nm)
				t.info.Uses[id] = r
				t.info.Types[id] = types.TypeAndValue{Type: r.Type()}
				lhs = append(lhs, id)
			}
			if len(lhs) > 1 && len(lhs) == len(s.Results) && !t.anyResultCall(s.Results) {
				// evaluate into temps, then store one by one (V miscompiles
				// `a, err = a, error(..)` tuple assignments)
				var tmps []string
				for i, r := range s.Results {
					tmp := t.tmp("rv")
					v := t.valueExpr(r, ctx.named[i].Type(), false)
					switch ctx.named[i].Type().Underlying().(type) {
					case *types.Slice, *types.Map:
						if _, pm := t.isPMap(ctx.named[i].Type()); !pm && isIdentLike(v) {
							v = "unsafe { " + v + " }" // V: cannot copy map
						}
					}
					t.p("%s := %s", tmp, v)
					tmps = append(tmps, tmp)
				}
				for i, l := range lhs {
					switch ctx.named[i].Type().Underlying().(type) {
					case *types.Slice, *types.Map:
						if _, pm := t.isPMap(ctx.named[i].Type()); !pm {
							tmps[i] = "unsafe { " + tmps[i] + " }" // V rejects array = array, map = map
						}
					}
					t.emitStore(l, tmps[i])
				}
			} else {
				t.emitAssign(&ast.AssignStmt{Lhs: lhs, Tok: token.ASSIGN, Rhs: s.Results, TokPos: s.Pos()})
			}
		}
		ds := ctx.deferStack
		t.p("for di_ := %s.len - 1; di_ >= 0; di_-- {", ds)
		t.p("	%s[di_]()", ds)
		t.p("}")
		t.p("%s.clear()", ds)
		ctx.inDeferReturn = true
		t.emitReturn(&ast.ReturnStmt{})
		ctx.inDeferReturn = false
		return
	}
	results := s.Results
	sig := ctx.sig
	if len(results) == 0 && len(ctx.named) > 0 {
		for _, r := range ctx.named {
			results = append(results, ast.NewIdent(r.Name()))
			t.info.Uses[results[len(results)-1].(*ast.Ident)] = r
		}
	}
	if !ctx.result {
		if len(results) == 0 {
			t.p("return")
			return
		}
		if len(results) == 1 && sig.Results().Len() > 1 {
			if t.emitTupleReturnConv(results[0], sig, sig.Results().Len(), "") {
				return
			}
			t.p("return %s", t.expr(results[0]))
			return
		}
		var vs []string
		for i, r := range results {
			vs = append(vs, t.retValue(r, sig.Results().At(i).Type(), len(results) > 1))
		}
		if ctx.parent != nil && len(vs) == 1 && recFnOf(sig) != nil {
			vs[0] = "voidptr(" + vs[0] + ")" // the literal returns voidptr (funcLit)
		}
		t.p("return %s", strings.Join(vs, ", "))
		return
	}
	// result function
	if len(results) == 1 && sig.Results().Len() > 1 {
		if t.emitTupleReturnConv(results[0], sig, sig.Results().Len()-1, "!") {
			return
		}
		// return f() where f returns the same tuple
		t.p("return %s!", t.stripTemplateOr(t.rawExpr(results[0])))
		return
	}
	if len(results) == 0 {
		t.p("return")
		return
	}
	errE := results[len(results)-1]
	var vs []string
	for i, r := range results[:len(results)-1] {
		vs = append(vs, t.retValue(r, sig.Results().At(i).Type(), len(results) > 2))
	}
	retVals := "return"
	if len(vs) > 0 {
		retVals = "return " + strings.Join(vs, ", ")
	}
	partial := len(vs) > 0 && partialSig(sig) && isPartialReturn(t.info, results)
	wrapErr := func(e string) string {
		if !partial {
			return e
		}
		return t.partialWrap(sig, vs, e)
	}
	switch t.errKind(errE) {
	case errNil:
		t.p("%s", retVals)
	case errNonNil:
		t.p("return %s", wrapErr(t.errExpr(errE)))
	case errCall:
		// return x, validate()
		if len(vs) == 0 {
			t.p("%s!", t.rawExpr(errE))
			t.p("return")
		} else {
			t.p("%s!", t.rawExpr(errE))
			t.p("%s", retVals)
		}
	default:
		e := t.expr(errE)
		if t.vType(t.typeOf(errE)) != "IError" {
			// another interface (net.Error): nil check by data pointer
			t.p("if %s {", t.nilCompare(errE, false))
			t.p("\treturn %s", wrapErr(t.errExpr(errE)))
			t.p("}")
			t.p("%s", retVals)
			return
		}
		if isPlainIdent(e) {
			t.p("if %s !is none {", e)
		} else {
			t.p("if IError(%s) !is none {", e) // (see nilCompare)
		}
		re := e
		if !partial {
			// V 0.5.3 keeps an earlier `if x.f !is none { return }` narrowing
			// of a field across calls that may set it (bufio.Writer.err),
			// and inside `if err is none {` takes err for a none value
			re = "IError(" + e + ")"
		}
		t.p("\treturn %s", wrapErr(re))
		t.p("}")
		t.p("%s", retVals)
	}
}

const (
	errNil = iota
	errNonNil
	errCall
	errMaybe
)

func (t *pkgT) errKind(e ast.Expr) int {
	e = ast.Unparen(e)
	if id, ok := e.(*ast.Ident); ok {
		if id.Name == "nil" {
			return errNil
		}
		if obj := t.identObj(id); obj != nil && t.fn.errRename[obj] != "" {
			return errNonNil
		}
	}
	tv := t.info.Types[e]
	if tv.Type != nil && !types.IsInterface(tv.Type) {
		return errNonNil
	}
	if c, ok := e.(*ast.CallExpr); ok {
		if t.isResultCall(c) {
			return errCall
		}
		if sel, ok := c.Fun.(*ast.SelectorExpr); ok {
			if x, ok := sel.X.(*ast.Ident); ok {
				n := x.Name + "." + sel.Sel.Name
				if n == "errors.New" || n == "fmt.Errorf" {
					return errNonNil
				}
			}
		}
	}
	return errMaybe
}

func (t *pkgT) errExpr(e ast.Expr) string {
	if tv := t.info.Types[e]; tv.Type != nil && !types.IsInterface(tv.Type) {
		return t.toError(t.expr(e), tv.Type)
	}
	if tv := t.info.Types[e]; tv.Type != nil && !isTypeParam(tv.Type) && !tv.IsNil() && t.vType(tv.Type) != "IError" && t.vType(tv.Type) != "go2v.Any" {
		// another interface with Error (net.Error): V returns only IError
		return "IError(" + t.expr(e) + ")"
	}
	return t.expr(e)
}

// ---- if ----

func (t *pkgT) emitIf(s *ast.IfStmt, isElse bool) {
	if pat := t.patterns[s]; pat != nil && !isElse {
		call := t.rawExpr(pat.assign.Rhs[0])
		if t.fn.errRename == nil {
			t.fn.errRename = map[types.Object]string{}
		}
		if t.isPropagateOnly(s.Body, pat.errObj) {
			t.p("%s!", call)
			return
		}
		t.p("%s or {", call)
		t.fn.errRename[pat.errObj] = "err"
		t.block(s.Body.List)
		delete(t.fn.errRename, pat.errObj)
		t.p("}")
		return
	}
	if s.Init != nil {
		if isElse {
			t.ind++
			t.stmt(s.Init)
			t.emitIf(&ast.IfStmt{If: s.If, Cond: s.Cond, Body: s.Body, Else: s.Else}, false)
			t.ind--
			return
		}
		t.stmt(s.Init)
	}
	t.p("if %s {", t.cond(s.Cond))
	t.block(s.Body.List)
	t.emitElse(s.Else)
}

func (t *pkgT) emitElse(e ast.Stmt) {
	switch e := e.(type) {
	case nil:
		t.p("}")
	case *ast.BlockStmt:
		t.p("} else {")
		t.block(e.List)
		t.p("}")
	case *ast.IfStmt:
		if e.Init != nil {
			t.p("} else {")
			t.ind++
			t.stmt(e.Init)
			e2 := *e
			e2.Init = nil
			t.p("if %s {", t.cond(e2.Cond))
			t.block(e2.Body.List)
			t.emitElse(e2.Else)
			t.ind--
			t.p("}")
			return
		}
		saved := t.pre
		t.pre = nil
		c := t.cond(e.Cond)
		if len(t.pre) > 0 {
			// the condition needs statements first: nest in an else block
			pre := t.pre
			t.pre = saved
			t.p("} else {")
			t.ind++
			for _, l := range pre {
				t.p("%s", l)
			}
			t.p("if %s {", c)
			t.block(e.Body.List)
			t.emitElse(e.Else)
			t.ind--
			t.p("}")
			return
		}
		t.pre = saved
		t.p("} else if %s {", c)
		t.block(e.Body.List)
		t.emitElse(e.Else)
	}
}

func (t *pkgT) cond(e ast.Expr) string {
	return t.expr(ast.Unparen(e))
}

// ---- loops ----

func (t *pkgT) emitFor(s *ast.ForStmt, label string) {
	lbl := ""
	if label != "" {
		lbl = label + ": "
	}
	savedSw, savedCont := t.swBreak, t.swCont
	t.swBreak, t.swCont = "", ""
	defer func() { t.swBreak, t.swCont = savedSw, savedCont }()
	if s.Init == nil && s.Post == nil {
		if s.Cond == nil {
			t.p("%sfor {", lbl)
		} else if c := t.cond(s.Cond); strings.Contains(strings.ReplaceAll(c, "unsafe {", ""), "{") {
			// a struct literal in a V for header misparses
			t.p("%sfor {", lbl)
			t.p("\tif !(%s) {", c)
			t.p("\t\tbreak")
			t.p("\t}")
		} else {
			t.p("%sfor %s {", lbl, c)
		}
		t.block(s.Body.List)
		t.p("}")
		return
	}
	init, simpleInit := t.simpleStmt(s.Init)
	post, simplePost := t.simpleStmt(s.Post)
	if strings.Contains(init, "{") || strings.Contains(post, "{") {
		// braces (a struct literal) in a V for header misparse
		simpleInit = false
	}
	if s.Cond != nil && (s.Init != nil || s.Post != nil) && simpleInit && simplePost {
		// a cond with a struct literal misparses too (only when the
		// three-clause header is used; `for cond {` parses fine)
		saved := t.pre
		if strings.Contains(stripUnsafe(t.cond(s.Cond)), "{") {
			simpleInit = false
		}
		t.pre = saved
	}
	if as, ok := s.Init.(*ast.AssignStmt); ok && as.Tok != token.DEFINE && simpleInit && simplePost {
		// V's for-init must declare; hoist a plain assignment
		t.p("%s", init)
		init = ""
	}
	_, isExprInit := s.Init.(*ast.ExprStmt)
	_, isIncInit := s.Init.(*ast.IncDecStmt)
	if (isExprInit || isIncInit) && simpleInit && simplePost {
		t.p("%s", init) // for f(); cond; post: V's for-init must declare
		init = ""
	}
	if simpleInit && simplePost {
		cond := ""
		if s.Cond != nil {
			cond = t.cond(s.Cond)
		}
		t.p("%sfor %s; %s; %s {", lbl, init, cond, post)
		t.block(s.Body.List)
		t.p("}")
		return
	}
	// general form: init; for cond { body; post } with continue rewritten
	t.p("{")
	t.ind++
	if s.Init != nil {
		t.stmt(s.Init)
	}
	cond := ""
	if s.Cond != nil {
		cond = " " + t.cond(s.Cond)
	}
	first := t.tmp("first")
	t.p("mut %s := true", first)
	t.p("%sfor {", lbl)
	t.ind++
	t.p("if !%s {", first)
	t.ind++
	if s.Post != nil {
		t.stmt(s.Post)
	}
	t.ind--
	t.p("}")
	t.p("%s = false", first)
	if cond != "" {
		t.p("if !(%s) {", strings.TrimSpace(cond))
		t.p("\tbreak")
		t.p("}")
	}
	t.stmtList(s.Body.List)
	t.ind--
	t.p("}")
	t.ind--
	t.p("}")
}

// simpleStmt renders a statement on one line if possible.
func (t *pkgT) simpleStmt(s ast.Stmt) (string, bool) {
	if s == nil {
		return "", true
	}
	saved := t.out
	savedInd := t.ind
	t.out = &bytes.Buffer{}
	t.ind = 0
	t.stmt(s)
	out := strings.TrimSpace(t.out.String())
	t.out = saved
	t.ind = savedInd
	if strings.Contains(out, "\n") {
		return "", false
	}
	if as, ok := s.(*ast.AssignStmt); ok && as.Tok == token.DEFINE {
		if len(as.Lhs) != 1 {
			return "", false
		}
		out = strings.TrimPrefix(out, "mut ")
	}
	return out, true
}

func (t *pkgT) emitRange(s *ast.RangeStmt, label string) {
	lbl := ""
	if label != "" {
		lbl = label + ": "
	}
	savedSw, savedCont := t.swBreak, t.swCont
	t.swBreak, t.swCont = "", ""
	defer func() { t.swBreak, t.swCont = savedSw, savedCont }()
	xt := t.typeOf(s.X).Underlying()
	if p, ok := xt.(*types.Pointer); ok {
		xt = p.Elem().Underlying()
	}
	if isIterSeq(t.typeOf(s.X)) {
		// iter.Seq[T] is lowered to []T: the single Go var is the element
		s2 := *s
		s2.Key, s2.Value = nil, s.Key
		s = &s2
		xt = types.NewSlice(types.Unalias(t.typeOf(s.X)).(*types.Named).TypeArgs().At(0))
	}
	name := func(e ast.Expr) (string, string) {
		// returns loop var name and optional prologue
		if e == nil {
			return "_", ""
		}
		id, ok := e.(*ast.Ident)
		if !ok || id.Name == "_" {
			if !ok {
				tmp := t.tmp("rv")
				return tmp, t.expr(e) + " = " + tmp
			}
			return "_", ""
		}
		obj := t.info.Defs[id]
		if s.Tok == token.ASSIGN || obj == nil {
			tmp := t.tmp("rv")
			return tmp, t.expr(e) + " = " + tmp
		}
		n := t.objName(obj)
		// (pointer values too: in V 0.5.3 a `mut p` loop var is a reference
		// to the container slot, so `*p = v` and `p == nil` misbehave)
		if t.mut[obj] {
			tmp := n + "_"
			return tmp, "mut " + n + " := " + t.aliasIfRef(tmp, obj.Type())
		}
		return n, ""
	}
	k, kpro := name(s.Key)
	v, vpro := name(s.Value)
	x := t.expr(s.X)
	if p, ok := t.typeOf(s.X).Underlying().(*types.Pointer); ok {
		if _, isArr := p.Elem().Underlying().(*types.Array); isArr {
			x = "(*" + x + ")[..]" // range over *[N]T walks the pointee
		}
	}
	if id, ok := ast.Unparen(s.X).(*ast.Ident); ok && t.assignedIn(s.Body, t.info.Uses[id]) {
		// Go evaluates the range operand once; V re-reads a variable the
		// body reassigns (`for k, v in m { m = f(v) }` lost entries)
		ro := t.tmp("ro")
		t.p("%s := unsafe { %s }", ro, x)
		x = ro
	} else if _, isMap := xt.(*types.Map); (isMap || strings.Contains(x, "fn (")) && isCompositeLitExpr(s.X) {
		// (a literal of closures: V drops the `;` after a void closure's
		// last call when the literal is the range operand)
		// `for k, mut v in {..}`: V's map literal is immutable; and
		// `for v in T{..}` reads `T{` as the loop body
		rl := t.tmp("rl")
		t.p("mut %s := %s", rl, x)
		x = rl
	} else if ix, ok := ast.Unparen(s.X).(*ast.IndexExpr); ok && isMapType(t.typeOf(ix.X)) {
		// V 0.5.3: `for v in named_map[k]` emits C indexing on the map
		ri := t.tmp("ri")
		t.p("%s := %s", ri, x)
		x = ri
	} else if !isCompositeLitExpr(s.X) && hasCompositeLit(s.X) {
		// `for v in f(T{..})`: V's parser reads `T{` as the loop body
		// (parentheses do not help); evaluate it first
		rx := t.tmp("rx")
		t.p("mut %s := %s", rx, x)
		x = rx
	}
	var prologue []string
	if kpro != "" {
		prologue = append(prologue, kpro)
	}
	if vpro != "" {
		prologue = append(prologue, vpro)
	}
	switch u := xt.(type) {
	case *types.Basic:
		if u.Info()&types.IsString != 0 {
			if k == "_" {
				if strings.HasPrefix(x, "*") {
					x = "(" + x + ")"
				}
				t.p("%sfor %s in %s.runes_iterator() {", lbl, v, x)
			} else {
				t.ensureRuneHelper()
				ra := t.tmp("ra")
				t.p("%sfor %s in go2v_runes(%s) {", lbl, ra, x)
				prologue = append([]string{k + " := " + ra + ".i", v + " := " + ra + ".r"}, prologue...)
				if v == "_" {
					prologue[1] = "_ = " + ra + ".r"
				}
			}
		} else {
			// integer range (a named int type: both bounds of that type)
			lo := "0"
			if _, named := t.typeOf(s.X).(*types.Named); named {
				// V ranges only over plain integers: loop on an int and
				// convert (k of the named type)
				ri := t.tmp("ri")
				if k != "_" {
					prologue = append([]string{k + " := " + t.vType(t.typeOf(s.X)) + "(" + ri + ")"}, prologue...)
				}
				k, x = ri, "int("+x+")"
			} else if tv := t.info.Types[s.X]; tv.Value != nil {
				if vt := t.vType(tv.Type); vt != "int" && !isUntyped(tv.Type) {
					lo = vt + "(0)"
				}
			}
			t.p("%sfor %s in %s .. %s {", lbl, k, lo, x)
		}
	case *types.Slice, *types.Array:
		if v == "_" {
			if k == "_" {
				t.p("%sfor _ in %s {", lbl, x)
			} else {
				t.p("%sfor %s in 0 .. %s.len {", lbl, k, x)
			}
		} else {
			if el := elemOf(xt); strings.HasPrefix(v, "mut ") && el != nil && isPointerType(el) && isIdentLike(x) && !strings.Contains(x, "(") {
				// `for i, mut p in ptrs`: V binds p as &&T (a returned p
				// derefs once); walk the indexes and copy the pointer
				ik := k
				if ik == "_" {
					ik = t.tmp("ri")
				}
				t.p("%sfor %s in 0 .. %s.len {", lbl, ik, x)
				prologue = append([]string{v + " := " + x + "[" + ik + "]"}, prologue...)
				goto bodyEmit
			}
			if strings.HasPrefix(v, "mut ") {
				if _, lit := ast.Unparen(s.X).(*ast.CompositeLit); lit {
					// V iterates a literal immutably: bind it first
					tmp := t.tmp("rl")
					t.p("mut %s := %s", tmp, x)
					x = tmp
				}
			}
			t.p("%sfor %s, %s in %s {", lbl, k, v, x)
		}
	case *types.Map:
		if _, pm := t.isPMap(xt); pm {
			pk := t.tmp("pk")
			vv := v
			if vv == "_" && k == "_" {
				vv = "_"
			}
			t.p("%sfor %s, %s in %s.rvals() {", lbl, pk, vv, x)
			if k != "_" {
				prologue = append([]string{k + " := " + x + ".keys[" + pk + "] or { panic('go2v: map key') }"}, prologue...)
			}
			break
		}
		t.p("%sfor %s, %s in %s {", lbl, k, v, x)
	case *types.Chan:
		t.p("%sfor {", lbl)
		prologue = append([]string{k + " := <-" + x + " or { break }"}, prologue...)
	case *types.Signature:
		// range over a push iterator: collected eagerly (the yield body
		// cannot carry break/continue/return out of a V closure)
		t.imports["go2v"] = true
		ys, _ := u.Params().At(0).Type().Underlying().(*types.Signature)
		switch {
		case ys == nil || ys.Params().Len() == 0:
			t.p("%sfor _ in go2v.seq0_collect(%s) {", lbl, x)
		case ys.Params().Len() == 1:
			t.p("%sfor %s in go2v.seq_collect[%s](%s) {", lbl, k, t.elemType(ys.Params().At(0).Type()), x)
		default:
			pr := t.tmp("kv")
			t.p("%sfor %s in go2v.seq2_collect[%s, %s](%s) {", lbl, pr, t.elemType(ys.Params().At(0).Type()), t.elemType(ys.Params().At(1).Type()), x)
			var bind []string
			if k != "_" {
				bind = append(bind, k+" := "+pr+".k")
			}
			if v != "_" {
				bind = append(bind, v+" := "+pr+".v")
			}
			prologue = append(bind, prologue...)
		}
	default:
		t.warn(s, "unsupported range over %s", xt)
		t.p("%sfor %s, %s in %s {", lbl, k, v, x)
	}
bodyEmit:
	t.ind++
	for _, p := range prologue {
		t.p("%s", p)
	}
	t.stmtList(s.Body.List)
	t.ind--
	t.p("}")
}

func (t *pkgT) ensureRuneHelper() {
	t.addHelper("runes", `struct Go2vRuneAt {
	i int
	r rune
}

fn go2v_runes(s string) []Go2vRuneAt {
	mut out := []Go2vRuneAt{}
	mut i := 0
	for i < s.len {
		n := utf8_char_len(s[i])
		if n <= 1 || i + n > s.len {
			out << Go2vRuneAt{i, rune(s[i])}
			i++
			continue
		}
		out << Go2vRuneAt{i, s[i..i + n].runes()[0]}
		i += n
	}
	return out
}
`)
}

// ---- switch ----

func (t *pkgT) emitSwitch(s *ast.SwitchStmt) {
	if s.Init != nil {
		t.stmt(s.Init)
	}
	if switchHasBreak(s.Body) {
		closeWrap := t.openBreakWrapper(s.Body)
		defer closeWrap()
	}
	// Decide match vs if-chain.
	useMatch := s.Tag != nil
	hasFall := false
	for _, c := range s.Body.List {
		cc := c.(*ast.CaseClause)
		for _, e := range cc.List {
			if t.info.Types[e].Value == nil {
				useMatch = false
			}
		}
		if len(cc.Body) > 0 {
			if b, ok := cc.Body[len(cc.Body)-1].(*ast.BranchStmt); ok && b.Tok == token.FALLTHROUGH {
				hasFall = true
			}
		}
	}
	if s.Tag != nil {
		if b, ok := t.typeOf(s.Tag).Underlying().(*types.Basic); !ok || b.Info()&(types.IsInteger|types.IsString) == 0 {
			useMatch = false
		}
	}
	if hasFall {
		t.emitSwitchFallthrough(s)
		return
	}
	if useMatch {
		// V match arms must be plain literals or names
		for _, c := range s.Body.List {
			for _, e := range c.(*ast.CaseClause).List {
				if strings.Contains(t.valueExpr(e, t.typeOf(s.Tag), false), "(") {
					useMatch = false
				}
			}
		}
	}
	if useMatch {
		tag := t.expr(s.Tag)
		if strings.Contains(tag, "{") {
			// V cannot parse struct literals in a match subject
			tmp := t.tmp("tag")
			t.p("%s := %s", tmp, tag)
			tag = tmp
		}
		if strings.HasPrefix(tag, "(") && !isParenWrapped(tag) {
			tag = "(" + tag + ")" // V 0.5.3 misparses `match (a << 4) | b {`
		}
		t.p("match %s {", tag)
		t.ind++
		var def *ast.CaseClause
		for _, c := range s.Body.List {
			cc := c.(*ast.CaseClause)
			if cc.List == nil {
				def = cc
				continue
			}
			var vs []string
			for _, e := range cc.List {
				vs = append(vs, t.valueExpr(e, t.typeOf(s.Tag), false))
			}
			t.p("%s {", strings.Join(vs, ", "))
			t.block(cc.Body)
			t.p("}")
		}
		t.p("else {")
		if def != nil {
			t.block(def.Body)
		}
		t.p("}")
		t.ind--
		t.p("}")
		return
	}
	// if-chain
	tag := ""
	if s.Tag != nil {
		tag = t.expr(s.Tag)
		if _, simple := s.Tag.(*ast.Ident); !simple {
			tmp := t.tmp("tag")
			t.p("%s := %s", tmp, tag)
			tag = tmp
		}
	}
	first := true
	nest := 0
	var def *ast.CaseClause
	for _, c := range s.Body.List {
		cc := c.(*ast.CaseClause)
		if cc.List == nil {
			def = cc
			continue
		}
		saved := t.pre
		t.pre = nil
		var conds []string
		for _, e := range cc.List {
			if s.Tag == nil {
				conds = append(conds, t.condOperand(e))
			} else {
				conds = append(conds, tag+" == "+parenIfBinary(e, t.valueExpr(e, t.typeOf(s.Tag), false)))
			}
		}
		pre := t.pre
		t.pre = saved
		cond := joinBalanced(conds, " || ")
		switch {
		case first:
			t.pre = append(t.pre, pre...)
			t.p("if %s {", cond)
			first = false
		case len(pre) > 0:
			// condition needs statements first: nest in the else branch
			t.p("} else {")
			t.ind++
			nest++
			for _, l := range pre {
				t.p("%s", l)
			}
			t.p("if %s {", cond)
		default:
			t.p("} else if %s {", cond)
		}
		t.block(cc.Body)
	}
	if def != nil {
		if first {
			t.p("{")
		} else {
			t.p("} else {")
		}
		t.block(def.Body)
		t.p("}")
	} else if !first {
		t.p("}")
	}
	for ; nest > 0; nest-- {
		t.ind--
		t.p("}")
	}
}

func (t *pkgT) emitSwitchFallthrough(s *ast.SwitchStmt) {
	// lower to a sequence with a fallthrough flag, clauses in source order;
	// default matches when no other case does
	tag := ""
	if s.Tag != nil {
		tag = t.tmp("tag")
		t.p("%s := %s", tag, t.expr(s.Tag))
	}
	matched := t.tmp("matched")
	fall := t.tmp("fall")
	t.p("mut %s := false", matched)
	t.p("mut %s := false", fall)
	conds := map[*ast.CaseClause]string{}
	var all []string
	for _, c := range s.Body.List {
		cc := c.(*ast.CaseClause)
		var cs []string
		for _, e := range cc.List {
			if s.Tag == nil {
				cs = append(cs, t.condOperand(e))
			} else {
				cs = append(cs, tag+" == "+parenIfBinary(e, t.valueExpr(e, t.typeOf(s.Tag), false)))
			}
		}
		if len(cs) > 0 {
			conds[cc] = joinBalanced(cs, " || ")
			all = append(all, cs...)
		}
	}
	for _, c := range s.Body.List {
		cc := c.(*ast.CaseClause)
		cond, ok := conds[cc]
		if !ok {
			cond = "true"
			if len(all) > 0 {
				cond = "!(" + joinBalanced(all, " || ") + ")"
			}
		}
		t.p("if %s || (!%s && (%s)) {", fall, matched, cond)
		t.ind++
		t.p("%s = true", matched)
		t.p("%s = false", fall)
		body := cc.Body
		if len(body) > 0 {
			if b, ok := body[len(body)-1].(*ast.BranchStmt); ok && b.Tok == token.FALLTHROUGH {
				body = body[:len(body)-1]
				t.stmtList(body)
				t.p("%s = true", fall)
				t.ind--
				t.p("}")
				continue
			}
		}
		t.stmtList(body)
		t.ind--
		t.p("}")
	}
	// Go: a switch with a default whose clauses all terminate (or fall
	// through) is a terminating statement; the if chain is not for V
	hasDefault, allTerm := false, true
	for _, c := range s.Body.List {
		cc := c.(*ast.CaseClause)
		if cc.List == nil {
			hasDefault = true
		}
		if n := len(cc.Body); n > 0 {
			if b, ok := cc.Body[n-1].(*ast.BranchStmt); ok && b.Tok == token.FALLTHROUGH {
				continue
			}
		}
		if !terminates(cc.Body) {
			allTerm = false
		}
	}
	if hasDefault && allTerm && !switchHasBreak(s.Body) {
		t.p("panic('unreachable')")
	}
}

func switchHasBreak(b *ast.BlockStmt) bool {
	found := false
	ast.Inspect(b, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
			return false
		case *ast.BranchStmt:
			if x.Tok == token.BREAK && x.Label == nil {
				found = true
			}
		}
		return true
	})
	return found
}

func (t *pkgT) emitTypeSwitch(s *ast.TypeSwitchStmt) {
	if s.Init != nil {
		t.stmt(s.Init)
	}
	var x ast.Expr
	var bind *ast.Ident
	switch a := s.Assign.(type) {
	case *ast.AssignStmt:
		bind = a.Lhs[0].(*ast.Ident)
		x = a.Rhs[0].(*ast.TypeAssertExpr).X
	case *ast.ExprStmt:
		x = a.X.(*ast.TypeAssertExpr).X
	}
	t.dropComplexCases(s.Body)
	t.emitIfaceSwitch(s, x, bind)
}

// dropComplexCases removes complex64/complex128 cases from a type switch:
// V has no complex types, so no value can hold one.
func (t *pkgT) dropComplexCases(body *ast.BlockStmt) {
	isCx := func(e ast.Expr) bool {
		tt := t.typeOf(e)
		if tt == nil {
			return false
		}
		b, ok := tt.Underlying().(*types.Basic)
		return ok && b.Info()&types.IsComplex != 0
	}
	var keep []ast.Stmt
	for _, c := range body.List {
		cc := c.(*ast.CaseClause)
		if cc.List == nil {
			keep = append(keep, c)
			continue
		}
		var l []ast.Expr
		for _, e := range cc.List {
			if !isCx(e) {
				l = append(l, e)
			}
		}
		if len(l) == 0 {
			continue
		}
		cc.List = l
		keep = append(keep, c)
	}
	body.List = keep
}

// emitMatchTypeSwitch is the former match-based translation, kept for
// reference while the if-chain form settles.
func (t *pkgT) emitMatchTypeSwitch(s *ast.TypeSwitchStmt, x ast.Expr, bind *ast.Ident) {
	subj := t.expr(x)
	mutBind := false
	for _, c := range s.Body.List {
		if obj := t.info.Implicits[c]; obj != nil && t.mut[obj] {
			mutBind = true
		}
	}
	{
		// always match on a fresh local: V smart-casts the subject itself
		// (to a synthesized sum type for multi-type arms), and smart casts of
		// range values are not references
		tmp := t.tmp("ts")
		if mutBind {
			t.p("mut %s := %s", tmp, subj)
		} else {
			t.p("%s := %s", tmp, subj)
		}
		subj = tmp
	}
	matchKw := "match "
	if mutBind {
		matchKw = "match mut "
	}
	hasBrk := switchHasBreak(s.Body)
	savedSw := t.swBreak
	if hasBrk {
		lbl := t.tmp("sw")
		t.p("%s: for {", lbl)
		t.ind++
		t.swBreak = lbl
	}
	t.p("%s%s {", matchKw, subj)
	t.ind++
	var def *ast.CaseClause
	for _, c := range s.Body.List {
		cc := c.(*ast.CaseClause)
		if cc.List == nil {
			def = cc
			continue
		}
		var names []string
		for _, e := range cc.List {
			if id, ok := e.(*ast.Ident); ok && id.Name == "nil" {
				if n := t.nilIface(t.typeOf(x)); n != "" {
					names = append(names, n)
				} else {
					t.warn(e, "case nil in type switch not supported")
				}
				continue
			}
			if box, ok := t.errBoxOf(t.typeOf(e)); ok && isErrorType(t.typeOf(x)) {
				names = append(names, box)
				continue
			}
			if ct := t.typeOf(e); t.isIfaceCase(ct, t.typeOf(x)) {
				names = append(names, t.implementerNames(ct)...)
				continue
			}
			names = append(names, t.matchTypeName(t.typeOf(e)))
		}
		if len(names) == 0 {
			continue
		}
		t.p("%s {", strings.Join(names, ", "))
		t.ind++
		if bind != nil {
			if obj := t.info.Implicits[cc]; obj != nil && t.usedIn(obj, cc.Body) {
				val := subj
				if _, ok := t.errBoxOf(obj.Type()); ok && len(cc.List) == 1 && isErrorType(t.typeOf(x)) {
					val += ".v"
				}
				if len(cc.List) == 1 && t.isIfaceCase(obj.Type(), t.typeOf(x)) {
					val = t.vType(obj.Type()) + "(" + val + ")"
				} else if _, isPtr := obj.Type().(*types.Pointer); len(cc.List) == 1 && !isPtr && !isBasicU(obj.Type()) && !types.IsInterface(obj.Type()) && val == subj {
					val = "*" + subj // smart casts yield references; Go binds a copy
				}
				if t.objName(obj) != subj || t.boxed[obj] {
					t.p("%s", t.defineLine(obj, val))
				}
			}
		}
		t.stmtList(cc.Body)
		t.ind--
		t.p("}")
	}
	t.p("else {")
	if def != nil {
		t.ind++
		if bind != nil {
			if obj := t.info.Implicits[def]; obj != nil && t.usedIn(obj, def.Body) {
				t.p("%s := %s", t.objName(obj), subj)
			}
		}
		t.stmtList(def.Body)
		t.ind--
	}
	t.p("}")
	t.ind--
	t.p("}")
	if hasBrk {
		t.p("break")
		t.ind--
		t.p("}")
	}
	t.swBreak = savedSw
}

func (t *pkgT) usedIn(obj types.Object, list []ast.Stmt) bool {
	found := false
	for _, s := range list {
		ast.Inspect(s, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok && t.info.Uses[id] == obj {
				found = true
			}
			return !found
		})
	}
	return found
}

// matchTypeName renders a type for `is`/`as`/match branches.
func (t *pkgT) matchTypeName(ty types.Type) string {
	if p, ok := ty.(*types.Pointer); ok {
		return t.vType(p.Elem())
	}
	return t.vType(ty)
}

// ---- defer ----

func (t *pkgT) emitDeferSetup(body *ast.BlockStmt) {
	nested := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.DeferStmt:
			_ = x
		case *ast.BlockStmt:
			if x != body {
				ast.Inspect(x, func(m ast.Node) bool {
					if _, ok := m.(*ast.FuncLit); ok {
						return false
					}
					if _, ok := m.(*ast.DeferStmt); ok {
						nested = true
					}
					return !nested
				})
				return false
			}
		}
		return true
	})
	if len(t.fn.named) > 0 {
		// deferred calls may change named results: run them before returning
		ast.Inspect(body, func(n ast.Node) bool {
			if _, ok := n.(*ast.FuncLit); ok {
				return false
			}
			if _, ok := n.(*ast.DeferStmt); ok {
				nested = true
				t.fn.defersBeforeReturn = true
			}
			return true
		})
	}
	if !nested {
		return
	}
	ds := t.tmp("defers")
	t.fn.deferStack = ds
	t.addHelper("deferfn", "type Go2vDeferFn = fn ()\n")
	t.p("mut %s := []Go2vDeferFn{}", ds)
	t.p("defer {")
	t.p("\tfor di_ := %s.len - 1; di_ >= 0; di_-- {", ds)
	t.p("\t\t%s[di_]()", ds)
	t.p("\t}")
	t.p("}")
}

func (t *pkgT) emitDefer(s *ast.DeferStmt) {
	call := s.Call
	// defer func() { ... }()
	if fl, ok := call.Fun.(*ast.FuncLit); ok && len(call.Args) == 0 && t.fn.deferStack == "" && !containsReturn(fl.Body) && !containsDefer(fl.Body) && !containsLoop(fl.Body) {
		t.p("defer {")
		saved := t.fn
		t.fn = &funcCtx{sig: t.info.Types[fl].Type.(*types.Signature), parent: saved, errRename: saved.errRename}
		t.block(fl.Body.List)
		t.fn = saved
		t.p("}")
		return
	}
	// evaluate arguments now, as Go does, by binding them to temporaries
	nc := *call
	nc.Args = make([]ast.Expr, len(call.Args))
	var sig *types.Signature
	if ft := t.info.Types[call.Fun].Type; ft != nil {
		sig, _ = ft.Underlying().(*types.Signature) // (also a named func type)
	}
	if inner, ok := ast.Unparen(call.Fun).(*ast.CallExpr); ok {
		// defer f(x)(): Go evaluates f(x) now and defers only the call of
		// the function it returns
		tmp := t.tmp("dfn")
		ft := t.typeOf(inner)
		t.p("%s := %s", tmp, t.expr(inner))
		fid := t.synthIdent(tmp, ft)
		fid.NamePos = call.Pos() // keeps the temp outside the call's span for capture analysis
		nc.Fun = fid
	} else if fl, ok := call.Fun.(*ast.FuncLit); ok && containsLoop(fl.Body) {
		// V rejects `break` anywhere inside a defer block, even in a
		// nested closure: build the closure first, defer only its call
		tmp := t.tmp("dfn")
		ft := t.typeOf(fl)
		t.p("%s := %s", tmp, t.expr(fl))
		fid := t.synthIdent(tmp, ft)
		fid.NamePos = call.Pos()
		nc.Fun = fid
	}
	for i, a := range call.Args {
		nc.Args[i] = a
		if t.info.Types[a].Value != nil {
			continue
		}
		if _, isLit := a.(*ast.FuncLit); isLit {
			continue
		}
		tmp := t.tmp("darg")
		at := t.typeOf(a)
		var pt types.Type
		if sig != nil && i < sig.Params().Len() && !(sig.Variadic() && i >= sig.Params().Len()-1) {
			pt = sig.Params().At(i).Type()
			at = pt
		}
		mutArg := sig != nil && i < sig.Params().Len() && t.mutParam[sig.Params().At(i)] && !t.copyParm[sig.Params().At(i)]
		if _, pm := t.isPMap(t.typeOf(a)); pm {
			mutArg = true // PMap operations take a mut receiver
		}
		if mutArg {
			v := t.valueExpr(a, pt, false)
			if _, isSl := at.Underlying().(*types.Slice); isSl && isIdentLike(v) {
				v = "unsafe { " + v + " }" // V: `mut a2 := a1` wants clone; Go shares
			}
			t.p("mut %s := %s", tmp, v)
		} else {
			t.p("%s := %s", tmp, t.valueExpr(a, pt, false))
		}
		id := t.synthIdent(tmp, at)
		if mutArg {
			t.mut[t.info.Uses[id]] = true
		}
		nc.Args[i] = id
	}
	call = &nc
	t.info.Types[call] = t.info.Types[s.Call]
	callStr := ""
	if t.isResultCall(call) {
		callStr = t.rawExpr(call) + " or {}"
		if z := t.resultZeros(t.info.Types[call.Fun].Type.Underlying().(*types.Signature)); z != "" {
			callStr = "_ := " + t.rawExpr(call) + " or { " + z + " }"
		}
	} else {
		callStr = t.expr(call)
	}
	if t.fn.deferStack != "" {
		caps := t.capturesOf(call)
		// through a variable: V 0.5.3 frees a closure literal pushed
		// straight into an array at the end of its scope
		dc := t.tmp("dc")
		t.p("%s := fn %s() {", dc, capList(caps))
		t.p("\t%s", callStr)
		t.p("}")
		t.p("%s << %s", t.fn.deferStack, dc)
		return
	}
	t.p("defer {")
	t.p("\t%s", callStr)
	t.p("}")
}

// synthIdent makes an identifier bound to a fresh variable named name.
func (t *pkgT) synthIdent(name string, ty types.Type) *ast.Ident {
	id := ast.NewIdent(name)
	v := types.NewVar(token.NoPos, t.pkg, name, ty)
	t.info.Uses[id] = v
	t.info.Types[id] = types.TypeAndValue{Type: ty}
	t.nm.names[v] = name
	return id
}

func nonEmpty(xs []string) []string {
	var out []string
	for _, x := range xs {
		if x != "" {
			out = append(out, x)
		}
	}
	return out
}

func capList(caps []string) string {
	if len(caps) == 0 {
		return ""
	}
	seen := map[string]bool{}
	var out []string
	for _, c := range caps {
		if !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return "[" + strings.Join(out, ", ") + "] "
}

func containsReturn(b *ast.BlockStmt) bool {
	found := false
	ast.Inspect(b, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ReturnStmt:
			found = true
		}
		return !found
	})
	return found
}

// capturesOf lists local variables referenced in n but declared outside it.
func (t *pkgT) capturesOf(n ast.Node) []string {
	caps, _ := t.capturesOfObjs(n)
	return caps
}

// capturesOfObjs is capturesOf plus the captured objects, in order.
func (t *pkgT) capturesOfObjs(n ast.Node) ([]string, []types.Object) {
	var caps []string
	var objs []types.Object
	seen := map[types.Object]bool{}
	ast.Inspect(n, func(m ast.Node) bool {
		id, ok := m.(*ast.Ident)
		if !ok {
			return true
		}
		obj := t.info.Uses[id]
		v, ok := obj.(*types.Var)
		if !ok || v.IsField() || seen[obj] {
			return true
		}
		if obj.Parent() == t.pkg.Scope() || obj.Parent() == types.Universe || obj.Pkg() != t.pkg {
			return true
		}
		if obj.Pos() >= n.Pos() && obj.Pos() < n.End() {
			return true
		}
		if t.fn != nil && t.fn.errRename[obj] != "" {
			return true
		}
		if isErrorType(obj.Type()) && !t.errVar[obj] {
			return true
		}
		seen[obj] = true
		name := t.objName(obj)
		_, isParam := t.paramSet[obj]
		if isParam && t.isPtrToNonStruct(obj.Type()) && !t.copyParm[obj] && !t.mutParam[obj] && !t.boxed[obj] {
			// immutable V parameter (e.g. *T written through unsafe deref)
		} else if _, isSl := obj.Type().Underlying().(*types.Slice); isSl && isParam && t.copyParm[obj] && !t.writesIn(n, obj) {
			// read-only capture (V mis-derefs mut slice captures in nested closures)
		} else if _, isB := obj.Type().Underlying().(*types.Basic); isB && !t.boxed[obj] && !t.writesIn(n, obj) {
			// read-only scalar: V 0.5.3 prints the address for x.str() of a
			// `mut x` capture
		} else if t.mut[obj] || t.mutParam[obj] || t.boxed[obj] || (isParam && isDuckParam(v)) {
			// (duck params are `mut` copies: their methods may need it)
			name = "mut " + name
		}
		caps = append(caps, name)
		objs = append(objs, obj)
		return true
	})
	return caps, objs
}

// ---- select ----

func (t *pkgT) emitSelect(s *ast.SelectStmt) {
	if len(s.Body.List) == 0 {
		// select {}: block forever
		t.p("go2v.block_forever()")
		return
	}
	if selectNeedsPoll(s) {
		t.emitPollSelect(s)
		return
	}
	// V 0.5.2 crashes compiling a select whose send arms appear before a
	// receive arm. Go polls ready arms in random order, so reordering arms
	// (receive first, then send, then default) preserves Go semantics.
	var recv, send, deft []*ast.CommClause
	for _, c := range s.Body.List {
		cc := c.(*ast.CommClause)
		switch cc.Comm.(type) {
		case nil:
			deft = append(deft, cc)
		case *ast.SendStmt:
			send = append(send, cc)
		default:
			recv = append(recv, cc)
		}
	}
	var prologue []string
	type selArm struct {
		cc   *ast.CommClause
		head string
		pre  string
	}
	var arms []selArm
	for _, cc := range append(append(recv, send...), deft...) {
		var head, armPre string
		switch comm := cc.Comm.(type) {
		case nil:
			head = "else {"
		case *ast.SendStmt:
			// hoist non-identifier send values; Go evaluates every select
			// operand up front, so doing it before the select matches Go
			pre, val := t.selectSendValue(comm.Value, comm.Chan)
			if pre != "" {
				prologue = append(prologue, pre)
			}
			chs := t.expr(comm.Chan)
			if !isPlainIdent(chs) {
				tmp := t.tmp("sc")
				prologue = append(prologue, tmp+" := "+chs)
				chs = tmp
			}
			head = chs + " <- " + val + " {"
			// wake selects parked in go2v.sel_park
			t.imports["go2v"] = true
			armPre = "go2v.sel_notify()"
		case *ast.ExprStmt, *ast.AssignStmt:
			// V requires a predefined channel in a select key; Go
			// evaluates the operand up front anyway
			ch, lhs, tok := selRecv(comm)
			cs := t.expr(ch)
			if !isPlainIdent(cs) {
				tmp := t.tmp("sc")
				prologue = append(prologue, tmp+" := "+cs)
				cs = tmp
			}
			if lhs == nil {
				head = "_ := <-" + cs + " {"
			} else {
				ln := t.lhsName(lhs[0], tok == token.DEFINE)
				if tok == token.DEFINE && strings.HasPrefix(ln, "mut ") {
					// V 0.5.3 drops `mut` on a select key: bind a temp
					tmp := t.tmp("sv")
					head = tmp + " := <-" + cs + " {"
					armPre = ln + " := " + tmp
				} else {
					head = ln + " " + tok.String() + " <-" + cs + " {"
				}
			}
		}
		arms = append(arms, selArm{cc, head, armPre})
	}
	for _, p := range prologue {
		t.p("%s", p)
	}
	t.withBreakWrapper(s.Body, func() {
		t.p("select {")
		t.ind++
		for _, a := range arms {
			t.p("%s", a.head)
			if a.pre != "" {
				t.ind++
				t.p("%s", a.pre)
				t.ind--
			}
			t.block(a.cc.Body)
			t.p("}")
		}
		t.ind--
		t.p("}")
	})
}

// condOperand renders e for joining with ||, parenthesising && chains.
func (t *pkgT) condOperand(e ast.Expr) string {
	s := t.expr(e)
	if b, ok := ast.Unparen(e).(*ast.BinaryExpr); ok && b.Op == token.LAND {
		return "(" + s + ")"
	}
	return s
}

func isBasicU(tt types.Type) bool {
	_, ok := tt.Underlying().(*types.Basic)
	return ok
}

func (t *pkgT) anyDeref(lhs []ast.Expr) bool {
	for _, l := range lhs {
		if _, ok := ast.Unparen(l).(*ast.StarExpr); ok {
			return true
		}
	}
	return false
}

// tupleCallOnTarget reports whether a parallel assignment calls a method on
// one of the variables it assigns (Go: i, e = i-1, e.Next()). V 0.5.2 passes
// the address of the target variable instead of its value to such a call, so
// the caller must lower the right-hand side through temps.
func (t *pkgT) tupleCallOnTarget(s *ast.AssignStmt) bool {
	if len(s.Lhs) < 2 || len(s.Rhs) != len(s.Lhs) {
		return false
	}
	targets := map[string]bool{}
	for _, l := range s.Lhs {
		targets[t.lhsName(l, false)] = true
	}
	for _, r := range s.Rhs {
		hit := false
		ast.Inspect(r, func(n ast.Node) bool {
			if hit {
				return false
			}
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := ast.Unparen(call.Fun).(*ast.SelectorExpr)
			if !ok {
				return true
			}
			ast.Inspect(sel.X, func(m ast.Node) bool {
				if id, ok := m.(*ast.Ident); ok && targets[t.expr(id)] {
					hit = true
					return false
				}
				return !hit
			})
			return !hit
		})
		if hit {
			return true
		}
	}
	return false
}

// retValue renders a returned value. In V multi-returns, a pointer param
// declared `mut x T` must be turned back into a reference explicitly.
func (t *pkgT) retValue(r ast.Expr, rt types.Type, multi bool) string {
	if multi && isErrorType(rt) {
		// V rejects IError inside a multi-return: box it (see resultString)
		t.imports["go2v"] = true
		v := "IError(none)"
		if !t.info.Types[r].IsNil() {
			v = t.errExpr(r)
		}
		return "go2v.ErrV{e: " + v + "}"
	}
	if _, isPtr := rt.(*types.Pointer); isPtr && multi && t.derefdIdent(r) {
		return "unsafe { " + t.vType(rt) + "(voidptr(&" + t.expr(r) + ")) }"
	}
	if _, isPtr := rt.(*types.Pointer); isPtr {
		if id, ok := ast.Unparen(r).(*ast.Ident); ok && t.fn != nil && t.fn.sig != nil {
			if v, ok := t.info.Uses[id].(*types.Var); ok && t.isParamOf(v, t.fn.sig) && (!t.derefdIdent(r) || !multi) {
				// (a derefd `mut c T` param too: V 0.5.3 says c may be on the stack)
				// V's escape check rejects returning a pointer param
				// unless its type is @[heap]
				if e := t.expr(r); !strings.HasPrefix(e, "unsafe {") {
					return "unsafe { " + e + " }"
				}
			}
		}
	}
	if id, ok := ast.Unparen(r).(*ast.Ident); ok && multi && types.IsInterface(rt) {
		if st := t.typeOf(id); st != nil && types.Identical(st, rt) {
			if _, isVar := t.info.Uses[id].(*types.Var); isVar {
				// V double-derefs a `mut` interface param in a multi-return
				t.imports["go2v"] = true
				return "go2v.cpi(" + t.expr(id) + ")"
			}
		}
	}
	if id, ok := ast.Unparen(r).(*ast.Ident); ok && t.fn != nil && t.fn.sig != nil && t.fn.sig.Recv() != nil {
		if _, isPtr := rt.(*types.Pointer); isPtr && (t.info.Uses[id] == t.fn.sig.Recv() || (t.isParamOf(t.info.Uses[id], t.fn.sig) && !t.mutParam[t.info.Uses[id]])) {
			// V refuses returning a pointer receiver of a non-@[heap] type
			return "unsafe { " + t.expr(id) + " }"
		}
	}
	return t.valueExpr(r, rt, false)
}

// assignOrDefine stores val into l, declaring l when define introduces it.
func (t *pkgT) assignOrDefine(l ast.Expr, val string, define bool) {
	if id, ok := l.(*ast.Ident); ok && id.Name == "_" {
		return
	}
	if define && t.isNewDef(l) {
		t.p("%s", t.defineLine(t.info.Defs[l.(*ast.Ident)], val))
		return
	}
	t.emitStore(l, val)
}

func (t *pkgT) isPtrToNonStruct(tt types.Type) bool {
	p, ok := tt.(*types.Pointer)
	if !ok {
		return false
	}
	_, isStruct := p.Elem().Underlying().(*types.Struct)
	return !isStruct
}

// writesIn reports whether n assigns to obj or its contents, takes its
// address, or calls anything on it.
func (t *pkgT) writesIn(n ast.Node, obj types.Object) bool {
	found := false
	is := func(e ast.Expr) bool {
		root, _ := t.rootIdent(e)
		return root != nil && t.info.Uses[root] == obj
	}
	ast.Inspect(n, func(m ast.Node) bool {
		switch x := m.(type) {
		case *ast.AssignStmt:
			for _, l := range x.Lhs {
				if is(l) {
					found = true
				}
			}
		case *ast.IncDecStmt:
			if is(x.X) {
				found = true
			}
		case *ast.UnaryExpr:
			if x.Op == token.AND && is(x.X) {
				found = true
			}
		case *ast.CallExpr:
			sig, _ := t.typeOf(x.Fun).(*types.Signature)
			for i, a := range x.Args {
				if !is(a) {
					continue
				}
				if sig != nil && sig.Params().Len() > 0 {
					j := min(i, sig.Params().Len()-1)
					pt := sig.Params().At(j).Type()
					if sig.Variadic() && j == sig.Params().Len()-1 && !x.Ellipsis.IsValid() {
						pt = pt.(*types.Slice).Elem()
					}
					if types.IsInterface(pt) {
						continue // boxed: read only
					}
				}
				found = true
			}
			if sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr); ok && is(sel.X) {
				found = true
			}
		}
		return !found
	})
	return found
}

// objOfName finds the parameter of the current function whose V name is v.
func (t *pkgT) objOfName(v string) types.Object {
	for obj := range t.paramSet {
		if t.objName(obj) == v && t.fn != nil && t.fn.sig != nil {
			for i := 0; i < t.fn.sig.Params().Len(); i++ {
				if t.fn.sig.Params().At(i) == obj {
					return obj
				}
			}
		}
	}
	return nil
}

// anySliceExpr reports a slice expression anywhere in es.
func anySliceExpr(es []ast.Expr) bool {
	found := false
	for _, e := range es {
		ast.Inspect(e, func(n ast.Node) bool {
			if _, ok := n.(*ast.SliceExpr); ok {
				found = true
			}
			return !found
		})
	}
	return found
}

// parenIfBinary parenthesizes v, the rendering of e, when e is a binary
// expression: `switch true { case c == '_': }` must compare true == (c == '_').
func parenIfBinary(e ast.Expr, v string) string {
	if _, ok := ast.Unparen(e).(*ast.BinaryExpr); ok {
		return "(" + v + ")"
	}
	return v
}

// anyResultCall reports whether one of es is a call returning a V result
// (those need the assignment lowering's or-blocks).
func (t *pkgT) anyResultCall(es []ast.Expr) bool {
	for _, e := range es {
		if t.isResultCall(e) {
			return true
		}
	}
	return false
}

// tupleErrPos reports, for a call returning a V tuple, which tuple slots
// hold a boxed error (go2v.ErrV); nil when none do.
func (t *pkgT) tupleErrPos(call ast.Expr) []bool {
	c, ok := ast.Unparen(call).(*ast.CallExpr)
	if !ok {
		return nil
	}
	tv, ok := t.info.Types[c.Fun]
	if !ok || tv.IsType() || tv.Type == nil {
		return nil
	}
	sig, ok := tv.Type.Underlying().(*types.Signature)
	if !ok {
		return nil
	}
	n := sig.Results().Len()
	if isResultSig(sig) {
		n--
	}
	if n < 2 {
		return nil
	}
	var pos []bool
	any := false
	for i := 0; i < n; i++ {
		e := isErrorType(sig.Results().At(i).Type())
		pos = append(pos, e)
		any = any || e
	}
	if !any {
		return nil
	}
	return pos
}

// emitTupleAssignErrV destructures a tuple whose error slots are boxed.
func (t *pkgT) emitTupleAssignErrV(vals []ast.Expr, rhs string, define bool, pos []bool) {
	var tmps []string
	for i := range vals {
		if i < len(pos) && !pos[i] {
			if id, ok := vals[i].(*ast.Ident); ok && id.Name == "_" {
				tmps = append(tmps, "_")
				continue
			}
		}
		tmps = append(tmps, t.tmp("tv"))
	}
	t.p("%s := %s", strings.Join(tmps, ", "), rhs)
	for i, v := range vals {
		if tmps[i] == "_" {
			continue
		}
		val := tmps[i]
		if i < len(pos) && pos[i] {
			val += ".e"
		}
		t.emitTupleAssign([]ast.Expr{v}, val, define && t.isNewDef(v))
	}
}

func (t *pkgT) allBlankIdents(es []ast.Expr) bool {
	for _, e := range es {
		if id, ok := e.(*ast.Ident); !ok || id.Name != "_" {
			return false
		}
	}
	return true
}

// emitBufWriteAssign lowers `n, err = buf.WriteX(v)` on bytes.Buffer and
// strings.Builder (V builders: no error, some return nothing): the call
// becomes a statement, n the written length and err nil.
func (t *pkgT) emitBufWriteAssign(s *ast.AssignStmt, define bool) bool {
	if len(s.Lhs) != 2 || len(s.Rhs) != 1 {
		return false
	}
	c, ok := ast.Unparen(s.Rhs[0]).(*ast.CallExpr)
	if !ok {
		return false
	}
	if fn := t.calleeFunc(c); fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "fmt" && strings.HasPrefix(fn.Name(), "Fprint") {
		// n, err := fmt.Fprintf(w, ...): the generic-writer template
		// swallows the error; keep it
		call := t.expr(s.Rhs[0])
		if !strings.HasSuffix(call, " or { 0 }") {
			return false
		}
		ev, nv := t.tmp("we"), t.tmp("wn")
		t.p("mut %s := IError(none)", ev)
		t.p("%s := %s or { %s = err; 0 }", nv, strings.TrimSuffix(call, " or { 0 }"), ev)
		if id, ok := s.Lhs[0].(*ast.Ident); !ok || id.Name != "_" {
			t.assignOrDefine(s.Lhs[0], nv, define && t.isNewDef(s.Lhs[0]))
		} else {
			t.p("_ = %s", nv)
		}
		if id, ok := s.Lhs[1].(*ast.Ident); !ok || id.Name != "_" {
			t.assignOrDefine(s.Lhs[1], ev, define && t.isNewDef(s.Lhs[1]))
		}
		return true
	}
	if len(c.Args) != 1 {
		return false
	}
	sel, ok := ast.Unparen(c.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	m, ok := t.info.Uses[sel.Sel].(*types.Func)
	if !ok || m.Type().(*types.Signature).Recv() == nil {
		return false
	}
	rn, ok := derefType(m.Type().(*types.Signature).Recv().Type()).(*types.Named)
	if !ok || rn.Obj().Pkg() == nil {
		return false
	}
	key := rn.Obj().Pkg().Path() + "." + rn.Obj().Name()
	if key != "bytes.Buffer" && key != "strings.Builder" {
		return false
	}
	var n string
	switch m.Name() {
	case "Write", "WriteString":
		tmp := t.tmp("wv")
		t.p("%s := %s", tmp, t.expr(c.Args[0]))
		n = tmp + ".len"
	case "WriteRune":
		tmp := t.tmp("wr")
		t.p("%s := %s", tmp, t.expr(c.Args[0]))
		n = "rune(" + tmp + ").str().len"
	default:
		return false
	}
	if call := t.expr(s.Rhs[0]); strings.HasSuffix(call, " or { 0 }") {
		t.p("_ := %s", call)
	} else {
		t.p("%s", call)
	}
	if id, ok := s.Lhs[0].(*ast.Ident); !ok || id.Name != "_" {
		t.assignOrDefine(s.Lhs[0], n, define && t.isNewDef(s.Lhs[0]))
	}
	if id, ok := s.Lhs[1].(*ast.Ident); !ok || id.Name != "_" {
		t.assignOrDefine(s.Lhs[1], "IError(none)", define && t.isNewDef(s.Lhs[1]))
	}
	return true
}

// typeSetHasString reports whether tp's constraint admits a string type
// ([]byte | string): such values need a byte view to be appended.
func typeSetHasString(tp *types.TypeParam) bool {
	it, ok := tp.Constraint().Underlying().(*types.Interface)
	if !ok {
		return false
	}
	for i := 0; i < it.NumEmbeddeds(); i++ {
		u, ok := it.EmbeddedType(i).(*types.Union)
		if !ok {
			if b, ok := it.EmbeddedType(i).Underlying().(*types.Basic); ok && b.Info()&types.IsString != 0 {
				return true
			}
			continue
		}
		for j := 0; j < u.Len(); j++ {
			if b, ok := u.Term(j).Type().Underlying().(*types.Basic); ok && b.Info()&types.IsString != 0 {
				return true
			}
		}
	}
	return false
}

// sigGeneric reports whether sig belongs to a generic function or a method
// of a generic type.
func sigGeneric(sig *types.Signature) bool {
	if sig.TypeParams().Len() > 0 || sig.RecvTypeParams().Len() > 0 {
		return true
	}
	return false
}

// calleeFunc returns the function or method a call invokes statically.
func (t *pkgT) calleeFunc(c *ast.CallExpr) *types.Func {
	switch f := ast.Unparen(c.Fun).(type) {
	case *ast.Ident:
		fn, _ := t.info.Uses[f].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		fn, _ := t.info.Uses[f.Sel].(*types.Func)
		return fn
	}
	return nil
}

func selectTerminates(s *ast.SelectStmt) bool {
	if len(s.Body.List) == 0 || hasBreak(s.Body) {
		return false
	}
	for _, c := range s.Body.List {
		if !terminates(c.(*ast.CommClause).Body) {
			return false
		}
	}
	return true
}

func isBlank(e ast.Expr) bool {
	id, ok := e.(*ast.Ident)
	return ok && id.Name == "_"
}

func isStructUnder(tt types.Type) bool {
	_, ok := tt.Underlying().(*types.Struct)
	return ok
}

// containsDefer reports a defer statement in body outside nested function
// literals (V rejects nested defer blocks).
func containsDefer(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.DeferStmt:
			found = true
		}
		return !found
	})
	return found
}

func isTypeParam(tt types.Type) bool {
	_, ok := tt.(*types.TypeParam)
	return ok
}

// isParamOf reports whether o is one of sig's parameters.
func (t *pkgT) isParamOf(o types.Object, sig *types.Signature) bool {
	for i := 0; o != nil && i < sig.Params().Len(); i++ {
		if sig.Params().At(i) == o {
			return true
		}
	}
	return false
}

// emitTupleReturnConv renders `return f()` whose tuple types differ from
// the result types (*T into an interface): V returns the tuple unconverted,
// so destructure into temps and convert each. n counts the non-error slots.
func (t *pkgT) emitTupleReturnConv(call ast.Expr, sig *types.Signature, n int, bang string) bool {
	tu, ok := t.typeOf(call).(*types.Tuple)
	if !ok || tu.Len() < n {
		return false
	}
	same := true
	for i := 0; i < n; i++ {
		if !types.Identical(tu.At(i).Type(), sig.Results().At(i).Type()) {
			same = false
		}
	}
	if same {
		return false
	}
	var names, vs []string
	for i := 0; i < n; i++ {
		nm := t.tmp("rt")
		names = append(names, nm)
		id := ast.NewIdent(nm)
		v := types.NewVar(call.Pos(), t.pkg, nm, tu.At(i).Type())
		t.info.Uses[id] = v
		t.info.Types[id] = types.TypeAndValue{Type: v.Type()}
		t.nm.names[v] = nm
		vs = append(vs, t.retValue(id, sig.Results().At(i).Type(), n > 1))
	}
	rhs := t.expr(call)
	if bang != "" {
		rhs = t.stripTemplateOr(t.rawExpr(call)) + bang
	}
	t.p("%s := %s", strings.Join(names, ", "), rhs)
	t.p("return %s", strings.Join(vs, ", "))
	return true
}

// anyFixedArray reports whether a target holds a V fixed array (C cannot
// assign arrays in V's parallel-assignment temps).
func (t *pkgT) anyFixedArray(lhs []ast.Expr) bool {
	for _, l := range lhs {
		if ty := t.typeOf(l); ty == nil {
			continue
		} else if at, ok := ty.Underlying().(*types.Array); ok && !t.loweredArray(at) {
			return true
		}
	}
	return false
}

// containsLoop reports a for/range statement in body outside nested
// function literals: V rejects break (also `or { break }` of a channel
// range) inside defer blocks, so such deferred literals run as closures.
func containsLoop(body *ast.BlockStmt) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.FuncLit:
			return false
		case *ast.ForStmt, *ast.RangeStmt:
			found = true
		}
		return !found
	})
	return found
}

// joinBalanced joins conditions with op, nesting long lists as a balanced
// tree: V's checker stops at 40 nested expression levels.
func joinBalanced(xs []string, op string) string {
	if len(xs) <= 16 {
		return strings.Join(xs, op)
	}
	m := len(xs) / 2
	return "(" + joinBalanced(xs[:m], op) + ")" + op + "(" + joinBalanced(xs[m:], op) + ")"
}

// anyPMapIndex reports a PMap element among lhs: its store is a set()
// call, which cannot take part in a parallel assignment.
func (t *pkgT) anyPMapIndex(lhs []ast.Expr) bool {
	for _, l := range lhs {
		if ix, ok := ast.Unparen(l).(*ast.IndexExpr); ok {
			if _, pm := t.isPMap(t.typeOf(ix.X)); pm {
				return true
			}
		}
	}
	return false
}

// droppedShimFields are fields of shim structs that go2v does not model
// (HTTP/2 negotiation): plain assignments to them are dropped.
var droppedShimFields = map[string]bool{
	"net/http.Transport.TLSNextProto": true,
}

func (t *pkgT) droppedShimFieldAssign(s *ast.AssignStmt) bool {
	if len(s.Lhs) != 1 || s.Tok != token.ASSIGN {
		return false
	}
	se, ok := ast.Unparen(s.Lhs[0]).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	sel := t.info.Selections[se]
	if sel == nil || sel.Kind() != types.FieldVal {
		return false
	}
	rn, ok := derefType(sel.Recv()).(*types.Named)
	if !ok || rn.Obj().Pkg() == nil {
		return false
	}
	return droppedShimFields[rn.Obj().Pkg().Path()+"."+rn.Obj().Name()+"."+se.Sel.Name]
}

func hasCompositeLit(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if _, ok := n.(*ast.CompositeLit); ok {
			found = true
		}
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		return !found
	})
	return found
}

func isCompositeLitExpr(e ast.Expr) bool {
	_, ok := ast.Unparen(e).(*ast.CompositeLit)
	return ok
}

// anySelfMethodCall: `a, b = a.m(), b.m()` on string variables; V's cgen
// takes the receivers' addresses as temporaries of the wrong type.
func (t *pkgT) anySelfMethodCall(s *ast.AssignStmt) bool {
	if len(s.Lhs) < 2 {
		return false
	}
	names := map[string]bool{}
	for _, l := range s.Lhs {
		if id, ok := ast.Unparen(l).(*ast.Ident); ok {
			names[id.Name] = true
		}
	}
	for _, r := range s.Rhs {
		if c, ok := ast.Unparen(r).(*ast.CallExpr); ok {
			// receivers, and args of std calls that map to string methods
			// (strings.TrimSpace(a) -> a.trim_space())
			cands := append([]ast.Expr{}, c.Args...)
			if se, ok := ast.Unparen(c.Fun).(*ast.SelectorExpr); ok {
				cands = append(cands, se.X)
			}
			for _, x := range cands {
				if id, ok := ast.Unparen(x).(*ast.Ident); ok && names[id.Name] {
					if b, ok := t.typeOf(id).Underlying().(*types.Basic); ok && b.Info()&types.IsString != 0 {
						return true
					}
				}
			}
		}
	}
	return false
}

func elemOf(tt types.Type) types.Type {
	switch u := tt.(type) {
	case *types.Slice:
		return u.Elem()
	case *types.Array:
		return u.Elem()
	}
	return nil
}

func isPointerType(tt types.Type) bool {
	_, ok := tt.Underlying().(*types.Pointer)
	return ok
}

// assignedIn reports whether body assigns obj (plain or op assignment).
func (t *pkgT) assignedIn(body ast.Node, obj types.Object) bool {
	if obj == nil || body == nil {
		return false
	}
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if found {
			return false
		}
		if a, ok := n.(*ast.AssignStmt); ok {
			for _, l := range a.Lhs {
				if id, ok := ast.Unparen(l).(*ast.Ident); ok && (t.info.Uses[id] == obj) {
					found = true
				}
			}
		}
		return true
	})
	return found
}

// storesThrough reports whether body assigns through *obj (`*p = v`).
func storesThrough(info *types.Info, body ast.Node, obj types.Object) bool {
	found := false
	ast.Inspect(body, func(n ast.Node) bool {
		if as, ok := n.(*ast.AssignStmt); ok {
			for _, l := range as.Lhs {
				if st, ok := ast.Unparen(l).(*ast.StarExpr); ok {
					if id, ok := ast.Unparen(st.X).(*ast.Ident); ok && info.Uses[id] == obj {
						found = true
					}
				}
			}
		}
		return !found
	})
	return found
}

var boxReadRe = regexp.MustCompile(`^[a-z_][a-z0-9_]*\.v$`)

// isParenWrapped reports whether s is one parenthesized expression.
func isParenWrapped(s string) bool {
	if !strings.HasPrefix(s, "(") || !strings.HasSuffix(s, ")") {
		return false
	}
	d := 0
	for i, c := range s {
		switch c {
		case '(':
			d++
		case ')':
			d--
			if d == 0 && i != len(s)-1 {
				return false
			}
		}
	}
	return true
}
