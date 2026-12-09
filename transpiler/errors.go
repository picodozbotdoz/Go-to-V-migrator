package transpiler

import (
	"go/ast"
	"go/token"
	"go/types"
)

// errPattern describes `x, err := call; if err != nil { body }` folded into
// `x := call or { body }` (or `call!` when body only propagates err).
type errPattern struct {
	assign *ast.AssignStmt // nil for if-init form
	ifs    *ast.IfStmt
	errObj types.Object
}

// errCompare renders mixed `err == concreteErr` comparisons by converting
// the concrete side to IError (Go permits comparing an error interface with
// any error implementer; V rejects IError == concrete). The wrap goes through
// valueExpr, so constants, ErrBox-needing named types and pointers are all
// handled by the regular error-target conversion. Pure error == error stays
// on V's native comparison and nil is handled by nilCompare.
func (t *pkgT) errCompare(x *ast.BinaryExpr, lt, rt types.Type) (string, bool) {
	if (x.Op != token.EQL && x.Op != token.NEQ) || isErrorType(lt) == isErrorType(rt) {
		return "", false
	}
	it := lt
	if isErrorType(rt) {
		it = rt
	}
	concrete := x.Y
	if isErrorType(rt) {
		concrete = x.X
	}
	st := t.typeOf(concrete)
	if st == nil || types.IsInterface(st) {
		return "", false
	}
	return t.ierrEq(t.valueExpr(x.X, it, false), t.valueExpr(x.Y, it, false), x.Op == token.NEQ), true
}

// ierrEq compares two IError values through go2v.ierr_eq: V 0.5.3 emits
// invalid C for `e == IError(Lit{..})` (it casts the literal to IError*).
func (t *pkgT) ierrEq(a, b string, neq bool) string {
	t.imports["go2v"] = true
	s := "go2v.ierr_eq(" + a + ", " + b + ")"
	if neq {
		s = "!" + s
	}
	return s
}

// isResultCall reports whether e is a call whose Go signature ends in error.
func (t *pkgT) isResultCall(e ast.Expr) bool {
	c, ok := ast.Unparen(e).(*ast.CallExpr)
	if !ok {
		return false
	}
	tv, okT := t.info.Types[c.Fun]
	if !okT || tv.IsType() {
		return false
	}
	// ok2: V 0.5.2 miscompiles comma-ok reuse (x, ok := then y, ok := emits
	// a duplicate C symbol), so each comma-ok here gets a fresh name
	sig, ok2 := tv.Type.Underlying().(*types.Signature)
	if !ok2 {
		return false
	}
	if id, ok := ast.Unparen(c.Fun).(*ast.Ident); ok {
		if _, b := t.info.Uses[id].(*types.Builtin); b {
			return false
		}
	}
	if !isResultSig(sig) {
		return false
	}
	if sel, ok := ast.Unparen(c.Fun).(*ast.SelectorExpr); ok {
		if id, ok := sel.X.(*ast.Ident); ok {
			if pn, ok := t.info.Uses[id].(*types.PkgName); ok && !t.isTranslated(pn.Imported().Path()) {
				key := pn.Imported().Path() + "." + sel.Sel.Name
				if t.isShim(pn.Imported().Path()) && !hasTemplate(key) {
					return true
				}
				if stdResultFuncs[key] {
					return true
				}
				// A mapped call without a rewrite template falls through to
				// the plain mod.fn(...) form; the V counterpart of a
				// Go error return is a result (an unwritten go/build shim,
				// a V builtin), so two-value assignments must lower to
				// or-blocks. Calls WITH a template keep the explicit
				// stdResultFuncs decision (fmt and errors.New discard
				// errors on purpose).
				if t.isMapped(pn.Imported().Path()) && !hasTemplate(key) {
					return true
				}
				return false
			}
		}
		if s := t.info.Selections[sel]; s != nil {
			recvT := s.Recv()
			if len(s.Index()) > 1 {
				// promoted through an embed: the method's own receiver
				if m, ok := s.Obj().(*types.Func); ok {
					if r := m.Type().(*types.Signature).Recv(); r != nil {
						recvT = r.Type()
					}
				}
			}
			if named, ok := derefType(recvT).(*types.Named); ok && named.Obj().Pkg() != nil && !t.isTranslated(named.Obj().Pkg().Path()) {
				key := named.Obj().Pkg().Path() + "." + named.Obj().Name() + "." + sel.Sel.Name
				if t.isShim(named.Obj().Pkg().Path()) && stdMethods[key] == "" {
					return true
				}
				if stdResultFuncs[key] {
					return true
				}
				// mapped method without a rewrite template: same rule as
				// mapped functions above (go/build.Context.ImportDir and
				// friends lower to or-blocks, not V tuple assignments)
				if t.isMapped(named.Obj().Pkg().Path()) && stdMethods[key] == "" && !hasTemplate(key) {
					return true
				}
				return false
			}
		}
	}
	return true
}

func (t *pkgT) identObj(e ast.Expr) types.Object {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return nil
	}
	if o := t.info.Uses[id]; o != nil {
		return o
	}
	return t.info.Defs[id]
}

// errNilCheck matches `err != nil` and returns err's object.
func (t *pkgT) errNilCheck(cond ast.Expr) types.Object {
	be, ok := ast.Unparen(cond).(*ast.BinaryExpr)
	if !ok || be.Op != token.NEQ {
		return nil
	}
	if id, ok := be.Y.(*ast.Ident); !ok || id.Name != "nil" {
		return nil
	}
	obj := t.identObj(be.X)
	if obj == nil || !isErrorType(obj.Type()) {
		return nil
	}
	return obj
}

// resultAssignErr returns the error object assigned by a result-call assignment.
func (t *pkgT) resultAssignErr(s ast.Stmt) (*ast.AssignStmt, types.Object) {
	as, ok := s.(*ast.AssignStmt)
	if !ok || len(as.Rhs) != 1 || !t.isResultCall(as.Rhs[0]) {
		return nil, nil
	}
	last := as.Lhs[len(as.Lhs)-1]
	obj := t.identObj(last)
	if obj == nil {
		return nil, nil
	}
	return as, obj
}

func (t *pkgT) analyzeErrors() {
	t.errVar = map[types.Object]bool{}
	t.consumed = map[ast.Node]bool{}
	t.patterns = map[ast.Stmt]*errPattern{}
	okIdents := map[*ast.Ident]bool{}
	var cands []*errPattern
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			var list []ast.Stmt
			switch b := n.(type) {
			case *ast.BlockStmt:
				list = b.List
			case *ast.CaseClause:
				list = b.Body
			case *ast.CommClause:
				list = b.Body
			default:
				return true
			}
			for i, s := range list {
				// if-init form
				if ifs, ok := s.(*ast.IfStmt); ok && ifs.Init != nil && ifs.Else == nil {
					if as, obj := t.resultAssignErr(ifs.Init); as != nil && t.errNilCheck(ifs.Cond) == obj && len(as.Lhs) == 1 {
						cands = append(cands, &errPattern{assign: as, ifs: ifs, errObj: obj})
						continue
					}
				}
				as, obj := t.resultAssignErr(s)
				if as == nil || i+1 >= len(list) {
					continue
				}
				ifs, ok := list[i+1].(*ast.IfStmt)
				if !ok || ifs.Init != nil || ifs.Else != nil || t.errNilCheck(ifs.Cond) != obj || !terminates(ifs.Body.List) {
					continue
				}
				cands = append(cands, &errPattern{assign: as, ifs: ifs, errObj: obj})
			}
			return true
		})
	}
	// V bug: in a generic function that also holds a closure, `continue` or
	// `break` inside an `or {}` block is rejected ("not within a loop") when
	// the function is instantiated. Keep such candidates unfolded.
	genRanges := t.findGenLitRanges()
	t.genLitRanges = genRanges
	inGenLit := func(c *errPattern) bool {
		for _, r := range genRanges {
			if c.ifs.Pos() >= r.lo && c.ifs.End() <= r.hi {
				br := false
				ast.Inspect(c.ifs.Body, func(n ast.Node) bool {
					if _, ok := n.(*ast.FuncLit); ok {
						return false
					}
					if b, ok := n.(*ast.BranchStmt); ok && (b.Tok == token.CONTINUE || b.Tok == token.BREAK) {
						br = true
					}
					return !br
				})
				return br
			}
		}
		return false
	}
	// named results: a `return a, b` inside the error body stores into
	// them, so the error variable must stay a real V variable.
	namedRes := map[types.Object]bool{}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			var ft *ast.FuncType
			switch x := n.(type) {
			case *ast.FuncDecl:
				ft = x.Type
			case *ast.FuncLit:
				ft = x.Type
			}
			if ft != nil && ft.Results != nil {
				for _, fl := range ft.Results.List {
					for _, nm := range fl.Names {
						if o := t.info.Defs[nm]; o != nil {
							namedRes[o] = true
						}
					}
				}
			}
			return true
		})
	}
	hasReturn := func(b *ast.BlockStmt) bool {
		r := false
		ast.Inspect(b, func(n ast.Node) bool {
			if _, ok := n.(*ast.FuncLit); ok {
				return false
			}
			if _, ok := n.(*ast.ReturnStmt); ok {
				r = true
			}
			return !r
		})
		return r
	}
	for _, c := range cands {
		if false && inGenLit(c) { // upstream bug 04 is fixed in V 0.5.3
			continue
		}
		if namedRes[c.errObj] && hasReturn(c.ifs.Body) && !t.isPropagateOnly(c.ifs.Body, c.errObj) {
			continue
		}
		if c.ifs.Init != c.assign && t.bodyUsesNewVals(c) {
			// The error body reads a value variable that `or {}` would
			// itself define (`v := call() or { ...v... }` is not valid V),
			// so leave this one unfolded: the err variable becomes a real
			// V variable via the scan below.
			continue
		}
		okIdents[c.assign.Lhs[len(c.assign.Lhs)-1].(*ast.Ident)] = true
		okIdents[ast.Unparen(c.ifs.Cond).(*ast.BinaryExpr).X.(*ast.Ident)] = true
		// references in the body become V's implicit `err`, unless assigned
		ast.Inspect(c.ifs.Body, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.AssignStmt:
				for _, l := range x.Lhs {
					if t.identObj(l) == c.errObj {
						t.errVar[c.errObj] = true
					}
				}
			case *ast.Ident:
				if t.info.Uses[x] == c.errObj {
					okIdents[x] = true
				}
			}
			return true
		})
	}
	// any other reference to an error variable requires a real V variable.
	// Package-level error variables are included: assignments like
	// `gerr = eonly()` must keep storing the error, so they take the same
	// unfolded path as locals (their declaration goes through emitGlobalVar,
	// which does not consult errVar).
	for id, obj := range t.info.Uses {
		if obj != nil && isErrorType(obj.Type()) && !okIdents[id] {
			if v, ok := obj.(*types.Var); ok && !v.IsField() && obj.Parent() != types.Universe {
				t.errVar[obj] = true
			}
		}
	}
	for _, c := range cands {
		if t.errVar[c.errObj] {
			continue
		}
		if c.assign != nil && c.ifs.Init == c.assign {
			t.patterns[c.ifs] = c
		} else {
			t.patterns[c.assign] = c
			t.consumed[c.ifs] = true
		}
	}
}

// bodyUsesNewVals reports whether the error branch of c reads any value that
// the folded assignment would define (`:=`). Inside V's `or {}` block those
// variables are not in scope yet, so such candidates must stay unfolded.
func (t *pkgT) bodyUsesNewVals(c *errPattern) bool {
	vals := c.assign.Lhs[:len(c.assign.Lhs)-1]
	if len(vals) == 0 {
		return false
	}
	newDefs := map[types.Object]bool{}
	for _, v := range vals {
		if id, ok := ast.Unparen(v).(*ast.Ident); ok && t.isNewDef(id) {
			newDefs[t.info.Defs[id]] = true
		}
	}
	if len(newDefs) == 0 {
		return false
	}
	blocked := false
	ast.Inspect(c.ifs.Body, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		if newDefs[t.info.Uses[id]] {
			blocked = true
			return false
		}
		return true
	})
	return blocked
}

// terminates reports whether a statement list always leaves the block.
func terminates(list []ast.Stmt) bool {
	if len(list) == 0 {
		return false
	}
	switch s := list[len(list)-1].(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.BranchStmt:
		return s.Tok == token.BREAK || s.Tok == token.CONTINUE || s.Tok == token.GOTO
	case *ast.ExprStmt:
		if c, ok := s.X.(*ast.CallExpr); ok {
			switch f := c.Fun.(type) {
			case *ast.Ident:
				return f.Name == "panic"
			case *ast.SelectorExpr:
				if x, ok := f.X.(*ast.Ident); ok {
					n := x.Name + "." + f.Sel.Name
					return n == "os.Exit" || n == "log.Fatal" || n == "log.Fatalf" || n == "log.Fatalln" || n == "log.Panic" || n == "log.Panicf"
				}
			}
		}
	case *ast.BlockStmt:
		return terminates(s.List)
	case *ast.LabeledStmt:
		return terminates([]ast.Stmt{s.Stmt})
	case *ast.IfStmt:
		if s.Else == nil {
			return false
		}
		if !terminates(s.Body.List) {
			return false
		}
		switch e := s.Else.(type) {
		case *ast.BlockStmt:
			return terminates(e.List)
		case *ast.IfStmt:
			return terminates([]ast.Stmt{e})
		}
	case *ast.ForStmt:
		return s.Cond == nil && !hasBreak(s.Body)
	case *ast.SwitchStmt:
		return clausesTerminate(s.Body)
	case *ast.TypeSwitchStmt:
		return clausesTerminate(s.Body)
	}
	return false
}

// clausesTerminate is Go's terminating-statement rule for a switch body:
// a default clause, no break, and every clause terminating or falling
// through.
func clausesTerminate(body *ast.BlockStmt) bool {
	hasDefault := false
	for _, c := range body.List {
		cc, ok := c.(*ast.CaseClause)
		if !ok {
			return false
		}
		if cc.List == nil {
			hasDefault = true
		}
		blk := &ast.BlockStmt{List: cc.Body}
		if hasBreak(blk) {
			return false
		}
		if n := len(cc.Body); n > 0 {
			if b, ok := cc.Body[n-1].(*ast.BranchStmt); ok && b.Tok == token.FALLTHROUGH {
				continue
			}
		}
		if !terminates(cc.Body) {
			return false
		}
	}
	return hasDefault
}

func hasBreak(b *ast.BlockStmt) bool {
	found := false
	ast.Inspect(b, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncLit, *ast.ForStmt, *ast.RangeStmt, *ast.SwitchStmt, *ast.TypeSwitchStmt, *ast.SelectStmt:
			return false
		case *ast.BranchStmt:
			if x.Tok == token.BREAK {
				found = true
			}
		}
		return true
	})
	return found
}

// isPropagateOnly reports whether body is just `return zero..., err`.
func (t *pkgT) isPropagateOnly(body *ast.BlockStmt, errObj types.Object) bool {
	if len(body.List) != 1 || t.fn == nil || !t.fn.result {
		return false
	}
	r, ok := body.List[0].(*ast.ReturnStmt)
	if !ok || len(r.Results) == 0 {
		return false
	}
	if t.identObj(r.Results[len(r.Results)-1]) != errObj {
		return false
	}
	for _, e := range r.Results[:len(r.Results)-1] {
		if !t.isZeroExpr(e) {
			return false
		}
	}
	return true
}

func (t *pkgT) isZeroExpr(e ast.Expr) bool {
	tv := t.info.Types[e]
	if tv.Value != nil {
		s := tv.Value.ExactString()
		return s == "0" || s == `""` || s == "false" || s == "0.0"
	}
	if id, ok := e.(*ast.Ident); ok && id.Name == "nil" {
		return true
	}
	if cl, ok := e.(*ast.CompositeLit); ok && len(cl.Elts) == 0 {
		return true
	}
	return false
}

// inGenLitFunc reports whether n lies in a generic function that also holds
// a closure (see analyzeErrors).
func (t *pkgT) inGenLitFunc(n ast.Node) bool {
	for _, r := range t.genLitRanges {
		if n.Pos() >= r.lo && n.End() <= r.hi {
			return true
		}
	}
	return false
}

// posRange is a source span.
type posRange struct{ lo, hi token.Pos }

// findGenLitRanges lists generic functions that also hold a closure.
func (t *pkgT) findGenLitRanges() []posRange {
	var genRanges []posRange
	for _, f := range t.files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			gen := fd.Type.TypeParams != nil
			if fd.Recv != nil && len(fd.Recv.List) > 0 {
				if _, ok := ast.Unparen(fd.Recv.List[0].Type).(*ast.IndexExpr); ok {
					gen = true
				}
				if st, ok := fd.Recv.List[0].Type.(*ast.StarExpr); ok {
					switch st.X.(type) {
					case *ast.IndexExpr, *ast.IndexListExpr:
						gen = true
					}
				}
			}
			if !gen {
				continue
			}
			hasLit := false
			ast.Inspect(fd.Body, func(n ast.Node) bool {
				if _, ok := n.(*ast.FuncLit); ok {
					hasLit = true
				}
				return !hasLit
			})
			if hasLit {
				genRanges = append(genRanges, posRange{fd.Pos(), fd.End()})
			}
		}
	}
	return genRanges
}
