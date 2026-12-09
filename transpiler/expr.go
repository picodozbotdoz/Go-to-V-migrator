package transpiler

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"regexp"
	"sort"
	"strings"
)

func (t *pkgT) isBuiltin(fun ast.Expr, name string) bool {
	id, ok := ast.Unparen(fun).(*ast.Ident)
	if !ok {
		return false
	}
	b, ok := t.info.Uses[id].(*types.Builtin)
	return ok && b.Name() == name
}

// valueExpr renders e converted to target type (nil, untyped constants,
// interface wrapping). alias=true wraps reference-like lvalues in unsafe{}
// so V allows aliasing as Go does.
func (t *pkgT) valueExpr(e ast.Expr, target types.Type, alias bool) string {
	e = ast.Unparen(e)
	if target == nil {
		return t.expr(e)
	}
	if _, isId := e.(*ast.Ident); !isId && types.IsInterface(target) && !t.hoistingTP {
		c := e
		iife := false
		if ce, ok := c.(*ast.CallExpr); ok {
			// an immediately called closure inside `Iface(...)`: V parses
			// its body with the cast's module prefix (`go2v.m := ...`)
			_, iife = ast.Unparen(ce.Fun).(*ast.FuncLit)
		}
		if _, isTP := t.typeOf(c).(*types.TypeParam); isTP || iife {
			// V bug: `Iface(h())` with h() of type parameter type reuses
			// one instantiation's cast for all; through a temp it does not
			t.hoistingTP = true
			savedPre := len(t.pre)
			call := t.expr(c)
			t.pre = t.pre[:savedPre] // rendered again below
			v := t.valueExpr(e, target, alias)
			t.hoistingTP = false
			if v != call && strings.Count(v, call) == 1 {
				tmp := t.tmp("tpv")
				t.pre = append(t.pre, tmp+" := "+call)
				return strings.Replace(v, call, tmp, 1)
			}
			return v
		}
	}
	if id, ok := e.(*ast.Ident); ok && id.Name == "nil" {
		if _, isNil := t.info.Uses[id].(*types.Nil); isNil {
			return t.nilFor(target)
		}
	}
	if tp, ok := target.(*types.TypeParam); ok {
		// P interface{ *T; M() } assigned a *T (params = new(T)): the
		// instance's P is that pointer; V rejects the cast P(&T)
		if st := t.typeOf(e); st != nil && !types.IsInterface(st) {
			if ci, ok := tp.Constraint().Underlying().(*types.Interface); ok {
				for i := 0; i < ci.NumEmbeddeds(); i++ {
					if types.Identical(ci.EmbeddedType(i), st) {
						return t.expr(e)
					}
				}
			}
		}
	}
	if c, ok := e.(*ast.CallExpr); ok {
		if _, pm := t.isPMap(target); pm {
			if fn := calleeFunc(t.info, c); fn != nil {
				if sig, ok := fn.Origin().Type().(*types.Signature); ok && sig.Results().Len() == 1 {
					rt := sig.Results().At(0).Type()
					if _, isMap := rt.Underlying().(*types.Map); isMap && hasTypeParam(rt) {
						if _, gpm := t.isPMap(rt); !gpm {
							// a generic map[K]V result is a plain V map
							t.imports["go2v"] = true
							return "go2v.pmap_from(" + t.expr(e) + ")"
						}
					}
				}
			}
		}
	}
	if r, ok := t.fsInfoValue(e, target); ok {
		return r
	}
	if src := t.typeOf(e); src != nil && !types.Identical(src, target) {
		_, sNamed := types.Unalias(src).(*types.Named)
		_, dNamed := types.Unalias(target).(*types.Named)
		if st, isSt := target.Underlying().(*types.Struct); isSt && sNamed != dNamed && types.Identical(src.Underlying(), target.Underlying()) && st.NumFields() > 0 {
			// Go assigns a named struct to an identical unnamed one (and
			// back); V types differ: copy field by field
			tmp := t.tmp("sv")
			t.pre = append(t.pre, tmp+" := "+t.expr(e))
			var fs []string
			for i := 0; i < st.NumFields(); i++ {
				fn := t.objName(st.Field(i))
				fs = append(fs, fn+": "+tmp+"."+t.objName(src.Underlying().(*types.Struct).Field(i)))
			}
			return t.vType(target) + "{" + strings.Join(fs, ", ") + "}"
		}
		if _, isSl := target.Underlying().(*types.Slice); isSl && dNamed && !sNamed && !hasTypeParam(target) {
			if cl, ok := e.(*ast.CompositeLit); ok && len(cl.Elts) > 0 {
				// `[a, b]` into a named slice type: V wants the alias cast
				return t.vType(target) + "(" + t.expr(e) + ")"
			}
		}
	}
	if tb, ok := types.Unalias(target).(*types.Basic); ok && tb.Kind() == types.Int32 {
		if sb, ok := types.Unalias(t.typeOf(e)).(*types.Basic); ok && sb.Kind() == types.Int32 && basicV(sb) != basicV(tb) {
			if tv := t.info.Types[e]; tv.Value == nil {
				// rune and int32 are one Go type but two V types
				return basicV(tb) + "(" + t.expr(e) + ")"
			}
		}
	}
	if isIterSeq(target) {
		if st := t.typeOf(e); st != nil && !isIterSeq(st) {
			if _, isFn := st.Underlying().(*types.Signature); isFn {
				// a push iterator body for a lowered iter.Seq: run it eagerly
				t.imports["go2v"] = true
				el := t.elemType(types.Unalias(target).(*types.Named).TypeArgs().At(0))
				return "go2v.seq_collect[" + el + "](" + t.expr(e) + ")"
			}
		}
	}
	tv := t.info.Types[e]
	if tv.Value != nil {
		var cid *ast.Ident
		switch x := e.(type) {
		case *ast.Ident:
			cid = x
		case *ast.SelectorExpr:
			cid = x.Sel
		}
		if c, ok := t.info.Uses[cid].(*types.Const); ok && cid != nil {
			if n, ok := t.foreignConst(c, target); ok {
				return n
			}
		}
		if _, isNamedConst := e.(*ast.Ident); !isNamedConst || isUntyped(tv.Type) || !types.Identical(tv.Type, target) {
			tt := target
			if types.IsInterface(target) {
				tt = tv.Type
				if isUntyped(tt) {
					tt = types.Default(tt)
				}
				if !isErrorType(target) {
					lit := t.constLit(tv.Value, tt)
					if vt := t.vType(tt); (vt == "int" || vt == "f64") && !strings.HasPrefix(lit, vt+"(") {
						lit = vt + "(" + lit + ")" // not V's int_literal / float_literal
					} else if vt == "rune" || vt == "i32" {
						lit = "i32(" + lit + ")" // int32 and rune box as i32
					}
					return t.vType(target) + "(" + lit + ")"
				}
				if st := tv.Type; st != nil && !types.IsInterface(st) {
					// constant error-target conversions (e.g. `var e error = Stat(2)`)
					return t.toError(t.constLit(tv.Value, tt), st)
				}
			}
			return t.constLit(tv.Value, tt)
		}
	}
	s := t.expr(e)
	if st := t.typeOf(e); st != nil && types.IsInterface(target) && !isErrorType(target) {
		if types.IsInterface(st) {
			return t.ifaceConv(s, st, target)
		}
		if named, ok := st.(*types.Named); ok && named.NumMethods() > 0 {
			if _, isFn := named.Underlying().(*types.Signature); isFn {
				return t.vType(target) + "(" + t.vType(named) + "IBox{v: " + s + "})"
			}
			if _, pm := t.isPMap(named); pm && named.TypeParams().Len() == 0 && !target.Underlying().(*types.Interface).Empty() {
				bx := t.objName(named.Obj()) + "IBox"
				if pk := named.Obj().Pkg(); pk != t.pkg {
					bx = t.modRef(pk) + "." + bx
				}
				return t.vType(target) + "(" + bx + "{v: " + s + "})"
			}
		}
		if _, isFn := st.Underlying().(*types.Signature); isFn {
			// V functions cannot implement interfaces
			t.imports["go2v"] = true
			return t.vType(target) + "(go2v.FnVal{p: voidptr(" + s + ")})"
		}
		// pointers and fixed arrays convert through generated boxes so
		// their dynamic type is distinguishable from the value form (and
		// because V cannot box fixed arrays at all)
		if p, ok := st.(*types.Pointer); ok && t.vType(target) == "go2v.Any" {
			if _, tp := p.Elem().(*types.TypeParam); tp {
				// &T: V types the operand (a generic struct's field) by
				// the first instance; an explicit type argument does not
				if m := cellAddrRe.FindStringSubmatch(s); m != nil {
					s = "go2v.cell_ptr[" + t.vType(p.Elem()) + "](" + m[1] + ")"
				}
				return "go2v.any_ptr[" + t.vType(p.Elem()) + "](" + s + ")"
			}
		}
		if p, ok := st.(*types.Pointer); ok && hasTypeParam(p) {
			if cvt := t.boxWrap(st, s); cvt != "" {
				// V reuses the first instance's interface cast for a
				// generic box literal cast in place: cast a local instead
				tmp := t.tmp("gbx")
				t.pre = append(t.pre, tmp+" := "+cvt)
				return t.vType(target) + "(" + tmp + ")"
			}
		}
		if cvt := t.boxWrap(st, s); cvt != "" {
			return t.vType(target) + "(" + cvt + ")"
		}
		if vt := t.vType(target); !strings.HasPrefix(s, vt+"(") {
			if t.vType(st) == "rune" {
				// Go's rune is int32: one dynamic type for both
				return vt + "(i32(" + s + "))"
			}
			isID := false
			switch x := ast.Unparen(e).(type) {
			case *ast.Ident:
				isID = true
			case *ast.CompositeLit:
				// fields read from a V for-in value (a reference into the
				// array) trip V's stack-escape check: box a copy
				isID = true
			case *ast.SelectorExpr:
				if sel := t.info.Selections[x]; sel != nil && sel.Kind() == types.FieldVal {
					isID = true
				}
			}
			if isIdentLike(s) && s != "true" && s != "false" {
				isID = true // a conversion rendered as its operand (string(m))
			}
			if isID {
				if _, ptr := st.Underlying().(*types.Pointer); !ptr {
					// boxing a mut local makes V heap-allocate it and
					// miscompile later updates; box a copy instead
					t.imports["go2v"] = true
					if types.IsInterface(st) {
						s = "go2v.cpi(" + s + ")"
					} else if _, lit := ast.Unparen(e).(*ast.CompositeLit); lit && !t.hoistingTP && t.fn != nil {
						// a struct literal nested in a call whose other
						// arguments expect interfaces (with_value(ctx,
						// Any(K{}), ...)) is checked against those: bind it
						lt := t.tmp("lit")
						t.pre = append(t.pre, lt+" := "+s)
						s = lt // (a fresh temp: no cp; cp[K] here tripped V's checker)
					} else {
						s = "go2v.cp(" + s + ")"
					}
				}
			}
			return vt + "(" + s + ")"
		}
	}
	if isErrorType(target) {
		if st := t.typeOf(e); st != nil && !types.IsInterface(st) {
			// any concrete value assigned/passed as `error` must become IError
			// (toError wraps non-struct named types in their ErrBox itself)
			return t.toError(s, st)
		}
	}
	if at, isArr := target.Underlying().(*types.Array); isArr && t.loweredArray(at) {
		switch e.(type) {
		case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr:
			// Go arrays are values: a lowered array (a V slice) is copied
			if !strings.HasSuffix(s, ".clone()") {
				return s + ".clone()"
			}
		}
	}
	if alias {
		switch target.Underlying().(type) {
		case *types.Slice, *types.Map:
			switch e.(type) {
			case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr, *ast.SliceExpr, *ast.StarExpr:
				if strings.HasPrefix(s, "unsafe {") && strings.HasSuffix(s, "}") {
					return s
				}
				return "unsafe { " + stripUnsafe(s) + " }"
			}
		}
	}
	return s
}

func isUntyped(tt types.Type) bool {
	b, ok := tt.(*types.Basic)
	return ok && b.Info()&types.IsUntyped != 0
}

func (t *pkgT) nilFor(target types.Type) string {
	if isErrorType(target) {
		return "IError(none)"
	}
	if pm, ok := t.isPMap(target); ok {
		return t.pmapNil(pm)
	}
	if isIterSeq(target) {
		return t.vType(target) + "{}"
	}
	if t.vType(target) == "go2v.EmbedFS" {
		return "go2v.EmbedFS{}" // fs.FS is a struct in V: the empty tree
	}
	switch target.Underlying().(type) {
	case *types.Slice, *types.Map:
		return t.zeroValue(target)
	case *types.Pointer:
		if el := types.Unalias(target.Underlying().(*types.Pointer).Elem()); isTypeParam(el) || namedBasic(el) {
			return "go2v.zero[" + t.vType(target) + "]()" // V refuses &T(nil) when T is a string alias
		}
		return t.vType(target) + "(unsafe { nil })"
	case *types.Chan:
		return t.zeroValue(target) // V has no nil channel; an unused one stands in
	case *types.Interface:
		if z := t.nilIfaceValue(target); z != "" {
			return z
		}
		if !isErrorType(target) {
			return t.zeroValue(target)
		}
	case *types.Signature:
		if _, named := target.(*types.Named); named {
			if vt := t.vType(target); !strings.HasPrefix(vt, "fn ") {
				return vt + "(unsafe { nil })"
			}
		} else {
			// typed, so it also fits multi-returns and fn-typed results
			return t.elemType(target) + "(unsafe { nil })"
		}
	}
	return "unsafe { nil }"
}

func (t *pkgT) exprTo(e ast.Expr, target types.Type) string {
	return t.valueExpr(e, target, false)
}

func (t *pkgT) expr(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.Ident:
		return t.recFnValue(x, t.ident(x))
	case *ast.BasicLit:
		tv := t.info.Types[x]
		return t.constLit(tv.Value, tv.Type)
	case *ast.ParenExpr:
		in := t.expr(x.X)
		if isIdentLike(in) {
			return in
		}
		return "(" + in + ")"
	case *ast.SelectorExpr:
		return t.recFnValue(x, t.selector(x))
	case *ast.StarExpr:
		if t.derefdIdent(x.X) {
			if pt, ok := t.typeOf(x.X).(*types.Pointer); ok && !t.lvalue && t.derefStructCopy {
				if _, st := pt.Elem().Underlying().(*types.Struct); st {
					// *p = *q with q a `mut q T` param: V types q as &T
					return t.vType(pt.Elem()) + "{\n\t\t..." + t.expr(x.X) + "\n\t}"
				}
			}
			if pt, ok := t.typeOf(x.X).(*types.Pointer); ok && !t.lvalue && t.derefCopy {
				if _, named := pt.Elem().(*types.Named); named {
					if _, sl := pt.Elem().Underlying().(*types.Slice); sl {
						// a mut slice-alias receiver reads as &Alias in V
						// (bb := *b would copy the pointer)
						return "(*" + t.expr(x.X) + ")"
					}
				}
			}
			return t.expr(x.X)
		}
		if r, ok := t.bytesStringPun(x); ok {
			return r
		}
		if pt, ok := t.typeOf(x.X).(*types.Pointer); ok {
			if _, isSlice := pt.Elem().Underlying().(*types.Slice); isSlice {
				if _, named := pt.Elem().(*types.Named); !named {
					// unnamed []T: the pointer is &Go2vSlice<T> (V rejects
					// &[]T), which does not auto-deref like a slice
					return "(*" + t.expr(x.X) + ")"
				}
			}
			if at, isArr := pt.Elem().Underlying().(*types.Array); isArr && !t.lvalue {
				// *p of *[N]T read as a value: a copy
				if t.loweredArray(at) {
					if _, named := pt.Elem().(*types.Named); named {
						// through the plain slice: the named type may
						// declare its own Clone method (fnv.Sum128)
						if vt := t.vType(pt.Elem()); strings.Contains(vt, ".") {
							// mod.Alias([]E(..)) trips V's parser (see
							// zeroValue): convert implicitly in a helper
							fn := "go2v_aclone_" + mangle(vt)
							t.addHelper(fn, "fn "+fn+"(x &"+vt+") "+vt+" {\n\treturn unsafe { []"+t.vType(at.Elem())+"(*x).clone() }\n}\n")
							return fn + "(" + t.expr(x.X) + ")"
						}
						return t.vType(pt.Elem()) + "([]" + t.vType(at.Elem()) + "((*" + t.expr(x.X) + ")).clone())"
					}
					return "(*" + t.expr(x.X) + ").clone()"
				}
				// V's C backend cannot initialise a fixed array from *p
				t.imports["go2v"] = true
				tmp := t.tmp("arr")
				t.pre = append(t.pre, "mut "+tmp+" := "+t.vType(pt.Elem())+"{}")
				if at.Len() > 0 {
					t.pre = append(t.pre, "unsafe { vmemcpy(&"+tmp+"[0], "+t.expr(x.X)+", int(sizeof("+t.vType(pt.Elem())+"))) }")
				}
				return tmp
			}
		}
		return "*" + t.expr(x.X)
	case *ast.UnaryExpr:
		return t.unary(x)
	case *ast.BinaryExpr:
		return t.binary(x)
	case *ast.CallExpr:
		return t.recFnResult(x, t.call(x))
	case *ast.IndexExpr:
		if s, ok := t.boolMapLitIndex(x); ok {
			return s
		}
		if tp, ok := t.tpFieldOperand(x.X); ok {
			return "go2v.sb_at[" + t.vType(tp) + "](" + t.expr(x.X) + ", " + t.lenArg(x.Index) + ")"
		}
		if tv := t.info.Types[x.X]; tv.Type != nil {
			if _, isSig := tv.Type.(*types.Signature); isSig {
				// generic instantiation f[T]
				if t.callFun != x {
					if sig, ok := t.typeOf(x).(*types.Signature); ok {
						return t.fnValueClosure(t.explicitInst(x.X), sig, "", t.funcOfExpr(x.X))
					}
				}
				return t.explicitInst(x.X)
			}
		}
		if tv := t.info.Types[x]; tv.Value != nil {
			return t.constLit(tv.Value, tv.Type)
		}
		if se, ok := ast.Unparen(x.X).(*ast.StarExpr); ok && isArrayPtr(t.typeOf(se.X)) {
			x = &ast.IndexExpr{X: se.X, Lbrack: x.Lbrack, Index: x.Index, Rbrack: x.Rbrack}
		}
		xt := t.typeOf(x.X)
		lv := t.lvalue
		t.lvalue = false
		idx := t.expr(x.Index)
		if xt != nil {
			if pm, ok := t.isPMap(xt); ok {
				t.lvalue = lv
				return t.pmapIndex(x, pm)
			}
			if mt, ok := xt.Underlying().(*types.Map); ok {
				idx = t.valueExpr(x.Index, mt.Key(), false)
				if tp, isTP := mt.Elem().(*types.TypeParam); isTP && !lv {
					// generic map read: a missing key yields the type
					// parameter's zero, which in V is the composite form U{}
					// (a go2v.Nil cast only works for interface type params)
					return "(" + t.expr(x.X) + "[" + idx + "] or { " + orVal(t.zeroValue(tp)) + " })"
				}
				if z := t.nilIfaceValue(mt.Elem()); z != "" && !lv {
					// a missing key yields Go's nil, not V's zero interface
					return "(" + t.expr(x.X) + "[" + idx + "] or { " + orVal(z) + " })"
				}
				if _, isCh := mt.Elem().Underlying().(*types.Chan); isCh && !lv {
					// a missing key yields the nil channel, not a fresh one
					return "(" + t.expr(x.X) + "[" + idx + "] or { " + orVal(t.nilChan(mt.Elem())) + " })"
				}
			}
		}
		t.lvalue = lv
		base := t.expr(x.X)
		if _, isSl := ast.Unparen(x.X).(*ast.SliceExpr); isSl && strings.Contains(base, "go2v.view") {
			// s[a:b][i]: V misparses &Named(go2v.view(...))[i]; index a temp
			tmp := t.tmp("sv")
			t.pre = append(t.pre, tmp+" := "+base)
			base = tmp
		}
		if p, ok := xt.(*types.Pointer); ok {
			if _, isArr := p.Elem().Underlying().(*types.Array); isArr {
				// Go auto-derefs pointer-to-array indexing (V's p[i] would
				// be pointer arithmetic)
				return "(*" + base + ")[" + idx + "]"
			}
		}
		if _, deref := ast.Unparen(x.X).(*ast.StarExpr); deref && !lv {
			// Go (*p)[i]: V only indexes through a pointer inside unsafe
			return "unsafe { " + base + "[" + idx + "] }"
		}
		return base + "[" + idx + "]"
	case *ast.IndexListExpr:
		if t.callFun != x {
			if sig, ok := t.typeOf(x).(*types.Signature); ok {
				// V cannot use an explicitly instantiated generic fn as a value
				return t.fnValueClosure(t.explicitInst(x.X), sig, "", t.funcOfExpr(x.X))
			}
		}
		return t.explicitInst(x.X)
	case *ast.SliceExpr:
		if tp, ok := t.tpFieldOperand(x.X); ok && !x.Slice3 {
			lo, hi := "0", "-1"
			if x.Low != nil {
				lo = t.lenArg(x.Low)
			}
			if x.High != nil {
				hi = t.lenArg(x.High)
			}
			return "go2v.sb_slice[" + t.vType(tp) + "](" + t.expr(x.X) + ", " + lo + ", " + hi + ")"
		}
		if se, ok := ast.Unparen(x.X).(*ast.StarExpr); ok && isArrayPtr(t.typeOf(se.X)) {
			cp := *x
			cp.X = se.X
			x = &cp
		}
		lo, hi := "", ""
		if x.Low != nil {
			lo = t.lenArg(x.Low)
		}
		if x.High != nil {
			hi = t.lenArg(x.High)
		}
		base := t.expr(x.X)
		if p, ok := t.typeOf(x.X).(*types.Pointer); ok {
			if _, isArr := p.Elem().Underlying().(*types.Array); isArr {
				// p[lo:hi] on *[N]T slices the pointee (lowered: a view)
				return t.sliceView("(*"+base+")", lo, hi)
			}
		}
		if st := t.typeOf(x.X); st != nil {
			if at, isArr := st.Underlying().(*types.Array); isArr {
				if t.loweredArray(at) {
					return t.sliceView(base, lo, hi)
				}
				base = base + "[..]"
				return base + "[" + lo + ".." + hi + "]"
			}
		}
		// Go buffer idioms around slices.Grow: Grow extends the V slice
		// length, so Go's length expressions (which refer to the original
		// length) translate to views of the appended cells.
		if x.High != nil {
			// X[len(X):][:n] — the n slots appended by Grow(dst, n)
			if b2, ok := ast.Unparen(x.X).(*ast.SliceExpr); ok && b2.High == nil && b2.Low != nil {
				if cl, ok := ast.Unparen(b2.Low).(*ast.CallExpr); ok && t.isLenOf(cl, b2.X) {
					if _, ok2 := t.typeOf(b2.X).Underlying().(*types.Slice); ok2 {
						b := t.expr(b2.X)
						// unsafe keeps this a view: V clones slice
						// expressions assigned to mut variables
						return "unsafe { " + b + "[" + b + ".len - " + t.expr(x.High) + "..] }"
					}
				}
			}
			// X[:len(X)+k] — the whole slice after a Grow(X, k)
			if be, ok := ast.Unparen(x.High).(*ast.BinaryExpr); ok && be.Op == token.ADD {
				isLenPlus := false
				if cl, ok2 := ast.Unparen(be.X).(*ast.CallExpr); ok2 && t.isLenOf(cl, x.X) {
					isLenPlus = true
				} else if cl, ok2 := ast.Unparen(be.Y).(*ast.CallExpr); ok2 && t.isLenOf(cl, x.X) {
					isLenPlus = true
				}
				if isLenPlus {
					if _, ok2 := t.typeOf(x.X).Underlying().(*types.Slice); ok2 {
						return "unsafe { " + base + "[..] }"
					}
				}
			}
		}
		if _, isSl := t.typeOf(x.X).Underlying().(*types.Slice); isSl {
			if _, deref := ast.Unparen(x.X).(*ast.StarExpr); deref {
				base = "(" + base + ")"
			}
			v := t.sliceView(base, lo, hi)
			if nt, named := t.typeOf(x.X).(*types.Named); named && v != base {
				// V 0.5.3 infers T of view(a []T) from a named slice wrongly
				sl := nt.Underlying().(*types.Slice)
				v = strings.Replace(v, "go2v.view_from(", "go2v.view_from["+t.elemType(sl.Elem())+"](", 1)
				v = strings.Replace(v, "go2v.view(", "go2v.view["+t.elemType(sl.Elem())+"](", 1)
				v = t.vType(nt) + "(" + v + ")" // keep methods of named slices (big.nat)
			}
			return v
		}
		if _, deref := ast.Unparen(x.X).(*ast.StarExpr); deref {
			// Go (*p)[lo:hi]: V needs unsafe to slice through a pointer
			return "unsafe { " + base + "[" + lo + ".." + hi + "] }"
		}
		return base + "[" + lo + ".." + hi + "]"
	case *ast.CompositeLit:
		return t.compositeLit(x)
	case *ast.FuncLit:
		return t.recFnValue(x, t.funcLit(x))
	case *ast.TypeAssertExpr:
		st, ct := t.typeOf(x.X), t.typeOf(x.Type)
		sv := t.expr(x.X)
		if !isIdentLike(sv) {
			tmp := t.tmp("ta")
			t.pre = append(t.pre, tmp+" := "+sv)
			sv = tmp
		}
		fn := "go2v_assert_" + mangle(t.vType(st)) + "_" + mangle(t.vType(ct))
		if _, ok := ct.(*types.Pointer); ok {
			fn += "_ref"
		}
		gen := ""
		if tps := append(typeParamNames(st), typeParamNames(ct)...); len(tps) > 0 {
			seen := map[string]bool{}
			var uniq []string
			for _, n := range tps {
				if !seen[n] {
					seen[n] = true
					uniq = append(uniq, n)
				}
			}
			gen = "[" + strings.Join(uniq, ", ") + "]"
		}
		if tp, isTP := ct.(*types.TypeParam); isTP && types.IsInterface(st) {
			if _, done := t.helpers[fn]; !done {
				t.addHelper(fn, "")
				tn := tpName(tp)
				// (T may be instantiated with an interface: no unboxing then)
				t.helpers[fn] = "fn " + fn + gen + "(x " + t.vType(st) + ") " + tn + " {\n\t$if " + tn + " is $interface {\n\t\treturn unsafe { *(&" + tn + "(voidptr(&x))) }\n\t} $else {\n\t\tif " + t.tix("x", st) + " == typeof[" + tn + "]().idx || go2v.box_of[" + tn + ", " + t.vType(st) + "](x) {\n\t\t\treturn go2v.unbox2[" + t.vType(st) + ", " + tn + "](x)\n\t\t}\n\t}\n\tpanic(" + vQuote("interface conversion: interface is not "+ct.String()) + ")\n}\n"
				t.imports["go2v"] = true
			}
			return fn + gen + "(" + sv + ")"
		}
		if _, done := t.helpers[fn]; !done {
			t.addHelper(fn, "")
			t.helpers[fn] = "fn " + fn + gen + "(x " + t.vType(st) + ") " + t.vType(ct) + " {\n\tif " + t.ifaceTest("x", st, ct) + " {\n\t\treturn " + t.ifaceExtract("x", st, ct) + "\n\t}\n\tpanic(" + vQuote("interface conversion: interface is not "+ct.String()) + ")\n}\n"
		}
		return fn + gen + "(" + sv + ")"
	case *ast.KeyValueExpr:
		return t.expr(x.Key) + ": " + t.expr(x.Value)
	case *ast.ArrayType, *ast.MapType, *ast.InterfaceType, *ast.StructType, *ast.FuncType, *ast.ChanType:
		return t.vType(t.typeOf(x))
	}
	t.warn(e, "unsupported expression %T", e)
	return fmt.Sprintf("UNSUPPORTED_%T", e)
}

func (t *pkgT) ident(x *ast.Ident) string {
	obj := t.info.Uses[x]
	if obj == nil {
		obj = t.info.Defs[x]
	}
	if obj == nil {
		return x.Name
	}
	if t.fn != nil {
		for c := t.fn; c != nil; c = c.parent {
			if n := c.errRename[obj]; n != "" {
				return n
			}
		}
	}
	switch o := obj.(type) {
	case *types.Nil:
		return "unsafe { nil }"
	case *types.Const:
		tv := t.info.Types[x]
		if t.inlineConsts && tv.Value != nil && tv.Type != nil {
			// a fixed-array global's C initializer must be constant
			return t.constLit(tv.Value, tv.Type)
		}
		if o.Pkg() == t.pkg && o.Parent() == t.pkg.Scope() && isUntyped(o.Type()) && tv.Type != nil &&
			t.vType(tv.Type) == t.vType(types.Default(o.Type())) {
			if _, named := tv.Type.(*types.Named); !named {
				return t.objName(obj)
			}
		}
		if n, ok := t.foreignConst(o, tv.Type); ok {
			return n // dot-imported constant
		}
		if o.Pkg() == t.pkg && o.Parent() != nil && o.Parent() != t.pkg.Scope() && o.Parent() != types.Universe && tv.Value != nil && tv.Type != nil {
			// function-local constants are V locals: closures would
			// have to capture them
			return t.constLit(tv.Value, tv.Type)
		}
		if o.Pkg() != t.pkg || o.Parent() == types.Universe || isUntyped(o.Type()) {
			return t.constLit(tv.Value, tv.Type)
		}
		return t.objName(obj)
	case *types.TypeName:
		return t.vType(o.Type())
	case *types.Builtin:
		return x.Name
	case *types.Func:
		if o.Pkg() != nil && o.Pkg() != t.pkg {
			mod := t.modRef(o.Pkg())
			return mod + "." + t.objName(obj)
		}
	case *types.Var:
		if t.boxed[obj] {
			return t.objName(obj) + ".v"
		}
		if o.Pkg() != nil && o.Pkg() != t.pkg && o.Parent() == o.Pkg().Scope() {
			mod := t.modRef(o.Pkg())
			if t.prog.globalFns[obj] {
				// exported __global of another module: read via its accessor
				return mod + ".go2v_g_" + t.objName(obj) + "()"
			}
			return mod + "." + t.objName(obj)
		}
	}
	return t.objName(obj)
}

// methodExprLit renders a method expression (*T).M used as a value as a
// function literal taking the receiver first.
func (t *pkgT) methodExprLit(sel *types.Selection) (string, bool) {
	m, isFn := sel.Obj().(*types.Func)
	sig, isSig := sel.Type().(*types.Signature)
	if !isFn || !isSig || sig.Variadic() || sig.Params().Len() == 0 {
		return "", false
	}
	var params, args []string
	for i := 0; i < sig.Params().Len(); i++ {
		nm := fmt.Sprintf("me%d_", i)
		pt := t.vType(sig.Params().At(i).Type())
		params = append(params, nm+" "+pt)
		if i > 0 {
			args = append(args, nm)
		}
	}
	res := strings.TrimPrefix(t.vType(types.NewSignatureType(nil, nil, nil, nil, sig.Results(), false)), "fn ()")
	recv := "me0_"
	pre := ""
	if t.mutRecvMethods[m.Origin()] {
		// a mutating method needs a mutable receiver variable
		recv, pre = "mr_", "mut mr_ := unsafe { me0_ }; "
	}
	call := recv + "." + t.objName(m) + "(" + strings.Join(args, ", ") + ")"
	res = strings.TrimSpace(res)
	if strings.HasPrefix(res, "!") || strings.HasPrefix(res, "?") {
		call += "!"
	}
	body := "return " + call
	if res == "" || res == "!" || res == "?" {
		body = call
	}
	return "fn (" + strings.Join(params, ", ") + ") " + res + " { " + pre + body + " }", true
}

func (t *pkgT) selector(x *ast.SelectorExpr) string {
	if id, ok := x.X.(*ast.Ident); ok {
		if pn, ok := t.info.Uses[id].(*types.PkgName); ok {
			obj := t.info.Uses[x.Sel]
			if c, ok := obj.(*types.Const); ok {
				tv := t.info.Types[x]
				if n, ok := t.foreignConst(c, tv.Type); ok {
					return n
				}
				return t.constLit(tv.Value, tv.Type)
			}
			key := pn.Imported().Path() + "." + x.Sel.Name
			if v, ok := stdValues[key]; ok {
				t.needImportsFor(v)
				return v
			}
			if fn, ok := obj.(*types.Func); ok && t.isMapped(pn.Imported().Path()) && stdResultFuncs[key] {
				if tmpl, ok := stdFuncs[key]; ok {
					// an error-returning mapped function used as a value
					// (var readFile = os.ReadFile): a closure propagating
					// the template's result
					sig := fn.Type().(*types.Signature)
					if !sig.Variadic() {
						var ps, args []string
						for i := 0; i < sig.Params().Len(); i++ {
							a := fmt.Sprintf("a%d", i)
							args = append(args, a)
							ps = append(ps, a+" "+t.vType(sig.Params().At(i).Type()))
						}
						body := t.applyTemplate(tmpl, args) + "!"
						t.needImportsFor(body)
						if sig.Results().Len() > 1 {
							body = "return " + body
						}
						return "fn (" + strings.Join(ps, ", ") + ") " + t.resultString(sig) + " { " + body + " }"
					}
				}
			}
			if fn, ok := obj.(*types.Func); ok && t.isMapped(pn.Imported().Path()) && !stdResultFuncs[key] {
				if tmpl, ok := stdFuncs[key]; ok {
					// a mapped function used as a value (strings.FieldsFunc(s,
					// unicode.IsDigit)): wrap its template in a closure
					sig := fn.Type().(*types.Signature)
					var ps, args []string
					for i := 0; i < sig.Params().Len(); i++ {
						a := fmt.Sprintf("a%d", i)
						args = append(args, a)
						ps = append(ps, a+" "+t.vType(sig.Params().At(i).Type()))
					}
					body := t.applyTemplate(tmpl, args)
					t.needImportsFor(body)
					ret := ""
					if sig.Results().Len() == 1 {
						ret = " " + t.vType(sig.Results().At(0).Type())
						body = "return " + body
					}
					return "fn (" + strings.Join(ps, ", ") + ")" + ret + " { " + body + " }"
				}
			}
			if t.isMapped(pn.Imported().Path()) {
				t.warn(x, "unmapped stdlib symbol %s", key)
			}
			mod := t.modRef(pn.Imported())
			if t.prog.globalFns[obj] {
				// exported __global of another module: read via its accessor
				return mod + ".go2v_g_" + t.objName(obj) + "()"
			}
			return mod + "." + t.objName(obj)
		}
	}
	sel := t.info.Selections[x]
	if sel != nil && sel.Kind() == types.FieldVal {
		if inner, ok := ast.Unparen(x.X).(*ast.SelectorExpr); ok {
			if is := t.info.Selections[inner]; is != nil && is.Kind() == types.FieldVal {
				if ev, ok := is.Obj().(*types.Var); ok && ev.Embedded() {
					if nt, ok := ev.Type().(*types.Named); ok && nt.TypeArgs().Len() > 0 {
						// V 0.5.3 mangles a generic embed's C member name
						// (`x.Embed[T].f` fails): reach f by promotion
						return t.expr(inner.X) + "." + t.objName(sel.Obj())
					}
				}
			}
		}
		// promoted fields become explicit embedding paths (embedded
		// pointer fields are emitted as plain reference fields without
		// promotion; see ifacehelpers.go); selections crossing shim or
		// mapped packages stay single-level (their structs are flattened)
		// v.Embedded with a plain v reads as module.Type to V: parenthesize
		embBase := func() string {
			b := t.expr(x.X)
			if isIdentLike(b) && !strings.Contains(b, ".") {
				b = "(" + b + ")"
			}
			return b
		}
		if segs := t.embeddedPath(sel); segs != nil {
			return embBase() + "." + strings.Join(segs, ".") + "." + t.objName(sel.Obj())
		}
		if idx := sel.Index(); len(idx) > 1 && t.promotedPath(sel, idx) != "" {
			// promoted through embedded fields that survive into the V
			// struct: qualify every hop. V field names are case-folded, so
			// a shallow field can shadow a promoted one that Go keeps
			// distinct (Scanner.line vs embedded Position.Line).
			return embBase() + t.promotedPath(sel, idx) + "." + t.objName(sel.Obj())
		}
		if fv, ok := sel.Obj().(*types.Var); ok && !t.lvalue && t.prog.erasedField(fv) {
			return "go2v.ptr_from[" + t.vType(sel.Type()) + "](" + t.expr(x.X) + "." + t.objName(fv) + ")"
		}
		if fv, ok := sel.Obj().(*types.Var); ok && t.prog.errBoxField(fv) {
			return t.expr(x.X) + "." + t.objName(fv) + ".e"
		}
		return t.expr(x.X) + "." + t.objName(sel.Obj())
	}
	if sel != nil && sel.Kind() == types.MethodExpr && t.callFun != x {
		if lit, ok := t.methodExprLit(sel); ok {
			return lit
		}
	}
	if sel != nil && (sel.Kind() == types.MethodVal || sel.Kind() == types.MethodExpr) {
		isCallee := t.callFun == x
		recv := t.expr(x.X)
		if n, ok := types.Unalias(sel.Recv()).(*types.Named); ok && sel.Kind() == types.MethodVal && !isIterSeq(n) {
			if _, isSig := n.Underlying().(*types.Signature); isSig && !strings.HasPrefix(recv, t.vType(n)+"(") {
				// named fn type parameters are spelled inline (paramVType):
				// restore the type its methods are declared on
				recv = t.vType(n) + "(" + recv + ")"
			}
		}
		if idx := sel.Index(); sel.Kind() == types.MethodVal && len(idx) > 1 && (t.shadowedPromoted(sel) || t.promotedFromShim(sel)) {
			// a promoted method whose V name collides with a shallower
			// one (Go copyTo vs CopyTo): call it through the embedding path
			if pp := t.promotedPath(sel, idx); pp != "" {
				if isIdentLike(recv) && !strings.Contains(recv, ".") {
					recv = "(" + recv + ")"
				}
				recv += pp
			}
		}
		if m, ok := sel.Obj().(*types.Func); ok && sel.Kind() == types.MethodVal && !isCallee && types.IsInterface(sel.Recv()) {
			return t.ifaceMethodValue(recv, m, t.ifaceMethodMut(m), sel.Recv())
		}
		if m, ok := sel.Obj().(*types.Func); ok && sel.Kind() == types.MethodVal {
			rx := ast.Unparen(x.X)
			if u, ok := rx.(*ast.UnaryExpr); ok && u.Op == token.AND {
				rx = ast.Unparen(u.X)
			}
			mutM := t.mutRecvMethods[m.Origin()] || t.stdMethodMut(m) || ((types.IsInterface(sel.Recv()) || isIfaceMethod(m)) && t.ifaceMethodMut(m))
			if _, isTP := sel.Recv().(*types.TypeParam); isTP {
				mutM = true // the instantiation's method may take a mut receiver
			}
			_, recvPtr := t.typeOf(rx).Underlying().(*types.Pointer)
			accessor := recvPtr && strings.Contains(recv, ".go2v_g_") && strings.HasSuffix(recv, "()")
			if _, isConv := t.info.Types[rx]; mutM && isConv && (!t.addressable(rx) || accessor || strings.HasPrefix(recv, "go2v.ptr_from[")) && !t.info.Types[rx].IsType() {
				tmp := t.tmp("recv")
				t.pre = append(t.pre, "mut "+tmp+" := "+recv)
				recv = tmp
			}
		}
		if strings.HasPrefix(recv, "&") {
			recv = "(" + recv + ")" // &T{}.m() would take the address of the call
		}
		if m, ok := sel.Obj().(*types.Func); ok && sel.Kind() == types.MethodVal && !isCallee && !types.IsInterface(sel.Recv()) {
			if pk := t.prog.pkgOf(m.Pkg()); pk != nil && pk.Mode != modeTranslate {
				if sig, ok := t.typeOf(x).(*types.Signature); ok {
					// shim method value: V rejects `x.m` when the receiver
					// might live on the stack; bind it in a closure
					tmp := t.tmp("mrecv")
					t.pre = append(t.pre, "mut "+tmp+" := "+recv)
					var ps, as []string
					for i := 0; i < sig.Params().Len(); i++ {
						ps = append(ps, fmt.Sprintf("a%d_ %s", i, t.paramVType(sig.Params().At(i).Type())))
						as = append(as, fmt.Sprintf("a%d_", i))
					}
					call := tmp + "." + t.objName(sel.Obj()) + "(" + strings.Join(as, ", ") + ")"
					res := t.resultString(sig)
					body := "return " + call
					if res == "" {
						body = call
					} else if strings.TrimSpace(res) == "!" {
						body = call + "!"
					} else if strings.HasPrefix(strings.TrimSpace(res), "!") {
						body = "return " + call + "!"
					}
					return "fn [mut " + tmp + "] (" + strings.Join(ps, ", ") + ")" + res + " { " + body + " }"
				}
			}
			if owner := t.prog.pkgTOf(m.Pkg()); owner != nil {
				msig := m.Type().(*types.Signature)
				anyMut := false
				for i := 0; i < msig.Params().Len(); i++ {
					anyMut = anyMut || owner.shimMutParm[msig.Params().At(i)] || (owner.mutParam[msig.Params().At(i)] && !owner.copyParm[msig.Params().At(i)])
				}
				if sig, ok := t.typeOf(x).(*types.Signature); ok && anyMut && !msig.Variadic() {
					// the V method takes `mut` params the fn type lacks:
					// adapt through a closure
					tmp := t.tmp("mrecv")
					t.pre = append(t.pre, "mut "+tmp+" := "+recv)
					var ps, as, pre []string
					for i := 0; i < sig.Params().Len(); i++ {
						a := fmt.Sprintf("a%d_", i)
						ps = append(ps, a+" "+t.paramVType(sig.Params().At(i).Type()))
						if pv := msig.Params().At(i); owner.shimMutParm[pv] || (owner.mutParam[pv] && !owner.copyParm[pv]) {
							pre = append(pre, "mut m"+a+" := "+a)
							a = "mut m" + a
						}
						as = append(as, a)
					}
					call := tmp + "." + t.objName(m) + "(" + strings.Join(as, ", ") + ")"
					res := t.resultString(sig)
					body := "return " + call
					if r := strings.TrimSpace(res); r == "" {
						body = call
					} else if r == "!" {
						body = call + "!"
					} else if strings.HasPrefix(r, "!") {
						body = "return " + call + "!"
					}
					return "fn [mut " + tmp + "] (" + strings.Join(ps, ", ") + ")" + res + " { " + strings.Join(append(pre, body), "\n") + " }"
				}
			}
		}
		if sel.Kind() == types.MethodVal && !isCallee && isPlainIdent(recv) && (t.derefdIdent(x.X) || t.ptrMethodOnLocal(sel, x.X)) {
			// V 0.5.3: a method value on a `mut r T` param "cannot escape
			// its call site" (r may live on the stack); bind the pointer
			return "(&" + recv + ")." + t.objName(sel.Obj())
		}
		return recv + "." + t.objName(sel.Obj())
	}
	return t.expr(x.X) + "." + safeIdent(snake(x.Sel.Name))
}

// promotedPath renders the embedded-field qualification for a promoted field
// selection ("." + hop + "." + ...). It returns "" when the chain must stay
// unqualified: embedded structs of shim or mapped packages are flattened by
// hand in the shim source, so their promoted fields are plain fields there.
func (t *pkgT) promotedPath(sel *types.Selection, idx []int) string {
	st := sel.Recv()
	path := ""
	for hop, d := range idx[:len(idx)-1] {
		var sf *types.Struct
		for {
			if u, ok := st.Underlying().(*types.Struct); ok {
				sf = u
				break
			}
			if p, ok := st.(*types.Pointer); ok {
				st = p.Elem()
				continue
			}
			if n, ok := st.(*types.Named); ok {
				st = n.Underlying()
				continue
			}
			return ""
		}
		if sf == nil || d >= sf.NumFields() {
			return ""
		}
		emb := sf.Field(d)
		et := derefType(emb.Type())
		named, ok := et.(*types.Named)
		if !ok || named.Obj().Pkg() == nil {
			return ""
		}
		if named.TypeArgs().Len() > 0 {
			return "" // V 0.5.3 C names a generic embed differently: use promotion
		}
		if pk := t.prog.pkgOf(named.Obj().Pkg()); pk == nil || pk.Mode != modeTranslate {
			// flattened or renamed inside a shim / mapped package; the
			// last hop (c.Mutex for a promoted Lock) is still a plain
			// embedded field of a translated struct
			if hop != len(idx)-2 || pk == nil || pk.Mode != modeShim || sel.Kind() != types.MethodVal {
				return ""
			}
		}
		vt := t.vType(et)
		if i := strings.LastIndex(vt, "."); i >= 0 {
			vt = vt[i+1:]
		}
		if _, isPtr := emb.Type().(*types.Pointer); isPtr {
			// a pointer embed is a named field in V (cond, unix_conn)
			vt = t.fieldVName(emb)
		}
		path += "." + vt
		st = emb.Type()
	}
	return path
}

// isLenOf reports whether cl is the Go len() builtin applied to want.
func (t *pkgT) isLenOf(cl *ast.CallExpr, want ast.Expr) bool {
	id, ok := ast.Unparen(cl.Fun).(*ast.Ident)
	if !ok || id.Name != "len" || len(cl.Args) != 1 {
		return false
	}
	a, ok2 := ast.Unparen(cl.Args[0]).(*ast.Ident)
	b, ok3 := ast.Unparen(want).(*ast.Ident)
	return ok2 && ok3 && a.Name == b.Name &&
		t.info.Uses[a] == t.info.Uses[b]
}

// resliceFn registers (once per element type) and returns the name of the
// helper for Go slices past len: within cap it is a view that keeps the
// bytes already there and the remaining cap (V's a[lo..hi] sets cap to
// hi-lo, so yaml's raw_buffer[:0] then looked full forever); past cap it
// grows.
func (t *pkgT) resliceFn(st *types.Slice) string {
	elem := t.vType(st.Elem())
	tps := ""
	if hasTypeParam(st.Elem()) {
		tps = "[" + strings.Join(typeParamNames(st.Elem()), ", ") + "]"
	}
	fn := "go2v_reslice_" + mangle(elem)
	if _, done := t.helpers[fn]; !done {
		lit := elem
		if strings.HasPrefix(elem, "fn ") || strings.HasPrefix(elem, "fn(") {
			// `[]fn (){len: n}` misparses: name the element type
			lit = "Go2vFnT_" + mangle(elem)
			t.addHelper(lit, "type "+lit+" = "+elem+"\n")
		}
		t.addHelper(fn, fmt.Sprintf("fn go2v_reslice_%s%s(mut a []%s, lo int, hi int) []%s {\n\tif hi <= a.cap {\n\t\treturn go2v.view(a, lo, hi)\n\t}\n\tif hi > a.len {\n\t\ta << []%s{len: hi - a.len}\n\t}\n\treturn a[lo..hi]\n}\n", mangle(elem), tps, elem, elem, lit))
		t.imports["go2v"] = true
	}
	return fn
}

func (t *pkgT) needImportsFor(v string) {
	for _, m := range []string{"os.", "strings.", "strconv.", "math.", "time.", "rand.", "json.", "sync.", "go2v.", "go_syscall.", "go_bytes.", "go_time."} {
		for i := strings.Index(v, m); i >= 0; {
			if i == 0 || !(isIdentByte(v[i-1]) || v[i-1] == '.') {
				t.imports[strings.TrimSuffix(m, ".")] = true
				break
			}
			j := strings.Index(v[i+1:], m)
			if j < 0 {
				break
			}
			i += 1 + j
		}
	}
}

func (t *pkgT) unary(x *ast.UnaryExpr) string {
	r := t.unary0(x)
	if x.Op == token.NOT || x.Op == token.SUB || x.Op == token.XOR {
		if n, ok := types.Unalias(t.typeOf(x)).(*types.Named); ok && n.TypeParams().Len() == 0 && t.info.Types[x].Value == nil {
			if _, basic := n.Underlying().(*types.Basic); basic {
				if vt := t.vType(n); !strings.HasPrefix(r, vt+"(") {
					// V 0.5.3 types !b / -x of an aliased basic as the base type
					return vt + "(" + r + ")"
				}
			}
		}
	}
	return r
}

func (t *pkgT) unary0(x *ast.UnaryExpr) string {
	switch x.Op {
	case token.AND:
		if t.retAddr[x] {
			return "&" + t.vType(t.typeOf(x.X)) + "{\n\t\t..." + t.expr(x.X) + "\n\t}"
		}
		if obj, ok := t.foreignGlobalObj(x.X); ok {
			// &pkg.Var of another module's __global: its address accessor
			return "unsafe { &" + t.vType(obj.Type()) + "(" + t.modRef(obj.Pkg()) + ".go2v_g_" + t.objName(obj) + "_ptr()) }"
		}
		if ix, ok := ast.Unparen(x.X).(*ast.IndexExpr); ok {
			// &[]T{v}[0]: the literal is unreachable otherwise, so a fresh
			// heap value is equivalent (V's `&[v][0]` breaks C HEAP macros)
			if cl, ok := ast.Unparen(ix.X).(*ast.CompositeLit); ok && len(cl.Elts) == 1 {
				if st, ok := t.typeOf(cl).Underlying().(*types.Slice); ok {
					if bl, ok := ix.Index.(*ast.BasicLit); ok && bl.Value == "0" {
						if _, kv := cl.Elts[0].(*ast.KeyValueExpr); !kv {
							return "go2v.new_val(" + t.typedFirst(t.elemValue(cl.Elts[0], st.Elem()), cl.Elts[0], st.Elem()) + ")"
						}
					}
				}
			}
		}
		if cl, ok := x.X.(*ast.CompositeLit); ok {
			if ty := t.typeOf(cl); ty != nil && t.vType(ty) == "strings.Builder" {
				// &bytes.Buffer{} / &strings.Builder{}: V's Builder is an
				// array that needs its constructor
				t.imports["go2v"] = true
				t.imports["strings"] = true
				return "go2v.new_val[strings.Builder](strings.new_builder(0))"
			}
			lit := t.compositeLit(cl)
			if strings.HasPrefix(lit, "go2v_zero_") {
				// a helper call (cross-module named array zero): no &call()
				t.imports["go2v"] = true
				return "go2v.new_val[" + t.vType(t.typeOf(cl)) + "](" + lit + ")"
			}
			if n, isNamed := t.typeOf(cl).(*types.Named); isNamed && isMapOrSlice(n) || isNamed && isLoweredArr(t, n) {
				// &Elt([]u8{len: 32}) in a multi-assign: V takes the
				// address of the cast rvalue without heap-allocating it
				t.imports["go2v"] = true
				return "go2v.new_val[" + t.vType(n) + "](" + lit + ")"
			}
			return "&" + lit
		}
		if at, ok := t.typeOf(x.X).Underlying().(*types.Array); ok && !t.loweredArray(at) {
			// V cannot reference a stack fixed array outside unsafe
			return "unsafe { &" + stripUnsafe(t.expr(x.X)) + " }"
		}
		if ix, ok := ast.Unparen(x.X).(*ast.IndexExpr); ok {
			switch t.typeOf(ix.X).Underlying().(type) {
			case *types.Slice, *types.Array:
				return "unsafe { &" + stripUnsafe(t.expr(x.X)) + " }"
			case *types.Pointer:
				if isArrayPtr(t.typeOf(ix.X)) {
					return "unsafe { &" + stripUnsafe(t.expr(x.X)) + " }"
				}
			}
		}
		if inner := fieldBase(x.X); inner != x.X {
			// &xs[i].f: V treats the element as a stack value too
			if ix, ok := inner.(*ast.IndexExpr); ok {
				if _, isSl := t.typeOf(ix.X).Underlying().(*types.Slice); isSl {
					return "unsafe { &" + stripUnsafe(t.expr(x.X)) + " }"
				}
			}
		}
		if v, ok := t.foreignGlobalObj(x.X); ok && v.Pkg() != nil {
			// the address of a foreign global is not representable in V
			// (its storage is module-private); fails at V compile time
			t.warn(x, "cannot take the address of another package's variable %s.%s", v.Pkg().Name(), v.Name())
		}
		return "&" + t.expr(x.X)
	case token.XOR:
		return "~" + t.expr(x.X)
	case token.ARROW:
		return "<-" + t.expr(x.X)
	case token.SUB:
		if tv := t.info.Types[x]; tv.Value != nil {
			return t.constLit(tv.Value, tv.Type)
		}
	}
	return x.Op.String() + t.expr(x.X)
}

func (t *pkgT) binary(x *ast.BinaryExpr) string {
	r := t.binary0(x)
	if x.Op == token.LAND || x.Op == token.LOR {
		if n, ok := types.Unalias(t.typeOf(x)).(*types.Named); ok && n.TypeParams().Len() == 0 && t.info.Types[x].Value == nil {
			if vt := t.vType(n); vt != "bool" && !strings.HasPrefix(r, vt+"(") {
				// V 0.5.3 types a && b of an aliased bool as bool
				return vt + "(" + r + ")"
			}
		}
	}
	return r
}

func (t *pkgT) binary0(x *ast.BinaryExpr) string {
	if tv := t.info.Types[x]; tv.Value != nil {
		return t.constLit(tv.Value, tv.Type)
	}
	if b, ok := t.balanceChain(x); ok {
		return t.expr(b)
	}
	// nil comparisons
	if x.Op == token.EQL || x.Op == token.NEQ {
		var other ast.Expr
		if id, ok := x.Y.(*ast.Ident); ok && id.Name == "nil" {
			other = x.X
		} else if id, ok := x.X.(*ast.Ident); ok && id.Name == "nil" {
			other = x.Y
		}
		if other != nil {
			return t.nilCompare(other, x.Op == token.EQL)
		}
	}
	lt := t.typeOf(x.X)
	rt := t.typeOf(x.Y)
	if x.Op == token.EQL || x.Op == token.NEQ {
		if s, ok := t.errCompare(x, lt, rt); ok {
			return s
		}
		if isErrorType(lt) && isErrorType(rt) && t.vType(lt) == "IError" && t.vType(rt) == "IError" {
			return t.ierrEq(t.expr(x.X), t.expr(x.Y), x.Op == token.NEQ)
		}
		if s, ok := t.ifaceCompare(x, lt, rt); ok {
			return s
		}
		if s, ok := t.structCompare(x, lt, rt); ok {
			return s
		}
		if _, tp := lt.(*types.TypeParam); tp && types.Identical(lt, rt) {
			// Go compares pointers and interfaces by identity
			t.imports["go2v"] = true
			s := "go2v.same[" + t.vType(lt) + "](unsafe { voidptr(&" + t.expr(x.X) + ") }, unsafe { voidptr(&" + t.expr(x.Y) + ") })"
			if x.Op == token.NEQ {
				s = "!" + s
			}
			return s
		}
		_, lp := lt.Underlying().(*types.Pointer)
		_, rp := rt.Underlying().(*types.Pointer)
		if lp && rp {
			// V's == on references compares the pointees; Go compares addresses
			ptrOf := func(e ast.Expr) string {
				v := t.expr(e)
				if strings.HasPrefix(v, "&") {
					v = "unsafe { " + v + " }" // V: `&a` of a param might be on the stack
				}
				return "voidptr(" + v + ")"
			}
			return ptrOf(x.X) + " " + x.Op.String() + " " + ptrOf(x.Y)
		}
	}
	l := t.operand(x.X, rt, x.Op)
	npre := len(t.pre)
	r := t.operand(x.Y, lt, x.Op)
	if (x.Op == token.LAND || x.Op == token.LOR) && len(t.pre) > npre {
		// the right operand's pre-statements must only run when Go would
		// evaluate it (short-circuit)
		ypre := append([]string(nil), t.pre[npre:]...)
		t.pre = t.pre[:npre]
		sc := t.tmp("sc")
		cond := sc
		if x.Op == token.LOR {
			cond = "!" + sc
		}
		t.pre = append(t.pre, "mut "+sc+" := "+l, "if "+cond+" {")
		t.pre = append(t.pre, ypre...)
		t.pre = append(t.pre, sc+" = "+r, "}")
		return sc
	}
	// V rejects mixed && / || without parens; parenthesise lower-precedence children
	if b, ok := x.X.(*ast.BinaryExpr); ok && b.Op.Precedence() != x.Op.Precedence() && t.info.Types[b].Value == nil {
		l = "(" + l + ")"
	}
	if b, ok := x.Y.(*ast.BinaryExpr); ok && b.Op.Precedence() != x.Op.Precedence() && t.info.Types[b].Value == nil {
		r = "(" + r + ")"
	}
	op := x.Op.String()
	switch x.Op {
	case token.AND_NOT:
		return l + " & ~" + r
	case token.SHL, token.SHR:
		// V requires matching widths for shift counts in some cases
		r = t.expr(x.Y)
		if t.info.Types[x.X].Value != nil && t.info.Types[x].Value == nil {
			// 1 << n: V types the literal by the count (u8 n: 1<<8 == 0);
			// Go gives it the shift expression's type
			if b, ok := t.typeOf(x).Underlying().(*types.Basic); ok && b.Info()&types.IsInteger != 0 {
				l = t.vType(t.typeOf(x)) + "(" + l + ")"
			}
		}
		if tv := t.info.Types[x.Y]; tv.Value != nil {
			r = tv.Value.ExactString()
		} else if _, named := t.typeOf(x.Y).(*types.Named); named {
			r = "u64(" + r + ")" // V shifts need a plain integer count
		}
		if x.Op == token.SHR && t.vType(lt) == "rune" {
			// V's rune is unsigned: Go's arithmetic shift needs the signed type
			return "rune(i32(" + l + ") >> " + r + ")"
		}
		if tv := t.info.Types[x.Y]; tv.Value != nil && t.vType(lt) == "int" {
			if n, ok := constant.Int64Val(constant.ToInt(tv.Value)); ok && n >= 32 {
				// Go's int is 64-bit, V's 32: x >> 63 (sign mask) in i64
				return "int(i64(" + l + ") " + op + " " + r + ")"
			}
		}
	case token.LSS, token.GTR, token.LEQ, token.GEQ:
		// V's rune is u32 while Go's rune is i32: order comparisons on a
		// rune against a constant (e.g. NoPadding == -1 vs 0xff) must go
		// through the signed 32-bit type.
		if t.vType(lt) == "rune" || t.vType(rt) == "rune" {
			wrap := func(e ast.Expr) string {
				s := t.expr(e)
				if t.vType(t.typeOf(e)) == "rune" {
					return "i32(" + s + ")"
				}
				return s
			}
			return wrap(x.X) + " " + op + " " + wrap(x.Y)
		}
	case token.EQL, token.NEQ:
		// V folds `a == a` by comparing the operands' printed forms, and
		// prints `unsafe { ... }` without its body: f(unsafe { X{p: a} }) ==
		// f(unsafe { X{p: b} }) became true. Parens keep the forms apart.
		if l != r && (strings.Contains(l, "unsafe {") || strings.Contains(r, "unsafe {")) {
			l = "(" + l + ")"
		}
	}
	return l + " " + op + " " + r
}

// operand renders a binary operand, typing untyped constants by the other side.
func (t *pkgT) operand(e ast.Expr, other types.Type, op token.Token) string {
	tv := t.info.Types[e]
	if tv.Value != nil {
		tt := tv.Type
		if isUntyped(tt) && other != nil && !isUntyped(other) {
			tt = other
		}
		if isUntyped(tt) {
			tt = types.Default(tt)
		}
		return t.constLit(tv.Value, tt)
	}
	s := t.expr(e)
	if needsParens(e) {
		return s
	}
	return s
}

func needsParens(e ast.Expr) bool { return false }

func (t *pkgT) nilCompare(e ast.Expr, eq bool) string {
	tt := t.typeOf(e)
	s := t.expr(e)
	if isErrorType(tt) && t.vType(tt) == "IError" {
		if !isPlainIdent(s) {
			// V 0.5.3 narrows a field after `if x.f !is none { return }` to
			// an empty type; checking a cast keeps the field an IError
			s = "IError(" + s + ")"
		}
		if eq {
			return s + " is none"
		}
		return s + " !is none"
	}
	op := "!="
	if eq {
		op = "=="
	}
	if _, isPtr := tt.Underlying().(*types.Pointer); isPtr && t.derefdIdent(e) && isPlainIdent(s) {
		// a `mut buf T` param (V 0.5.3: no nil compare of a non-pointer,
		// strings.Builder is an array)
		return "voidptr(&" + s + ") " + op + " unsafe { nil }"
	}
	if _, ok := t.isPMap(tt); ok {
		if eq {
			return "isnil(" + s + ")"
		}
		return "!isnil(" + s + ")"
	}
	if _, ok := tt.Underlying().(*types.Chan); ok {
		// V channels are always allocated: nil is a shared sentinel
		t.imports["go2v"] = true
		test := "go2v.is_nil_chan(voidptr(" + s + "))"
		if eq {
			return test
		}
		return "!" + test
	}
	switch tt.Underlying().(type) {
	case *types.Slice, *types.Map:
		// V slices and maps have no nil state (a []T(unsafe{nil}) value
		// crashes on any access), so Go's nil-vs-empty distinction is not
		// representable: the length test is the closest mapping, and
		// statically non-nil operands fold to Go's exact constant.
		if t.provablyNonNilSliceMap(e) {
			if eq {
				return "false"
			}
			return "true"
		}
		if _, isSl := tt.Underlying().(*types.Slice); isSl {
			// a nil slice has no backing array; make([]T, 0) and []T{}
			// get one (go2v.empty) so the distinction survives
			if eq {
				return "isnil(" + s + ".data)"
			}
			return "!isnil(" + s + ".data)"
		}
		return s + ".len " + op + " 0"
	case *types.Interface:
		if n := t.nilIface(tt); n != "" {
			if eq {
				// not `x is N`: V would treat that as a smart cast of a mut x
				return "(" + s + " !is " + n + ") == false" // V 0.5.3 smart-casts through !(x !is N)
			}
			// (== true: a bare `x !is N` smart-casts a mut x to N in else)
			return "(" + s + " !is " + n + ") == true"
		}
		// shim/mapped interfaces have no sentinel struct: a nil one holds
		// a nil object pointer (isnil() of the interface itself is false)
		t.imports["go2v"] = true
		if eq {
			return "go2v.ikey(" + s + ") == unsafe { nil }"
		}
		return "go2v.ikey(" + s + ") != unsafe { nil }"
	}
	return s + " " + op + " unsafe { nil }"
}

// provablyNonNilSliceMap reports whether a slice/map expression can never be
// nil in Go, letting a nil comparison fold to a constant instead of the
// lossy length test: composite literals, make(), and string-to-slice
// conversions (an empty input still converts to a non-nil slice).
func (t *pkgT) provablyNonNilSliceMap(e ast.Expr) bool {
	switch x := ast.Unparen(e).(type) {
	case *ast.CompositeLit:
		return true
	case *ast.CallExpr:
		if t.isBuiltin(x.Fun, "make") {
			return true
		}
		if tv, ok := t.info.Types[x.Fun]; ok && tv.IsType() && len(x.Args) == 1 {
			if _, isSlice := tv.Type.Underlying().(*types.Slice); isSlice {
				if b, ok := t.typeOf(x.Args[0]).Underlying().(*types.Basic); ok && b.Info()&types.IsString != 0 {
					return true
				}
			}
		}
	}
	return false
}

// ---- calls ----

// rawExpr renders a result call without wrapping its error into a value;
// the caller adds `or {}` / `!`.
func (t *pkgT) rawExpr(e ast.Expr) string {
	saved := t.raw
	t.raw = ast.Unparen(e)
	s := t.expr(e)
	t.raw = saved
	return s
}

func (t *pkgT) call(c *ast.CallExpr) string {
	if t.raw != c && t.isResultCall(c) {
		sig := t.info.Types[c.Fun].Type.Underlying().(*types.Signature)
		if sig.Results().Len() == 1 {
			// error used as a value: run the call as a pre-statement (pre
			// lines already honor short-circuit evaluation); a closure
			// would capture copies of the variables the call mutates
			inner := t.rawExpr(c)
			ev := t.tmp("ev")
			t.pre = append(t.pre, "mut "+ev+" := IError(none)", inner+" or { "+ev+" = err }")
			return ev
		}
		t.warn(c, "multi-value result call used as value")
	}
	if t.raw == c {
		t.raw = nil
	}
	fun := ast.Unparen(c.Fun)
	ftv := t.info.Types[fun]
	if ftv.IsType() {
		return t.conversion(c, ftv.Type)
	}
	if id, ok := fun.(*ast.Ident); ok {
		if b, ok := t.info.Uses[id].(*types.Builtin); ok {
			return t.builtinCall(b.Name(), c)
		}
	}
	if ix, ok := fun.(*ast.IndexExpr); ok {
		if fn, ok := t.info.Uses[selIdent(ix.X)].(*types.Func); ok && fn.Pkg() != nil && fn.Pkg().Path() == "reflect" && fn.Name() == "TypeFor" {
			return t.reflectStaticType(t.info.Types[ix.Index].Type)
		}
		if fn, ok := t.info.Uses[selIdent(ix.X)].(*types.Func); ok && fn.Pkg() != nil && fn.Pkg().Path() == "errors" && fn.Name() == "AsType" {
			if s, ok := t.stdCall("errors", "AsType", c); ok {
				return s
			}
		}
	}
	if sel, ok := fun.(*ast.SelectorExpr); ok {
		if id, ok := sel.X.(*ast.Ident); ok {
			if pn, ok := t.info.Uses[id].(*types.PkgName); ok {
				if s, ok := t.stdCall(pn.Imported().Path(), sel.Sel.Name, c); ok {
					return s
				}
			}
		}
		if s := t.info.Selections[sel]; s != nil && s.Kind() == types.MethodVal {
			if r, ok := t.pmapMethodCall(c, sel, s); ok {
				return r
			}
			if r, ok := t.stdMethodCall(s, sel, c); ok {
				return r
			}
		}
	}
	sig, _ := ftv.Type.Underlying().(*types.Signature)
	t.callFun = fun
	f := t.expr(fun)
	if ix, ok := fun.(*ast.IndexExpr); ok {
		switch t.typeOf(ix.X).Underlying().(type) {
		case *types.Slice, *types.Array, *types.Map, *types.Pointer:
			// fns[i](x): V reads name[expr](...) as a generic call
			f = "(" + f + ")"
		}
	}
	if u, ok := fun.(*ast.UnaryExpr); ok && u.Op == token.ARROW {
		// (<-ch)(): V parses <-ch() and miscompiles the parenthesized form
		tmp := t.tmp("rf")
		t.pre = append(t.pre, tmp+" := "+f)
		f = tmp
	}
	if strings.HasPrefix(f, "*") {
		// V cannot call `(*p)(args)` (it reads `(*p)` then `(args)`)
		tmp := t.tmp("fp")
		t.pre = append(t.pre, tmp+" := "+f)
		f = tmp
	}
	if isIterSeq(t.typeOf(fun)) && len(c.Args) == 1 {
		// iter.Seq is lowered to a slice: calling it feeds yield
		t.imports["go2v"] = true
		return "go2v.seq_call(" + f + ", " + t.expr(c.Args[0]) + ")"
	}
	if se, ok := fun.(*ast.SelectorExpr); ok {
		base, _ := ast.Unparen(se.X).(*ast.Ident)
		if s := t.info.Selections[se]; s != nil && s.Kind() == types.FieldVal && hasTypeParam(derefType(s.Recv())) && base != nil && t.mutParam[t.info.Uses[base]] {
			// V calls a fn field of a generic struct through a `mut`
			// param with `.` in C (p.f(x)): call a local copy instead
			// (only there: generic fn-typed locals elsewhere can take the
			// first instance's type)
			tmp := t.tmp("ff")
			t.pre = append(t.pre, tmp+" := "+f)
			f = tmp
		}
	}
	if _, isCall := fun.(*ast.CallExpr); isCall {
		// V cannot call a call's result directly: f()(x)
		tmp := t.tmp("cf")
		t.pre = append(t.pre, tmp+" := "+f)
		f = tmp
	}
	if d := t.duckTypeArgs(fun, c); d != "" && strings.HasSuffix(f, "]") {
		f = f[:len(f)-1] + d + "]" // explicit f[A, B](...): add the duck types
	}
	return f + t.inferredTypeArgs(fun, c) + "(" + t.args(c, sig) + ")"
}

// ifaceMethodValue renders a method value bound to an interface (V has no
// such values) as a closure over the receiver.
func (t *pkgT) ifaceMethodValue(recv string, m *types.Func, mut bool, recvT types.Type) string {
	sig := m.Type().(*types.Signature)
	tmp := t.tmp("mv")
	if mut {
		t.pre = append(t.pre, "mut "+tmp+" := "+recv)
	} else {
		t.pre = append(t.pre, tmp+" := "+recv)
	}
	var args []string
	for i := 0; i < sig.Params().Len(); i++ {
		a := fmt.Sprintf("p%d_", i)
		if sig.Variadic() && i == sig.Params().Len()-1 {
			a = "..." + a
		}
		args = append(args, a)
	}
	capt := tmp
	if mut {
		capt = "mut " + tmp
	}
	params := strings.Builder{}
	for i := 0; i < sig.Params().Len(); i++ {
		if i > 0 {
			params.WriteString(", ")
		}
		ty := t.vType(sig.Params().At(i).Type())
		if sig.Variadic() && i == sig.Params().Len()-1 {
			ty = "..." + t.variadicElemV(sig.Params().At(i).Type().(*types.Slice).Elem(), sig.Recv() != nil)
		}
		fmt.Fprintf(&params, "p%d_ %s", i, ty)
	}
	call := tmp + "." + t.objName(m) + "(" + strings.Join(args, ", ") + ")"
	body := "return " + call
	if sig.Results().Len() == 0 {
		body = call
	}
	gen := ""
	if tp, ok := recvT.(*types.TypeParam); ok {
		gen = "[" + tpName(tp) + "] " // V: a closure over a T value must be generic
	}
	return "fn [" + capt + "] " + gen + "(" + params.String() + ")" + t.resultString(sig) + " { " + body + " }"
}

// inferredTypeArgs spells out type arguments Go inferred for a generic
// function call; V's inference is weaker.
func (t *pkgT) inferredTypeArgs(fun ast.Expr, c *ast.CallExpr) string {
	var id *ast.Ident
	switch f := fun.(type) {
	case *ast.Ident:
		id = f
	case *ast.SelectorExpr:
		id = f.Sel
	default:
		return ""
	}
	fo, ok := t.info.Uses[id].(*types.Func)
	if !ok || fo.Pkg() == nil {
		return ""
	}
	// the slices shim takes only the element types: Go's S ~[]E params
	// are dropped (V infers E from a []&T argument as T)
	shim := fo.Pkg().Path() == "slices"
	if !shim && !t.isTranslated(fo.Pkg().Path()) {
		return ""
	}
	inst, ok2 := t.info.Instances[id]
	if !ok2 || inst.TypeArgs.Len() == 0 {
		return ""
	}
	tps := fo.Type().(*types.Signature).TypeParams()
	var as []string
	for i := 0; i < inst.TypeArgs.Len(); i++ {
		if shim && i < tps.Len() && isSliceConstraint(tps.At(i)) {
			continue
		}
		as = append(as, t.elemType(inst.TypeArgs.At(i))) // `[fn ()]` misparses
	}
	if d := t.duckTypeArgs(fun, c); d != "" {
		as = append(as, strings.TrimPrefix(d, ", "))
	}
	if len(as) == 0 {
		return ""
	}
	return "[" + strings.Join(as, ", ") + "]"
}

func (t *pkgT) args(c *ast.CallExpr, sig *types.Signature) string {
	if len(c.Args) == 1 && sig != nil {
		if tu, ok := t.typeOf(c.Args[0]).(*types.Tuple); ok && tu.Len() > 1 {
			// f(g()) with a multi-value g: unpack into temps first
			resCall := t.isResultCall(c.Args[0])
			var call string
			if resCall {
				call = t.rawExpr(c.Args[0])
			} else {
				call = t.expr(c.Args[0])
			}
			var names, out []string
			// a std template that swallows the error (buf.Write → `or { 0 }`)
			swallowed := !resCall && isErrorType(tu.At(tu.Len()-1).Type()) && strings.HasSuffix(call, " or { 0 }")
			for i := 0; i < tu.Len(); i++ {
				nm := t.tmp("mv")
				if swallowed && i == tu.Len()-1 {
					t.pre = append(t.pre, "mut "+nm+" := IError(none)")
					out = append(out, nm)
					continue
				}
				if resCall && i == tu.Len()-1 {
					// the error result: set from the or block
					t.pre = append(t.pre, "mut "+nm+" := IError(none)")
					var zs []string
					for j := 0; j < tu.Len()-1; j++ {
						zs = append(zs, orVal(t.zeroValue(tu.At(j).Type())))
					}
					call += " or { " + nm + " = err; " + strings.Join(zs, ", ") + " }"
					out = append(out, nm)
					continue
				}
				names = append(names, "mut "+nm)
				arg := nm
				if i < sig.Params().Len() {
					pv := sig.Params().At(i)
					if o := pv.Origin(); o != nil {
						pv = o
					}
					if t.mutParam[pv] && !t.copyParm[pv] {
						arg = "mut " + nm
					}
				}
				out = append(out, arg)
			}
			t.pre = append(t.pre, strings.Join(names, ", ")+" := "+call)
			return strings.Join(out, ", ")
		}
	}
	var out []string
	var shimForced *types.Var
	for i, a := range c.Args {
		if t.argOverride != nil && i < len(t.argOverride) && t.argOverride[i] != "" {
			out = append(out, t.argOverride[i])
			continue
		}
		var pt types.Type
		var pv *types.Var
		if sig != nil {
			n := sig.Params().Len()
			switch {
			case sig.Variadic() && i >= n-1:
				pv = sig.Params().At(n - 1)
				if c.Ellipsis.IsValid() {
					pt = pv.Type()
				} else {
					pt = pv.Type().(*types.Slice).Elem()
				}
				if o := pv.Origin(); o != nil {
					pv = o // generic calls record instantiated params; the mut maps in mut.go are keyed on declaration objects (pt stays the concrete instantiated type)
				}
			case i < n:
				pv = sig.Params().At(i)
				pt = pv.Type()
				if o := pv.Origin(); o != nil {
					pv = o // generic calls record instantiated params; the mut maps in mut.go are keyed on declaration objects (pt stays the concrete instantiated type)
				}
			}
		}
		if pv != nil && isDuckParam(pv) {
			out = append(out, t.expr(a)) // passed as is (see isDuckParam)
			continue
		}
		if pv != nil && i == 0 && !t.mutParam[pv] {
			if sel, ok := ast.Unparen(c.Fun).(*ast.SelectorExpr); ok {
				if fn, ok := t.info.Uses[sel.Sel].(*types.Func); ok && fn.Type().(*types.Signature).Recv() != nil && t.shimIfaceMutParam(fn.Origin(), 0) {
					shimForced = pv
				}
			}
		}
		s := t.valueExpr(a, pt, false)
		if pt != nil && !fixedVMap(pt) {
			if _, pm := t.isPMap(pt); pm {
				if cf := calleeFunc(t.info, c); cf != nil && cf.Pkg() != nil && t.isShim(cf.Pkg().Path()) {
					// a hand-written shim takes a plain V map
					t.imports["go2v"] = true
					s = "go2v.pmap_to_map(" + s + ")"
				}
			}
		}
		if id, ok := ast.Unparen(a).(*ast.Ident); ok && pt != nil && types.IsInterface(pt) && calleeFunc(t.info, c) == nil {
			if o := t.info.Uses[id]; o != nil && t.mutParam[o] && s == t.objName(o) {
				// V passes a mut interface param to a fn value by address
				t.imports["go2v"] = true
				s = "go2v.cpi(" + s + ")"
			}
		}
		if pv != nil && pt != nil && hasTypeParam(pv.Type()) {
			if _, isMap := pv.Type().Underlying().(*types.Map); isMap {
				if _, pm := t.isPMap(pt); pm {
					if _, gpm := t.isPMap(pv.Type()); !gpm {
						s = "go2v.pmap_plain(" + s + ")" // generic map[K]V param: V instantiates a plain map
					}
				}
			}
		}
		// a mut temp holding a slice expression must stay a view: V clones
		// slice expressions on mut assignment, but Go slice arguments alias
		// the caller's array (element writes must reach it)
		sliceArg := false
		if _, sl := t.typeOf(a).Underlying().(*types.Slice); sl && !strings.HasPrefix(s, "unsafe {") {
			sliceArg = true
		}
		if i == 0 && t.shimMutCall(c) {
			if !t.addressable(ast.Unparen(a)) || !vLvalue(s) {
				tmp := t.tmp("marg")
				init := s
				if sliceArg {
					init = "unsafe { " + init + " }"
				}
				t.pre = append(t.pre, "mut "+tmp+" := "+init)
				s = tmp
			}
			s = "mut " + s
		} else if pv != nil && ((t.mutParam[pv] && !t.copyParm[pv]) || shimForced == pv) {
			full := s
			if vt := t.vType(pt) + "("; types.IsInterface(pt) && strings.HasPrefix(s, vt) && strings.HasSuffix(s, ")") {
				s = s[len(vt) : len(s)-1] // V cannot pass a conversion as mut
			}
			inner := ast.Unparen(a)
			if at := t.typeOf(a); types.IsInterface(pt) && (!types.IsInterface(at) || (!types.Identical(at, pt) && t.vType(at) != t.vType(pt))) {
				// a concrete value for an interface mut param: the variable
				// must have the interface type
				if types.IsInterface(at) && !isEmptyIface(at) && !isErrorType(at) && !isErrorType(pt) {
					if it, ok := pt.Underlying().(*types.Interface); ok && !it.Empty() && strings.TrimSpace(full) == strings.TrimSpace(t.expr(a)) {
						// interface to a different interface: V converts
						// only along embedding, so go through the implementers
						full = t.ifaceHelper(at, pt, it) + "_to(" + full + ")"
					}
				}
				tmp := t.tmp("marg")
				t.pre = append(t.pre, "mut "+tmp+" := "+full)
				out = append(out, "mut "+tmp)
				continue
			}
			if u, ok := inner.(*ast.UnaryExpr); ok && u.Op == token.AND {
				if _, isLit := ast.Unparen(u.X).(*ast.CompositeLit); isLit {
					// &T{...} escapes in Go; keep it as the heap reference
					// itself (V accepts &T where a mut T is expected) —
					// a plain local copy would live on the V stack.
					tmp := t.tmp("marg")
					t.pre = append(t.pre, "mut "+tmp+" := "+s)
					out = append(out, "mut "+tmp)
					continue
				}
				s = t.expr(u.X)
				inner = ast.Unparen(u.X)
			}
			if !t.addressable(inner) || !vLvalue(s) || (shimForced == pv && sliceArg) || t.shimPkgVar(inner) {
				// V can only pass variables as mut
				tmp := t.tmp("marg")
				init := s
				if sliceArg {
					init = "unsafe { " + init + " }"
				}
				t.pre = append(t.pre, "mut "+tmp+" := "+init)
				s = tmp
			}
			s = "mut " + s
		}
		if t.erasedTPArg(c, i) {
			t.imports["go2v"] = true
			s = "go2v.dup(" + strings.TrimPrefix(s, "mut ") + ")"
		}
		if c.Ellipsis.IsValid() && i == len(c.Args)-1 {
			// spelled-out fn variadics (variadicElemV) do not accept a slice of
			// a fn alias; re-type the elements
			if sl, ok := t.typeOf(a).Underlying().(*types.Slice); ok && !strings.HasPrefix(s, "mut ") && !t.info.Types[a].IsNil() && !hasTypeParam(sl.Elem()) {
				if sig, isSig := sl.Elem().Underlying().(*types.Signature); isSig {
					_, named := types.Unalias(sl.Elem()).(*types.Named)
					srcSpelled := false // method variadics are re-typed on entry (paramList)
					dstSpelled := isMethodCall(t.info, c)
					from, to := t.elemType(sl.Elem()), t.vType(sig)
					if named && srcSpelled {
						from = t.vType(sig)
					}
					if named && !dstSpelled {
						to = t.vType(sl.Elem())
					}
					if (named && srcSpelled != dstSpelled) || (!named && dstSpelled && !srcSpelled) {
						s = "(" + s + ").map(fn (e " + from + ") " + to + " { return e })"
					}
				}
			}
			if id, ok := ast.Unparen(a).(*ast.Ident); ok {
				if v, ok := t.info.Uses[id].(*types.Var); ok && t.mut[v] && t.fn != nil && t.fn.sig != nil && t.isParamOf(v, t.fn.sig) {
					// `...p` of a mut []T param: V spreads the param's
					// pointer (`_t.len` on an array*)
					s = "unsafe { " + s + "[..] }"
				}
			}
			s = "..." + s
		}
		out = append(out, s)
	}
	if sig != nil && sig.Variadic() && !c.Ellipsis.IsValid() && len(out) == len(c.Args) && len(out)-(sig.Params().Len()-1) >= 2 && t.isFieldCall(c) {
		// V passes 2+ variadic args of a struct fn field call as
		// separate C args: pass them as one explicit array
		n := sig.Params().Len() - 1
		el := sig.Params().At(n).Type().(*types.Slice).Elem()
		first := out[n]
		if types.IsInterface(el) && !strings.HasPrefix(first, t.vType(el)+"(") {
			first = t.vType(el) + "(" + first + ")"
		}
		out = append(out[:n:n], "...["+strings.Join(append([]string{first}, out[n+1:]...), ", ")+"]")
	}
	return strings.Join(out, ", ")
}

// isFieldCall reports whether c calls a struct field of func type.
func (t *pkgT) isFieldCall(c *ast.CallExpr) bool {
	se, ok := ast.Unparen(c.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	sel := t.info.Selections[se]
	return sel != nil && sel.Kind() == types.FieldVal
}

func (t *pkgT) conversion(c *ast.CallExpr, to types.Type) string {
	arg := c.Args[0]
	from := t.typeOf(arg)
	if tv := t.info.Types[c]; tv.Value != nil {
		return t.constLit(tv.Value, tv.Type)
	}
	if t.info.Types[arg].IsNil() {
		return t.zeroValue(to)
	}
	a := t.expr(arg)
	tu := to.Underlying()
	fu := from.Underlying()
	if _, ok := tu.(*types.Chan); ok {
		if _, ok := fu.(*types.Chan); ok {
			return a // (<-chan T)(ch): V has no directional channel types
		}
	}
	if id, ok := ast.Unparen(arg).(*ast.Ident); ok && t.fn != nil && t.fn.sig != nil && t.fn.sig.Variadic() {
		// V cannot cast a variadic parameter: slice it into a plain array
		ps := t.fn.sig.Params()
		if t.info.Uses[id] == ps.At(ps.Len()-1) {
			a += "[..]"
		}
	}
	if _, tp := from.(*types.TypeParam); tp {
		if sl, ok := tu.(*types.Slice); ok {
			if b, ok := sl.Elem().Underlying().(*types.Basic); ok && b.Kind() == types.Int32 {
				t.imports["go2v"] = true
				return "go2v.to_runes[" + t.vType(from) + "](" + a + ")"
			}
		}
	}
	if _, tp := to.(*types.TypeParam); tp && isStringOrBytes(from) {
		// T(x) with T ~string|~[]byte: every instance compiles each branch
		t.imports["go2v"] = true
		return "go2v.conv_sb[" + t.vType(to) + ", " + t.vType(from) + "](" + a + ")"
	}
	if _, isSl := fu.(*types.Slice); isSl && strings.HasPrefix(a, "[]") {
		if _, named := to.(*types.Named); named && strings.Contains(t.vType(to), ".") {
			// V misparses `mod.Named([]u8{...})` (see make)
			t.imports["go2v"] = true
			a = "go2v.non_nil(" + a + ")"
		}
	}
	if _, isSl := fu.(*types.Slice); isSl {
		if r, ok := t.sliceToArray(a, to); ok {
			return r
		}
	}
	if tb, ok := tu.(*types.Basic); ok && tb.Info()&types.IsString != 0 {
		if tp, isTP := from.(*types.TypeParam); isTP && typeSetHasString(tp) {
			t.imports["go2v"] = true
			return "go2v.tp_str(" + a + ")" // []byte | string type parameter
		}
		switch f := fu.(type) {
		case *types.Slice:
			if eb, ok := f.Elem().Underlying().(*types.Basic); ok {
				if eb.Kind() == types.Byte {
					return a + ".bytestr()"
				}
				if eb.Kind() == types.Rune {
					return a + ".string()"
				}
			}
		case *types.Basic:
			if f.Info()&types.IsInteger != 0 {
				return "rune(" + a + ").str()"
			}
			if f.Info()&types.IsString != 0 {
				if _, named := to.(*types.Named); named {
					return t.vType(to) + "(" + a + ")"
				}
				if _, named := from.(*types.Named); named {
					return "string(" + a + ")" // V string aliases do not mix in +
				}
				return a
			}
		}
	}
	if ts, ok := tu.(*types.Slice); ok {
		if fb, ok := fu.(*types.Basic); ok && fb.Info()&types.IsString != 0 {
			if !isIdentLike(a) && !strings.HasSuffix(a, ")") {
				a = "(" + a + ")" // '"' + s + '"'.bytes() would convert only the last operand
			} else if _, bin := ast.Unparen(c.Args[0]).(*ast.BinaryExpr); bin {
				a = "(" + a + ")"
			}
			if eb, ok := ts.Elem().Underlying().(*types.Basic); ok && eb.Kind() == types.Rune {
				return a + ".runes()"
			}
			return a + ".bytes()"
		}
	}
	if types.IsInterface(to) && !isErrorType(to) {
		// pointers and fixed arrays box through wrappers so the dynamic
		// type is distinguishable (see ifacehelpers.go)
		if cvt := t.boxWrap(from, a); cvt != "" {
			return t.vType(to) + "(" + cvt + ")"
		}
		if _, tp := from.(*types.TypeParam); !tp && types.IsInterface(from) && !types.Identical(from, to) {
			return t.ifaceConv(a, from, to) // interface to interface
		}
		if _, tp := from.(*types.TypeParam); tp && t.vType(to) == "go2v.Any" {
			t.imports["go2v"] = true
			return "go2v.any_of(" + a + ")" // see anyFrom
		}
		return t.vType(to) + "(" + a + ")"
	}
	if isErrorType(to) {
		return "IError(" + a + ")"
	}
	if p, ok := to.(*types.Pointer); ok {
		if at, ok := p.Elem().Underlying().(*types.Array); ok && t.loweredArray(at) && isUnsafePtr(fu) {
			// raw memory viewed as a lowered (slice) array
			t.imports["go2v"] = true
			return "unsafe { " + t.vType(to) + "(go2v.arr_view[" + t.elemType(at.Elem()) + "](" + stripUnsafe(a) + ", " + fmt.Sprint(at.Len()) + ")) }"
		}
		if _, fromPtr := fu.(*types.Pointer); fromPtr {
			if b, basic := p.Elem().Underlying().(*types.Basic); basic && b.Info()&types.IsString != 0 {
				// &Str(voidptr(p)) with Str a string type renders
				// as the address of a converted temporary
				t.imports["go2v"] = true
				return "go2v.ptr_as[" + t.vType(p.Elem()) + "](unsafe { voidptr(" + stripUnsafe(a) + ") })"
			}
			// *A -> *B between types with the same layout
			return "unsafe { " + t.vType(to) + "(voidptr(" + stripUnsafe(a) + ")) }"
		}
		return t.vType(p) + "(" + a + ")"
	}
	if _, ok := tu.(*types.Signature); ok {
		return a
	}
	if b, ok := tu.(*types.Basic); ok && b.Kind() == types.UnsafePointer {
		if fp, ok := fu.(*types.Pointer); ok {
			if at, ok := fp.Elem().Underlying().(*types.Array); ok && t.loweredArray(at) {
				if id := strings.TrimPrefix(a, "&"); id != a && isIdentLike(id) {
					a = id // (&k).data: V emits (&k)->data on a slice it holds by pointer
				}
				return "voidptr((" + a + ").data)" // the elements, not the V slice header
			}
		}
		if fp, ok := fu.(*types.Pointer); ok {
			if eb, ok := fp.Elem().Underlying().(*types.Basic); ok && eb.Info()&types.IsString != 0 {
				// V: casting &string to voidptr needs unsafe
				return "unsafe { voidptr(" + stripUnsafe(a) + ") }"
			}
		}
		if n, ok := types.Unalias(from).(*types.Named); ok && strings.HasSuffix(a, ")") {
			if _, isPtr := n.Underlying().(*types.Pointer); isPtr {
				// V casts a pointer alias through its address
				// (`*(voidptr*)&call()`): needs an lvalue
				tmp := t.tmp("pa")
				t.pre = append(t.pre, tmp+" := "+a)
				return "voidptr(" + tmp + ")"
			}
		}
	}
	if _, ok := tu.(*types.Struct); ok {
		// V cannot cast between struct types: reinterpret a copy (Go
		// struct conversions require identical underlying layouts)
		if t.vType(to) == t.vType(from) {
			return a
		}
		tmp := t.tmp("sc")
		t.pre = append(t.pre, tmp+" := unsafe { "+stripUnsafe(a)+" }")
		return "unsafe { (*(&" + t.vType(to) + "(voidptr(&" + tmp + ")))) }"
	}
	if fb, ok := from.Underlying().(*types.Basic); ok && t.vType(from) == "rune" && fb.Kind() == types.Int32 {
		if tb, ok := tu.(*types.Basic); ok && (tb.Info()&types.IsFloat != 0 || tb.Kind() == types.Int || tb.Kind() == types.Int64) {
			if tv := t.info.Types[c.Args[0]]; tv.Value == nil {
				// V rune is u32 (Go: int32) and V 0.5.3 int is 64-bit:
				// sign-extend through i32 (int(rune(-1)) == -1)
				return t.vType(to) + "(i32(" + a + "))"
			}
		}
	}
	return t.vType(to) + "(" + a + ")"
}

func (t *pkgT) builtinCall(name string, c *ast.CallExpr) string {
	switch name {
	case "len":
		if _, ok := t.isPMap(t.typeOf(c.Args[0])); ok {
			return t.expr(c.Args[0]) + ".len()"
		}
		if _, ok := t.typeOf(c.Args[0]).Underlying().(*types.Chan); ok {
			return "int(" + t.expr(c.Args[0]) + ".len)" // V: u32
		}
		return derefParen(t.expr(c.Args[0])) + ".len"
	case "cap":
		if _, ok := t.typeOf(c.Args[0]).Underlying().(*types.Chan); ok {
			return "int(" + t.expr(c.Args[0]) + ".cap)"
		}
		return derefParen(t.expr(c.Args[0])) + ".cap"
	case "append":
		st := t.typeOf(c).Underlying().(*types.Slice)
		elem := t.vType(st.Elem())
		// b is a plain array: V mis-checks variadic interface parameters
		tps := ""
		if hasTypeParam(st.Elem()) {
			tps = "[" + strings.Join(typeParamNames(st.Elem()), ", ") + "]"
		}
		push := "\tr << b\n"
		t.addHelper("append_"+elem, fmt.Sprintf("fn go2v_append_%s%s(a []%s, b []%s) []%s {\n\tmut r := unsafe { a }\n%s\treturn r\n}\n", mangle(elem), tps, elem, elem, elem, push))
		fn := "go2v_append_" + mangle(elem)

		base := t.expr(c.Args[0])
		if len(c.Args) == 1 {
			return base
		}
		if c.Ellipsis.IsValid() {
			rest := t.expr(c.Args[1])
			if b, ok := t.typeOf(c.Args[1]).Underlying().(*types.Basic); ok && b.Info()&types.IsString != 0 {
				rest += ".bytes()"
			}
			return t.namedSlice(c, fn+"("+base+", "+rest+")")
		}
		var as []string
		for i, a := range c.Args[1:] {
			v := t.valueExpr(a, st.Elem(), false)
			if i == 0 {
				v = t.typedFirst(v, a, st.Elem())
			}
			as = append(as, v)
		}
		return t.namedSlice(c, fn+"("+base+", ["+strings.Join(as, ", ")+"])")
	case "make":
		ty := t.typeOf(c.Args[0])
		switch u := ty.Underlying().(type) {
		case *types.Slice:
			vt := t.vType(ty)
			if len(c.Args) == 1 {
				return vt + "{}"
			}
			if isConstZero(t.info.Types[c.Args[1]]) && (len(c.Args) == 2 || isConstZero(t.info.Types[c.Args[2]])) {
				t.imports["go2v"] = true
				e := "go2v.empty[" + t.elemType(u.Elem()) + "]()"
				if _, named := ty.(*types.Named); named {
					return vt + "(" + e + ")"
				}
				return e
			}
			base := vt
			if _, named := ty.(*types.Named); named {
				base = "[]" + t.vType(u.Elem()) // V miscompiles Named{len: n}
			}
			s := base + "{len: " + t.lenArg(c.Args[1])
			if len(c.Args) > 2 {
				s += ", cap: " + t.lenArg(c.Args[2])
			}
			_, isTP := u.Elem().(*types.TypeParam)
			if _, isPM := t.isPMap(u.Elem()); isPM || (types.IsInterface(u.Elem()) && !isTP && !isErrorType(u.Elem())) {
				if z := t.nilFor(u.Elem()); z != "unsafe { nil }" {
					s += ", init: " + z // V zero-fills interfaces with garbage
				}
			}
			s += "}"
			// V allocates a backing array only for a nonzero len or cap:
			// known only when one of them is a nonzero constant
			// (make([]T, 0, n) with n == 0 at run time was nil)
			lt := t.info.Types[c.Args[1]]
			constLen := lt.Value != nil && !isConstZero(lt)
			if len(c.Args) > 2 && t.info.Types[c.Args[2]].Value != nil {
				constLen = !isConstZero(t.info.Types[c.Args[2]]) || constLen
			}
			if !constLen || (base != vt && strings.Contains(vt, ".")) {
				// (V misparses `mod.Named([]u8{...})`: the element type gets
				// the module prefix; a call in between avoids it.)
				// make([]T, n) with n == 0 at run time is still non-nil in Go;
				// V leaves the backing array nil, which `== nil` would see
				t.imports["go2v"] = true
				s = "go2v.non_nil(" + s + ")"
			}
			if base != vt {
				return vt + "(" + s + ")"
			}
			return s
		case *types.Map:
			if pm, ok := t.isPMap(ty); ok {
				return t.pmapNew(pm)
			}
			return t.vType(ty) + "{}"
		case *types.Chan:
			el := t.vType(u.Elem())
			if strings.HasPrefix(el, "fn ") || strings.HasPrefix(el, "fn(") {
				// `chan fn (){cap: n}` misparses: name the element type
				lit := "Go2vFnT_" + mangle(el)
				t.addHelper(lit, "type "+lit+" = "+el+"\n")
				el = lit
			}
			if len(c.Args) > 1 {
				return "chan " + el + "{cap: int(" + t.expr(c.Args[1]) + ")}"
			}
			if t.prog.selSendElems[types.TypeString(u.Elem(), nil)] {
				return "chan " + el + "{cap: 1}" // see markSelectSends
			}
			return "chan " + el + "{}"
		}
	case "new":
		ty := t.typeOf(c.Args[0])
		if t.vType(ty) == "strings.Builder" {
			t.imports["go2v"] = true
			t.imports["strings"] = true
			return "go2v.new_val[strings.Builder](strings.new_builder(0))"
		}
		if _, tp := ty.(*types.TypeParam); tp {
			// `&T(x)` casts x to a pointer
			t.imports["go2v"] = true
			return "go2v.new_val[" + t.vType(ty) + "](" + t.zeroValue(ty) + ")"
		}
		switch ty.Underlying().(type) {
		case *types.Struct:
			return "&" + t.vType(ty) + "{}"
		case *types.Slice, *types.Map, *types.Array, *types.Basic:
			// (&i32(0) would cast the number to a pointer)
			t.imports["go2v"] = true
			return "go2v.new_val[" + t.vType(ty) + "](" + t.zeroValue(ty) + ")"
		}
		return "&" + t.vType(ty) + "(" + t.zeroValue(ty) + ")"
	case "delete":
		mt := t.typeOf(c.Args[0]).Underlying().(*types.Map)
		return t.expr(c.Args[0]) + ".delete(" + t.valueExpr(c.Args[1], mt.Key(), false) + ")"
	case "copy":
		dt := t.typeOf(c.Args[0]).Underlying().(*types.Slice)
		elem := t.vType(dt.Elem())
		tps := ""
		if hasTypeParam(dt.Elem()) {
			tps = "[" + strings.Join(typeParamNames(dt.Elem()), ", ") + "]"
		}
		t.addHelper("copy_"+elem, fmt.Sprintf("fn go2v_copy_%s%s(mut dst []%s, src []%s) int {\n\tgo2v_n := if dst.len < src.len { dst.len } else { src.len }\n\tif go2v_n > 0 && u64(dst.data) > u64(src.data) {\n\t\t// overlapping move to higher addresses (Go copy is memmove)\n\t\tfor go2v_i := go2v_n - 1; go2v_i >= 0; go2v_i-- {\n\t\t\tdst[go2v_i] = src[go2v_i]\n\t\t}\n\t\treturn go2v_n\n\t}\n\tfor go2v_i in 0 .. go2v_n {\n\t\tdst[go2v_i] = src[go2v_i]\n\t}\n\treturn go2v_n\n}\n", mangle(elem), tps, elem, elem))
		src := t.expr(c.Args[1])
		if b, ok := t.typeOf(c.Args[1]).Underlying().(*types.Basic); ok && b.Info()&types.IsString != 0 {
			src += ".bytes()"
		}
		dst := t.expr(c.Args[0])
		if strings.Contains(dst, "(") || strings.HasPrefix(dst, "unsafe {") {
			// V passes only variables as mut: alias dst through a temp
			tmp := t.tmp("marg")
			init := dst
			if !strings.HasPrefix(init, "unsafe {") {
				init = "unsafe { " + stripUnsafe(init) + " }"
			}
			t.pre = append(t.pre, "mut "+tmp+" := "+init)
			dst = tmp
		}
		return "go2v_copy_" + mangle(elem) + "(mut " + dst + ", " + src + ")"
	case "panic":
		a := c.Args[0]
		at := t.typeOf(a)
		if isErrorType(at) {
			return "panic(" + t.expr(a) + ".msg())"
		}
		if b, ok := at.Underlying().(*types.Basic); ok && b.Info()&types.IsString != 0 {
			return "panic(" + t.valueExpr(a, at, false) + ")"
		}
		return "panic(" + t.fmtValue(a, 'v', false) + ")"
	case "print", "println":
		var parts []string
		for _, a := range c.Args {
			parts = append(parts, t.fmtValue(a, 'v', false))
		}
		sep := " + "
		if name == "println" {
			sep = " + ' ' + "
		}
		s := strings.Join(parts, sep)
		if s == "" {
			s = "''"
		}
		if name == "println" {
			return "eprintln(" + s + ")"
		}
		return "eprint(" + s + ")"
	case "min", "max":
		var as []string
		rt := t.typeOf(c)
		for _, a := range c.Args {
			as = append(as, t.valueExpr(a, rt, false))
		}
		op := "<"
		if name == "max" {
			op = ">"
		}
		vt := t.vType(rt)
		key := name + "_" + vt
		tps := ""
		if hasTypeParam(rt) {
			tps = "[" + strings.Join(typeParamNames(rt), ", ") + "]"
		}
		t.addHelper(key, fmt.Sprintf("fn go2v_%s_%s%s(a %s, b ...%s) %s {\n\tmut m := a\n\tfor x in b {\n\t\tif x %s m {\n\t\t\tm = x\n\t\t}\n\t}\n\treturn m\n}\n", name, mangle(vt), tps, vt, vt, vt, op))
		return fmt.Sprintf("go2v_%s_%s(%s)", name, mangle(vt), strings.Join(as, ", "))
	case "clear":
		at := t.typeOf(c.Args[0])
		if _, ok := at.Underlying().(*types.Map); ok { // V maps and PMap both have clear()
			return t.expr(c.Args[0]) + ".clear()"
		}
		x := t.expr(c.Args[0])
		if _, isSl := ast.Unparen(c.Args[0]).(*ast.SliceExpr); isSl {
			tmp := t.tmp("cl")
			t.pre = append(t.pre, "mut "+tmp+" := unsafe { "+stripUnsafe(x)+" }")
			x = tmp
		}
		return "for i_ in 0 .. " + x + ".len { " + x + "[i_] = " + t.zeroValue(at.Underlying().(*types.Slice).Elem()) + " }"
	case "complex":
		t.warn(c, "complex numbers are not supported; using the real part")
		return "f64(" + t.expr(c.Args[0]) + ")"
	case "real":
		return "f64(" + t.expr(c.Args[0]) + ")"
	case "imag":
		t.warn(c, "complex numbers are not supported; imag() is 0")
		return "f64(0)"
	case "recover":
		t.warn(c, "recover() is not supported; returns nil")
		t.imports["go2v"] = true
		return "go2v.Any(go2v.Nil{})"
	case "close":
		// wake selects parked in go2v.sel_park (only ever a statement: as
		// a defer body or an expression statement both lines run)
		t.imports["go2v"] = true
		return t.expr(c.Args[0]) + ".close()\ngo2v.sel_notify()"
	}
	t.warn(c, "unsupported builtin %s", name)
	return "UNSUPPORTED_" + name
}

func mangle(s string) string {
	r := strings.NewReplacer("[]", "arr_", "&", "ref_", "[", "_", "]", "_", ".", "_", " ", "", "(", "_", ")", "_", ",", "_", "!", "res_", "?", "opt_")
	return snake(r.Replace(s))
}

// lenArg renders a make() length or capacity: V wants an int there.
func (t *pkgT) lenArg(e ast.Expr) string {
	v := t.expr(e)
	if b, ok := t.typeOf(e).Underlying().(*types.Basic); ok && b.Kind() != types.Int && b.Info()&types.IsUntyped == 0 {
		return "int(" + v + ")"
	}
	if isTypeParam(t.typeOf(e)) {
		return "int(" + v + ")" // a generic integer index
	}
	return v
}

// sliceToArray renders Go's slice-to-array conversions [N]T(s) (a copy)
// and (*[N]T)(s) (a pointer aliasing s's first N elements); both panic
// when len(s) < N.
func (t *pkgT) sliceToArray(a string, to types.Type) (string, bool) {
	ptr := false
	at := to
	if p, ok := to.Underlying().(*types.Pointer); ok {
		ptr = true
		at = p.Elem()
	}
	arr, ok := at.Underlying().(*types.Array)
	if !ok {
		return "", false
	}
	t.imports["go2v"] = true
	n := fmt.Sprint(arr.Len())
	chk := "go2v.slice_at_least(" + a + ", " + n + ")"
	lowered := t.loweredArray(arr)
	vt := t.vType(at)
	switch {
	case ptr && lowered:
		pt := strings.TrimPrefix(t.vType(to), "&")
		return "go2v.new_val[" + pt + "](" + pt + "(unsafe { " + chk + "[.." + n + "] }))", true
	case ptr:
		return "unsafe { " + t.vType(to) + "(" + chk + ".data) }", true
	case lowered:
		return vt + "((" + chk + "[.." + n + "]).clone())", true // V 0.5.3: f()[..n].clone() emits a `range` type
	}
	tmp := t.tmp("arr")
	t.pre = append(t.pre, "mut "+tmp+" := "+vt+"{}")
	if arr.Len() > 0 {
		t.pre = append(t.pre, "unsafe { vmemcpy(&"+tmp+"[0], "+chk+".data, "+n+" * int(sizeof("+t.elemType(arr.Elem())+"))) }")
	}
	return tmp, true
}

// sliceView renders a Go slice expression on a slice: a view that keeps
// Go's capacity (cap(a)-lo), so appends within it write in place and
// reslicing past len works, as in Go. x[:] stays x.
func (t *pkgT) sliceView(base, lo, hi string) string {
	if lo == "" && hi == "" {
		return base
	}
	t.imports["go2v"] = true
	if lo == "" {
		lo = "0"
	}
	if hi == "" {
		return "go2v.view_from(" + base + ", " + lo + ")"
	}
	return "go2v.view(" + base + ", " + lo + ", " + hi + ")"
}

// vLvalue reports whether V source s looks like a variable path (a.b[i].c)
// that V accepts as a mut argument: no call outside index brackets.
func vLvalue(s string) bool {
	depth := 0
	start := 0
	if strings.HasPrefix(s, "(") {
		// (v).Embedded: a parenthesized plain identifier base
		if j := strings.Index(s, ")"); j > 1 && isIdentLike(s[1:j]) && !strings.Contains(s[1:j], ".") && (j+1 == len(s) || s[j+1] == '.') {
			start = j + 1
		}
	}
	for i := start; i < len(s); i++ {
		switch s[i] {
		case '[':
			depth++
		case ']':
			depth--
		case '(', ' ', '{':
			if depth == 0 {
				return false
			}
		}
	}
	return s != ""
}

// stripUnsafe removes the unsafe { ... } blocks inside s, for wrapping s
// in one outer unsafe block (V rejects nested ones).
func stripUnsafe(s string) string {
	const open = "unsafe { "
	for {
		i := strings.Index(s, open)
		if i < 0 {
			return s
		}
		depth := 1
		j := i + len(open)
		for ; j < len(s) && depth > 0; j++ {
			switch s[j] {
			case '{':
				depth++
			case '}':
				depth--
			}
		}
		if depth != 0 {
			return s
		}
		// s[j-1] is the matching '}', preceded by a space
		inner := strings.TrimSuffix(s[i+len(open):j-1], " ")
		s = s[:i] + inner + s[j:]
	}
}

// isArrayPtr reports whether ty is a pointer to an array type.
func isArrayPtr(ty types.Type) bool {
	if p, ok := ty.(*types.Pointer); ok {
		_, isArr := p.Elem().Underlying().(*types.Array)
		return isArr
	}
	return false
}

// ---- literals ----

// addrComposite renders &T{...} for an elided composite of type ty. V's
// Builder is an array alias that needs its constructor (and `[&strings.Builder{}]`
// also confuses V's parser).
func (t *pkgT) addrComposite(cl *ast.CompositeLit, ty types.Type) string {
	if t.vType(ty) == "strings.Builder" {
		t.imports["go2v"] = true
		t.imports["strings"] = true
		return "go2v.new_val[strings.Builder](strings.new_builder(0))"
	}
	return "&" + t.compositeOf(cl, ty)
}

func (t *pkgT) compositeLit(cl *ast.CompositeLit) string {
	t.litDepth++
	defer func() { t.litDepth-- }()
	ty := t.info.Types[cl].Type
	if p, ok := ty.(*types.Pointer); ok {
		// &T elided inside slice literals
		return t.addrComposite(cl, p.Elem())
	}
	return t.compositeOf(cl, ty)
}

func (t *pkgT) compositeOf(cl *ast.CompositeLit, ty types.Type) string {
	t.compDepth++
	s := t.compositeOf2(cl, ty)
	t.compDepth--
	if _, named := ty.(*types.Named); named && strings.HasPrefix(s, "[") {
		switch ty.Underlying().(type) {
		case *types.Slice:
			return t.vType(ty) + "(" + s + ")"
		case *types.Array:
			if t.compDepth > 0 && strings.HasSuffix(s, "]!") {
				// the enclosing field/element type gives the alias; V's cgen
				// breaks on Alias([..]!) inside const initializers
				return s
			}
			return t.vType(ty) + "(" + s + ")"
		}
	}
	if _, named := ty.(*types.Named); named && strings.HasPrefix(s, "{") {
		if _, isMap := ty.Underlying().(*types.Map); isMap {
			return t.vType(ty) + "(" + s + ")"
		}
	}
	return s
}

func (t *pkgT) compositeOf2(cl *ast.CompositeLit, ty types.Type) string {
	switch u := ty.Underlying().(type) {
	case *types.Struct:
		var parts []string
		for i, el := range cl.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				key := kv.Key.(*ast.Ident)
				f := t.info.Uses[key].(*types.Var)
				parts = append(parts, t.objName(f)+": "+t.errBoxWrap(f, t.fieldValue(kv.Value, f.Type())))
				continue
			}
			f := u.Field(i)
			parts = append(parts, t.objName(f)+": "+t.errBoxWrap(f, t.fieldValue(el, f.Type())))
		}
		shadow := t.embedShadowed(u)
		if len(shadow) > 0 {
			// V rejects a literal naming an outer field that shadows a
			// field promoted from an embed: assign those afterwards
			var keep, late []string
			for _, p := range parts {
				if shadow[p[:strings.Index(p, ":")]] {
					late = append(late, p)
				} else {
					keep = append(keep, p)
				}
			}
			if len(late) > 0 {
				tmp := t.tmp("cl")
				t.pre = append(t.pre, "mut "+tmp+" := "+t.vType(ty)+"{"+strings.Join(keep, ", ")+"}")
				for _, p := range late {
					i := strings.Index(p, ":")
					t.pre = append(t.pre, tmp+"."+p[:i]+" ="+p[i+1:])
				}
				return tmp
			}
		}
		return t.vType(ty) + "{" + strings.Join(parts, ", ") + "}"
	case *types.Slice:
		if len(cl.Elts) == 0 {
			t.imports["go2v"] = true
			e := "go2v.empty[" + t.elemType(u.Elem()) + "]()" // non-nil, like Go
			if _, named := ty.(*types.Named); named {
				return t.vType(ty) + "(" + e + ")"
			}
			return e
		}
		if hasKeys(cl) {
			return t.keyedArray(cl, u.Elem(), ty, -1)
		}
		var parts []string
		for i, el := range cl.Elts {
			v := t.elemValue(el, u.Elem())
			if i == 0 {
				v = t.typedFirst(v, el, u.Elem())
			}
			parts = append(parts, v)
		}
		return "[" + strings.Join(parts, ", ") + "]"
	case *types.Array:
		if len(cl.Elts) == 0 {
			return t.zeroValue(ty) // (lowered arrays need len; nested ones init)
		}
		if t.loweredArray(u) && !hasKeys(cl) {
			var parts []string
			for i, el := range cl.Elts {
				v := t.elemValue(el, u.Elem())
				if i == 0 {
					v = t.typedFirst(v, el, u.Elem())
				}
				parts = append(parts, v)
			}
			for len(parts) < int(u.Len()) {
				parts = append(parts, t.zeroValue(u.Elem())) // Go zero-fills the rest
			}
			return "[" + strings.Join(parts, ", ") + "]"
		}
		if hasKeys(cl) {
			return t.keyedArray(cl, u.Elem(), ty, int(u.Len()))
		}
		var parts []string
		for i, el := range cl.Elts {
			v := t.elemValue(el, u.Elem())
			if i == 0 {
				v = t.typedFirst(v, el, u.Elem())
			}
			parts = append(parts, v)
		}
		for i := len(cl.Elts); i < int(u.Len()); i++ {
			parts = append(parts, t.zeroValue(u.Elem()))
		}
		return "[" + strings.Join(parts, ", ") + "]!"
	case *types.Map:
		if pm, ok := t.isPMap(ty); ok {
			if len(cl.Elts) == 0 {
				return t.pmapNew(pm)
			}
			ks, vs := "", ""
			for i, el := range cl.Elts {
				kv := el.(*ast.KeyValueExpr)
				if i > 0 {
					ks += ", "
					vs += ", "
				}
				if kvT := t.vType(pm.Key()); kvT == "string" {
					// no casts: V mis-emits `volatilestring` for repeated
					// string() casts, and a cast first key forces C temps that
					// corrupt the value array's temps (`volatilego2v__Any`)
					ks += t.elemValue(kv.Key, pm.Key())
				} else if ke := t.elemValue(kv.Key, pm.Key()); strings.HasSuffix(ke, "]!") {
					// a cast fixed literal becomes `(({..}))`, which gcc
					// rejects inside a const's array initializer
					ks += ke
				} else {
					ks += kvT + "(" + ke + ")"
				}
				if _, lit := ast.Unparen(kv.Value).(*ast.BasicLit); lit && i == 0 && types.IsInterface(pm.Elem()) {
					// V emits `volatileT` (no space) for a cast literal as the
					// first element of a hoisted array literal: go through cp
					vs += t.vType(pm.Elem()) + "(go2v.cp(" + t.expr(kv.Value) + "))"
				} else {
					vs += t.elemValue(kv.Value, pm.Elem())
				}
				if i == 0 {
					vs = t.typedFirst(vs, kv.Value, pm.Elem())
				}
			}
			return "go2v.pmap_of" + t.pmapArgs(pm) + "([" + ks + "], [" + vs + "])"
		}
		if len(cl.Elts) == 0 {
			return t.vType(ty) + "{}"
		}
		var parts []string
		for i, el := range cl.Elts {
			kv := el.(*ast.KeyValueExpr)
			k := t.elemValue(kv.Key, u.Key())
			v := t.elemValue(kv.Value, u.Elem())
			if ue, ok := ast.Unparen(kv.Value).(*ast.UnaryExpr); ok && ue.Op == token.AND && t.fn != nil {
				if _, isId := ast.Unparen(ue.X).(*ast.Ident); isId {
					// V 0.5.3 stores a heap copy for `{'a': &local}`
					tmp := t.tmp("mp")
					t.pre = append(t.pre, tmp+" := "+v)
					v = tmp
				}
			}
			if i == 0 {
				k = t.typedFirst(k, kv.Key, u.Key())
				v = t.typedFirst(v, kv.Value, u.Elem())
			}
			parts = append(parts, k+": "+v)
		}
		return "{\n" + strings.Repeat("\t", t.ind+1) + strings.Join(parts, "\n"+strings.Repeat("\t", t.ind+1)) + "\n" + strings.Repeat("\t", t.ind) + "}"
	}
	t.warn(cl, "unsupported composite literal of %s", ty)
	return "UNSUPPORTED_LIT"
}

func hasKeys(cl *ast.CompositeLit) bool {
	for _, e := range cl.Elts {
		if _, ok := e.(*ast.KeyValueExpr); ok {
			return true
		}
	}
	return false
}

func (t *pkgT) keyedArray(cl *ast.CompositeLit, elem, ty types.Type, n int) string {
	vals := map[int64]string{}
	var idx, max int64
	for _, el := range cl.Elts {
		if kv, ok := el.(*ast.KeyValueExpr); ok {
			tv := t.info.Types[kv.Key]
			if v, ok := constInt(tv); ok {
				idx = v
			}
			vals[idx] = t.elemValue(kv.Value, elem)
		} else {
			vals[idx] = t.elemValue(el, elem)
		}
		idx++
		if idx > max {
			max = idx
		}
	}
	if n >= 0 {
		max = int64(n)
	}
	var parts []string
	for i := int64(0); i < max; i++ {
		v, ok := vals[i]
		if !ok {
			v = t.zeroValue(elem)
		}
		if i == 0 {
			v = t.typedFirstStr(v, elem)
		}
		parts = append(parts, v)
	}
	s := "[" + strings.Join(parts, ", ") + "]"
	if n >= 0 {
		if at, ok := ty.Underlying().(*types.Array); !ok || !t.loweredArray(at) {
			s += "!"
		}
	}
	return s
}

func (t *pkgT) fieldValue(e ast.Expr, ft types.Type) string {
	v := t.elemValue(e, ft)
	_, isPtr := ft.Underlying().(*types.Pointer)
	if _, pm := t.isPMap(ft); pm {
		isPtr = true
	}
	if _, isSl := ft.Underlying().(*types.Slice); isSl {
		ue := ast.Unparen(e)
		if se, ok := ue.(*ast.SliceExpr); ok && se.Low == nil && se.High == nil {
			ue = ast.Unparen(se.X) // arr[:] of a package array renders as arr
		}
		if id, ok := ue.(*ast.Ident); ok {
			if pv, isVar := t.info.Uses[id].(*types.Var); isVar && pv.Parent() == t.pkg.Scope() && !strings.Contains(v, "unsafe") {
				// read-only package slices are V consts, which V refuses to
				// store in a mut field unless shared explicitly
				return "unsafe { " + v + " }"
			}
		}
	}
	if isPtr {
		if id, ok := ast.Unparen(e).(*ast.Ident); ok {
			if _, isVar := t.info.Uses[id].(*types.Var); isVar && !strings.Contains(v, "unsafe") {
				// V rejects storing a pointer from an immutable variable
				return "unsafe { " + v + " }"
			}
		}
	}
	return v
}

// elemValue renders an element of a composite literal, filling elided types.
func (t *pkgT) elemValue(e ast.Expr, et types.Type) string {
	if cl, ok := e.(*ast.CompositeLit); ok && cl.Type == nil {
		if p, ok := et.(*types.Pointer); ok {
			return t.addrComposite(cl, p.Elem())
		}
		return t.compositeOf(cl, et)
	}
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		if cl, ok := u.X.(*ast.CompositeLit); ok && cl.Type == nil {
			return t.addrComposite(cl, derefType(et))
		}
	}
	return t.valueExpr(e, et, false)
}

// typedFirst makes V infer the element type from the first element.
func (t *pkgT) typedFirst(v string, e ast.Expr, et types.Type) string {
	if types.IsInterface(et) {
		if strings.HasPrefix(v, t.vType(et)+"(") {
			return v // already an explicit constructor of et: don't double-wrap
		}
		return t.vType(et) + "(" + v + ")"
	}
	if tv := t.info.Types[e]; tv.Type != nil && !isUntyped(tv.Type) && types.Identical(tv.Type, et) {
		if _, isBasic := et.Underlying().(*types.Basic); !isBasic {
			return v
		}
		if _, named := et.(*types.Named); !named {
			return v
		}
	}
	return t.typedFirstStr(v, et)
}

func (t *pkgT) typedFirstStr(v string, et types.Type) string {
	if types.IsInterface(et) {
		if strings.HasPrefix(v, t.vType(et)+"(") {
			return v // already an explicit constructor of et: don't double-wrap
		}
		return t.vType(et) + "(" + v + ")"
	}
	vt := t.vType(et)
	if _, isBasic := et.Underlying().(*types.Basic); isBasic {
		if strings.HasPrefix(v, vt+"(") {
			return v
		}
		switch vt {
		case "int", "string", "bool", "f64":
			if _, named := et.(*types.Named); !named {
				return v
			}
		}
		if strings.HasPrefix(v, "`") && vt == "rune" {
			return v
		}
		return vt + "(" + v + ")"
	}
	return v
}

// ---- closures ----

func (t *pkgT) funcLit(fl *ast.FuncLit) string {
	sig := t.info.Types[fl].Type.(*types.Signature)
	saved, savedOut, savedInd := t.fn, t.out, t.ind
	savedPre := t.pre
	t.pre = nil
	caps, capObjs := t.capturesOfObjs(fl)
	t.fn = &funcCtx{sig: sig, result: isResultSig(sig), parent: saved}
	t.out = &bytes.Buffer{}
	t.ind = savedInd + 1
	savedCaps := t.closureCaps
	t.closureCaps = closureCapturedObjs(t.info, fl.Body)
	params, copies := t.paramList(sig, fl.Type.Params)
	t.closureCaps = savedCaps
	for _, c := range copies {
		t.p("%s", c)
	}
	if sig.Results().Len() > 0 && sig.Results().At(0).Name() != "" {
		for i := 0; i < sig.Results().Len(); i++ {
			r := sig.Results().At(i)
			t.fn.named = append(t.fn.named, r)
			if t.boxed[r] {
				t.p("%s", t.defineLine(r, t.zeroValue(r.Type())))
				continue
			}
			t.p("mut %s := %s", t.objName(r), t.zeroValue(r.Type()))
		}
	}
	t.emitDeferSetup(fl.Body)
	savedRedo := t.redoVLabel // labels do not reach into other function bodies
	t.redoVLabel = ""
	t.redoWrapped = false
	t.stmtList(fl.Body.List)
	t.redoVLabel = savedRedo
	if t.redoWrapped && (hasTopLabel(fl.Body.List) || !endsInReturn(fl.Body.List)) {
		t.panicUnreachable()
	}
	t.redoWrapped = false
	if len(t.fn.named) > 0 && !terminates(fl.Body.List) {
		t.emitReturn(&ast.ReturnStmt{})
	} else if sig.Results().Len() > 0 && (endsInfiniteFor(fl.Body.List) || endsSelect(fl.Body.List)) {
		t.panicUnreachable() // a final `for {}`: V wants a return
	}
	body := t.out.String()
	t.fn, t.out, t.ind = saved, savedOut, savedInd
	gen := ""
	// V treats closures inside generic functions as non-generic unless
	// they list the type parameters they use: fn [caps] [T, U] (...)
	tps := t.enclosingTPs(funcLitTypeParams(t.info, fl))
	if len(t.duckLetters) > 0 && len(tps) > 0 {
		seenD := map[string]bool{}
		for _, x := range tps {
			seenD[x] = true
		}
		ast.Inspect(fl, func(n ast.Node) bool {
			if id, ok := n.(*ast.Ident); ok {
				if l, ok := t.duckLetters[t.info.Uses[id]]; ok && !seenD[l] {
					seenD[l] = true
					tps = append(tps, l) // the closure uses a duck param
				}
			}
			return true
		})
	}
	if len(tps) > 0 {
		gen = "[" + strings.Join(tps, ", ") + "] "
		if len(caps) == 0 {
			// `fn [] [T]` does not parse: capture a dummy
			gc := t.tmp("gc")
			savedPre = append(savedPre, gc+" := 0")
			caps = []string{gc}
		}
		// V's C backend only declares generic instances a generic closure
		// uses when the enclosing body mentions them too
		seenInst := map[string]bool{}
		ast.Inspect(fl.Body, func(n ast.Node) bool {
			e, ok := n.(ast.Expr)
			if !ok {
				return true
			}
			tt := t.typeOf(e)
			if tt == nil {
				return true
			}
			tt = derefType(tt)
			if nt, ok := tt.(*types.Named); ok && nt.TypeArgs().Len() > 0 && hasTypeParam(nt) && !types.IsInterface(nt) {
				if _, isSt := nt.Underlying().(*types.Struct); isSt {
					if vt := t.vType(nt); !seenInst[vt] {
						seenInst[vt] = true
						savedPre = append(savedPre, "_ := unsafe { &"+vt+"(nil) }")
					}
				}
			}
			return true
		})
		// generic pointer boxes built in the closure (Box[T]{p: r}) too
		for i := 0; ; {
			j := strings.Index(body[i:], "Go2vPtrBox")
			if j < 0 {
				break
			}
			st := i + j
			for st > 0 && (body[st-1] == '.' || body[st-1] == '_' || body[st-1] >= 'a' && body[st-1] <= 'z' || body[st-1] >= 'A' && body[st-1] <= 'Z' || body[st-1] >= '0' && body[st-1] <= '9') {
				st--
			}
			k := i + j + len("Go2vPtrBox")
			for k < len(body) && (body[k] == '_' || body[k] >= 'a' && body[k] <= 'z' || body[k] >= 'A' && body[k] <= 'Z' || body[k] >= '0' && body[k] <= '9') {
				k++
			}
			i = k
			if k >= len(body) || body[k] != '[' {
				continue
			}
			end := matchClose(body, k, '[', ']')
			if end < 0 {
				continue
			}
			if vt := body[st : end+1]; !seenInst[vt] {
				seenInst[vt] = true
				savedPre = append(savedPre, "_ := unsafe { &"+vt+"(nil) }")
			}
			i = end + 1
		}
	}
	res := t.resultString(sig)
	if r := recFnOf(sig); r != nil {
		// returns voidptr like the alias, so the literal needs no cast
		t.recSelf = r
		res = t.resultString(sig)
		t.recSelf = nil
	}
	lit := "fn " + capList(caps) + gen + "(" + params + ")" + res + " {\n" + body + strings.Repeat("\t", t.ind) + "}"
	t.pre = savedPre
	if gen != "" {
		if name := t.monoClosure(fl, caps, tps, params, t.resultString(sig), body); name != "" {
			return name
		}
		if h := t.hoistGenericClosure(caps, capObjs, tps, params, t.resultString(sig), body); h != "" {
			lit = h
		}
		// V instantiates a generic closure passed straight into a generic
		// call with the callee's same-named type parameters; bind it first
		name := t.tmp("gfn")
		t.pre = append(t.pre, name+" := "+lit)
		return name
	}
	return lit
}

// funcLitTypeParams lists the type parameters that types inside fl mention.
func funcLitTypeParams(info *types.Info, fl *ast.FuncLit) []string {
	seen := map[string]bool{}
	var out []string
	ast.Inspect(fl, func(n ast.Node) bool {
		e, ok := n.(ast.Expr)
		if !ok {
			return true
		}
		if tv, ok := info.Types[e]; ok && tv.Type != nil {
			for _, nm := range typeParamNames(tv.Type) {
				if !seen[nm] {
					seen[nm] = true
					out = append(out, nm)
				}
			}
		}
		return true
	})
	sort.Strings(out)
	return out
}

// isIdentLike reports whether s is a plain (possibly dotted) identifier.
func isIdentLike(s string) bool {
	if s == "" {
		return false
	}
	for i, r := range s {
		if r == '_' || r == '.' || (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (i > 0 && r >= '0' && r <= '9') {
			continue
		}
		return false
	}
	return true
}

// foreignConst renders a reference to a constant of another translated
// package by name when its V type matches the use (needed in match arms).
func (t *pkgT) foreignConst(c *types.Const, use types.Type) (string, bool) {
	pk := t.prog.pkgOf(c.Pkg())
	if pk == nil || pk.Mode != modeTranslate || c.Pkg() == t.pkg || !c.Exported() || use == nil {
		return "", false
	}
	if isUntyped(c.Type()) {
		if _, named := use.(*types.Named); named || t.vType(use) != t.vType(types.Default(c.Type())) {
			return "", false
		}
	} else if !types.Identical(c.Type(), use) {
		return "", false
	}
	return t.modRef(c.Pkg()) + "." + t.objName(c), true
}

// shimMutCall reports whether c calls a shim function whose first argument
// is mutated (declared `mut` in the V shim).
func (t *pkgT) shimMutCall(c *ast.CallExpr) bool {
	sel, ok := ast.Unparen(c.Fun).(*ast.SelectorExpr)
	if !ok {
		return false
	}
	f, ok := t.info.Uses[sel.Sel].(*types.Func)
	if !ok || f.Pkg() == nil {
		return false
	}
	if !t.isShim(f.Pkg().Path()) {
		// mapped interfaces listed explicitly (io/fs.File.Read)
		if sig, ok := f.Type().(*types.Signature); ok && sig.Recv() != nil {
			if named, ok := derefType(sig.Recv().Type()).(*types.Named); ok {
				return stdMutCalls[f.Pkg().Path()+"."+named.Obj().Name()+"."+f.Name()]
			}
		}
		return false
	}
	if sig, ok := f.Type().(*types.Signature); ok && sig.Recv() != nil {
		// methods key on their receiver type (interface or named)
		rt := derefType(sig.Recv().Type())
		if named, ok := rt.(*types.Named); ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == f.Pkg().Path() {
			return stdMutCalls[named.Obj().Pkg().Path()+"."+named.Obj().Name()+"."+f.Name()]
		}
	}
	return stdMutCalls[f.Pkg().Path()+"."+f.Name()]
}

// addressable reports whether e can be passed to a V mut parameter as is.
func (t *pkgT) addressable(e ast.Expr) bool {
	switch x := e.(type) {
	case *ast.Ident:
		_, isVar := t.info.Uses[x].(*types.Var)
		return isVar
	case *ast.SelectorExpr:
		if _, isPkg := t.info.Uses[identOf(x.X)].(*types.PkgName); isPkg {
			return true
		}
		return t.addressable(ast.Unparen(x.X)) || t.isPtrExpr(x.X)
	case *ast.IndexExpr:
		if _, isMap := t.typeOf(ast.Unparen(x.X)).Underlying().(*types.Map); isMap {
			return false // Go: a map index is never addressable; go2v reads maps through PMap.get, a call result
		}
		return t.addressable(ast.Unparen(x.X)) || t.isPtrExpr(x.X)
	case *ast.StarExpr:
		return true
	}
	return false
}

// isPtrExpr reports whether e has pointer type that is not a call result
// (fields reached through it are addressable in V).
func (t *pkgT) isPtrExpr(e ast.Expr) bool {
	if _, isCall := ast.Unparen(e).(*ast.CallExpr); isCall {
		return false
	}
	_, ok := t.typeOf(e).(*types.Pointer)
	return ok
}

func identOf(e ast.Expr) *ast.Ident {
	id, _ := e.(*ast.Ident)
	return id
}

// hasTypeParam reports whether tt mentions a type parameter.
func hasTypeParam(tt types.Type) bool {
	return len(typeParamNames(tt)) > 0
}

// typeParamNames lists the V names of type parameters in tt.
func typeParamNames(tt types.Type) []string {
	var out []string
	seen := map[string]bool{}
	var walk func(types.Type)
	walk = func(tt types.Type) {
		switch x := tt.(type) {
		case *types.TypeParam:
			if n := tpName(x); !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		case *types.Slice:
			walk(x.Elem())
		case *types.Pointer:
			walk(x.Elem())
		case *types.Array:
			walk(x.Elem())
		case *types.Map:
			walk(x.Key())
			walk(x.Elem())
		case *types.Chan:
			walk(x.Elem())
		case *types.Signature:
			for _, tu := range []*types.Tuple{x.Params(), x.Results()} {
				for i := 0; i < tu.Len(); i++ {
					walk(tu.At(i).Type())
				}
			}
		case *types.Named:
			if ta := x.TypeArgs(); ta != nil {
				for i := 0; i < ta.Len(); i++ {
					walk(ta.At(i))
				}
			}
		}
	}
	walk(tt)
	return out
}

// namedSlice converts an append result back to the call's named slice type.
func (t *pkgT) namedSlice(c *ast.CallExpr, v string) string {
	if named, ok := t.typeOf(c).(*types.Named); ok {
		return t.vType(named) + "(" + v + ")"
	}
	return v
}

// isSliceConstraint reports whether tp is constrained to ~[]E.
func isSliceConstraint(tp *types.TypeParam) bool {
	it, ok := tp.Constraint().Underlying().(*types.Interface)
	if !ok {
		return false
	}
	for i := 0; i < it.NumEmbeddeds(); i++ {
		u, ok := it.EmbeddedType(i).(*types.Union)
		if !ok {
			continue
		}
		for j := 0; j < u.Len(); j++ {
			if _, isSl := u.Term(j).Type().Underlying().(*types.Slice); isSl {
				return true
			}
		}
	}
	return false
}

// mayPassLen reports whether the high bound of slice expression x might
// exceed len(x.X) (Go allows up to cap): x.X is a slice, and the bound is
// neither a constant, len(x.X), nor something minus a non-negative amount
// of len(x.X).
func (t *pkgT) mayPassLen(x *ast.SliceExpr) bool {
	st := t.typeOf(x.X)
	if st == nil {
		return false
	}
	if _, isSl := st.Underlying().(*types.Slice); !isSl {
		return false
	}
	hi := ast.Unparen(x.High)
	if cl, ok := hi.(*ast.CallExpr); ok {
		if t.isLenOf(cl, x.X) {
			return false
		}
		if id, ok := ast.Unparen(cl.Fun).(*ast.Ident); ok && id.Name == "cap" {
			return true
		}
	}
	// only the explicit cap idiom and bounds named n/cap-ish are rewritten;
	// most code slices within len
	switch h := hi.(type) {
	case *ast.Ident:
		return h.Name == "n" || strings.Contains(strings.ToLower(h.Name), "cap")
	}
	return false
}

func isConstZero(tv types.TypeAndValue) bool {
	return tv.Value != nil && tv.Value.ExactString() == "0"
}

// explicitInst renders an explicitly instantiated generic function f[A, B]
// with its type arguments: V cannot always infer them (NewCache[K, V](n)
// mentions no type parameter in its arguments).
func (t *pkgT) explicitInst(fun ast.Expr) string {
	base := t.expr(fun)
	var id *ast.Ident
	switch f := ast.Unparen(fun).(type) {
	case *ast.Ident:
		id = f
	case *ast.SelectorExpr:
		id = f.Sel
	}
	if id == nil {
		return base
	}
	inst, ok := t.info.Instances[id]
	if !ok || inst.TypeArgs.Len() == 0 {
		return base
	}
	var args []string
	for i := 0; i < inst.TypeArgs.Len(); i++ {
		args = append(args, t.elemType(inst.TypeArgs.At(i)))
	}
	return base + "[" + strings.Join(args, ", ") + "]"
}

func selIdent(e ast.Expr) *ast.Ident {
	switch x := e.(type) {
	case *ast.Ident:
		return x
	case *ast.SelectorExpr:
		return x.Sel
	}
	return nil
}

// derefParen parenthesizes a leading `*p` so a selector applies to the
// pointee (`(*p).len`, not `*(p.len)`).
func derefParen(s string) string {
	if strings.HasPrefix(s, "*") {
		return "(" + s + ")"
	}
	return s
}

// bytesStringPun lowers the zero-copy idioms *(*string)(unsafe.Pointer(&b))
// and *(*[]byte)(unsafe.Pointer(&s)) to V's copying conversions: V strings
// and arrays have different headers, so reinterpreting memory would break.
func (t *pkgT) bytesStringPun(x *ast.StarExpr) (string, bool) {
	if t.lvalue {
		return "", false
	}
	c, ok := ast.Unparen(x.X).(*ast.CallExpr)
	if !ok || len(c.Args) != 1 {
		return "", false
	}
	if tv, ok := t.info.Types[c.Fun]; !ok || !tv.IsType() {
		return "", false
	}
	pt, ok := t.typeOf(c).(*types.Pointer)
	if !ok {
		return "", false
	}
	inner, ok := ast.Unparen(c.Args[0]).(*ast.CallExpr)
	if !ok || len(inner.Args) != 1 {
		return "", false
	}
	if b, ok := t.typeOf(inner).Underlying().(*types.Basic); !ok || b.Kind() != types.UnsafePointer {
		return "", false
	}
	var src types.Type
	var srcV func() string
	if u, ok := ast.Unparen(inner.Args[0]).(*ast.UnaryExpr); ok && u.Op == token.AND {
		src = t.typeOf(u.X).Underlying()
		srcV = func() string { return t.expr(u.X) }
	} else if p, ok := t.typeOf(inner.Args[0]).Underlying().(*types.Pointer); ok {
		src = p.Elem().Underlying()
		arg := inner.Args[0]
		srcV = func() string { return "(*" + t.expr(arg) + ")" }
	} else {
		return "", false
	}
	isBytes := func(ty types.Type) bool {
		if sl, ok := ty.Underlying().(*types.Slice); ok {
			if eb, ok := sl.Elem().Underlying().(*types.Basic); ok && eb.Kind() == types.Byte {
				return true
			}
		}
		return false
	}
	isStr := func(ty types.Type) bool {
		b, ok := ty.Underlying().(*types.Basic)
		return ok && b.Info()&types.IsString != 0
	}
	if sl, ok := pt.Elem().Underlying().(*types.Slice); ok {
		if st, ok := src.(*types.Struct); ok && st.NumFields() >= 3 {
			// a hand-built slice header: rebuild the V array over its data
			t.imports["go2v"] = true
			tmp := t.tmp("sh")
			t.pre = append(t.pre, tmp+" := "+srcV())
			f := func(i int) string { return tmp + "." + t.objName(st.Field(i)) }
			return "go2v.slice_from_raw[" + t.vType(sl.Elem()) + "](voidptr(" + f(0) + "), int(" + f(1) + "), int(" + f(2) + "))", true
		}
	}
	switch {
	case isStr(pt.Elem()) && isBytes(src):
		return srcV() + ".bytestr()", true
	case isBytes(pt.Elem()) && isStr(src):
		a := srcV()
		if !isIdentLike(a) {
			a = "(" + a + ")"
		}
		return a + ".bytes()", true
	}
	return "", false
}

// embedShadowed lists the V names of st's own fields that shadow a field
// of one of its (value-)embedded structs.
func (t *pkgT) embedShadowed(st *types.Struct) map[string]bool {
	inner := map[string]bool{}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !f.Embedded() || isRefEmbed(f.Type()) {
			continue
		}
		if es, ok := f.Type().Underlying().(*types.Struct); ok {
			for j := 0; j < es.NumFields(); j++ {
				inner[t.objName(es.Field(j))] = true
			}
		}
	}
	if len(inner) == 0 {
		return nil
	}
	out := map[string]bool{}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if !f.Embedded() && inner[t.objName(f)] {
			out[t.objName(f)] = true
		}
	}
	return out
}

// fsInfoValue converts a concrete implementer of io/fs.FileInfo or
// io/fs.DirEntry (both V structs, see types.go) into that struct by
// calling its methods.
func (t *pkgT) fsInfoValue(e ast.Expr, target types.Type) (string, bool) {
	nt, ok := types.Unalias(target).(*types.Named)
	if !ok || nt.Obj().Pkg() == nil || nt.Obj().Pkg().Path() != "io/fs" {
		return "", false
	}
	kind := nt.Obj().Name()
	if kind != "FileInfo" && kind != "DirEntry" {
		return "", false
	}
	st := t.typeOf(e)
	if st == nil || types.IsInterface(st) {
		return "", false
	}
	tmp := t.tmp("fi")
	t.pre = append(t.pre, tmp+" := "+t.expr(e))
	mt := ""
	if kind == "FileInfo" {
		mt = t.tmp("mt")
	}
	pre, v := t.fsInfoBuild(tmp, st, kind, mt)
	t.pre = append(t.pre, pre...)
	return v, true
}

// fsInfoBuild renders the go2v.FileInfo/DirEntry struct for value v of
// concrete type st (statements to run first, then the struct literal).
func (t *pkgT) fsInfoBuild(v string, st types.Type, kind, mt string) ([]string, string) {
	meth := func(name string) string {
		obj, _, _ := types.LookupFieldOrMethod(st, true, nil, name)
		if f, ok := obj.(*types.Func); ok {
			return t.objName(f)
		}
		return snake(name)
	}
	t.imports["go2v"] = true
	if kind == "DirEntry" {
		return nil, "go2v.DirEntry{name: " + v + "." + meth("Name") + "(), mode: u32(" + v + "." + meth("Type") + "())}"
	}
	return []string{mt + " := " + v + "." + meth("ModTime") + "()"}, "go2v.FileInfo{name: " + v + "." + meth("Name") + "(), size: i64(" + v + "." + meth("Size") + "()), mode: u32(" + v + "." + meth("Mode") + "()), mtime_sec: " + mt + ".unix(), mtime_nsec: i64(" + mt + ".nanosecond())}"
}

// duckTypeArgs lists (", A, B") the concrete argument types passed to duck
// parameters of the called generic function (see isDuckParam).
func (t *pkgT) duckTypeArgs(fun ast.Expr, c *ast.CallExpr) string {
	switch x := ast.Unparen(fun).(type) {
	case *ast.IndexExpr:
		fun = x.X
	case *ast.IndexListExpr:
		fun = x.X
	}
	id := selIdent(ast.Unparen(fun))
	if id == nil {
		return ""
	}
	fo, ok := t.info.Uses[id].(*types.Func)
	if !ok {
		return ""
	}
	osig := fo.Origin().Type().(*types.Signature)
	if osig.TypeParams().Len() == 0 || osig.Variadic() {
		return ""
	}
	var out string
	for i := 0; i < osig.Params().Len() && i < len(c.Args); i++ {
		if isDuckParam(osig.Params().At(i)) {
			out += ", " + t.vType(t.typeOf(c.Args[i]))
		}
	}
	return out
}

func (t *pkgT) errBoxWrap(f *types.Var, v string) string {
	if t.prog.errBoxField(f) {
		return "go2v.ErrBox{e: " + v + "}"
	}
	return v
}

func isUnsafePtr(tt types.Type) bool {
	b, ok := tt.Underlying().(*types.Basic)
	return ok && b.Kind() == types.UnsafePointer
}

// fnValueClosure wraps callee (a V expression naming a function) in a
// closure of signature sig, capturing caps (V capture list, may be empty).
func (t *pkgT) fnValueClosure(callee string, sig *types.Signature, caps string, fobj *types.Func) string {
	var ps, as, pre []string
	var fsig *types.Signature
	var owner *pkgT
	if fobj != nil {
		fsig, _ = fobj.Origin().Type().(*types.Signature)
		owner = t.prog.pkgTOf(fobj.Pkg())
	}
	for i := 0; i < sig.Params().Len(); i++ {
		pt := sig.Params().At(i).Type()
		if sig.Variadic() && i == sig.Params().Len()-1 {
			ps = append(ps, fmt.Sprintf("a%d_ ...%s", i, t.vType(pt.(*types.Slice).Elem())))
			as = append(as, fmt.Sprintf("...a%d_", i))
			continue
		}
		ps = append(ps, fmt.Sprintf("a%d_ %s", i, t.paramVType(pt)))
		a := fmt.Sprintf("a%d_", i)
		if owner != nil && fsig != nil && i < fsig.Params().Len() {
			// the V function takes a `mut` param the fn type lacks
			if pv := fsig.Params().At(i); owner.shimMutParm[pv] || (owner.mutParam[pv] && !owner.copyParm[pv]) {
				pre = append(pre, "mut m"+a+" := "+a)
				a = "mut m" + a
			}
		}
		as = append(as, a)
	}
	call := callee + "(" + strings.Join(as, ", ") + ")"
	res := t.resultString(sig)
	body := "return " + call
	switch r := strings.TrimSpace(res); {
	case r == "":
		body = call
	case r == "!":
		body = call + "!"
	case strings.HasPrefix(r, "!"):
		body = "return " + call + "!"
	}
	// inside a generic function, a closure mentioning its type parameters
	// must list them: fn [caps] [T] (...)
	tpn := typeParamNames(sig)
	for _, l := range typeArgLetters(callee) {
		tpn = append(tpn, l)
	}
	gen := ""
	if tps := t.enclosingTPs(dedupe(tpn)); len(tps) > 0 {
		sort.Strings(tps)
		gen = "[" + strings.Join(tps, ", ") + "] "
		if caps == "" {
			gc := t.tmp("gc")
			t.pre = append(t.pre, gc+" := 0")
			caps = "[" + gc + "]"
		}
	}
	if caps != "" {
		caps += " "
	}
	if len(pre) > 0 {
		body = strings.Join(pre, "\n") + "\n" + body
	}
	return "fn " + caps + gen + "(" + strings.Join(ps, ", ") + ")" + res + " { " + body + " }"
}

// funcOfExpr is the function a call target expression names (f, pkg.F).
func (t *pkgT) funcOfExpr(e ast.Expr) *types.Func {
	switch x := e.(type) {
	case *ast.Ident:
		f, _ := t.info.Uses[x].(*types.Func)
		return f
	case *ast.SelectorExpr:
		f, _ := t.info.Uses[x.Sel].(*types.Func)
		return f
	}
	return nil
}

// typeArgLetters returns the single-letter type arguments of a rendered
// generic call target (f[T], f[T, U]).
func typeArgLetters(callee string) []string {
	i := strings.LastIndexByte(callee, '[')
	if i < 0 || !strings.HasSuffix(callee, "]") {
		return nil
	}
	var out []string
	for _, a := range strings.Split(callee[i+1:len(callee)-1], ",") {
		a = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(a), "&"))
		if len(a) == 1 && a[0] >= 'A' && a[0] <= 'Z' {
			out = append(out, a)
		}
	}
	return out
}

func dedupe(xs []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, x := range xs {
		if !seen[x] {
			seen[x] = true
			out = append(out, x)
		}
	}
	return out
}

// hoistGenericClosure moves a generic closure's body into a generic
// top-level function and returns a closure that only forwards to it: V
// renders types inside a generic closure (interface casts, multi-return
// structs, struct literals) with its first instance's type arguments,
// while generic function calls are instantiated per instance.
func (t *pkgT) hoistGenericClosure(caps []string, objs []types.Object, tps []string, params, res, body string) string {
	if len(t.duckLetters) > 0 || len(caps) < len(objs) || len(caps) > len(objs)+1 {
		return "" // (one extra: the dummy capture of capture-less closures)
	}
	var hps, args []string
	for i, c := range caps[:len(objs)] {
		if t.boxed[objs[i]] {
			return ""
		}
		// a mut capture goes in as a mut param: the closure's own copy
		// still holds the state between calls. Not for pointers: V passes
		// `*s` for a `mut s &T` param's mut-method receiver
		if _, isPtr := objs[i].Type().Underlying().(*types.Pointer); isPtr && strings.HasPrefix(c, "mut ") {
			return ""
		}
		hps = append(hps, c+" "+t.vType(objs[i].Type()))
		args = append(args, c)
	}
	if strings.TrimSpace(params) != "" {
		depth := 0
		start := 0
		var ps []string
		for i := 0; i < len(params); i++ {
			switch params[i] {
			case '(', '[', '{':
				depth++
			case ')', ']', '}':
				depth--
			case ',':
				if depth == 0 {
					ps = append(ps, params[start:i])
					start = i + 1
				}
			}
		}
		ps = append(ps, params[start:])
		for _, p := range ps {
			p = strings.TrimSpace(p)
			mutKw := ""
			if strings.HasPrefix(p, "mut ") {
				mutKw = "mut "
				p = p[4:]
			}
			sp := strings.IndexByte(p, ' ')
			if sp < 0 {
				return ""
			}
			nm, ty := p[:sp], strings.TrimSpace(p[sp+1:])
			if nm == "_" {
				return ""
			}
			if strings.HasPrefix(ty, "...") {
				args = append(args, "..."+nm)
			} else {
				args = append(args, mutKw+nm)
			}
		}
		hps = append(hps, params)
	}
	// V registers a generic struct instance created inside a hoisted fn
	// that only a generic closure calls for its first instance only:
	// instantiate the Cells here, in the enclosing generic fn
	seen := map[string]bool{}
	for rest := body; ; {
		i := strings.Index(rest, "go2v.new_cell[")
		if i < 0 {
			break
		}
		rest = rest[i+len("go2v.new_cell["):]
		depth, j := 1, 0
		for ; j < len(rest) && depth > 0; j++ {
			switch rest[j] {
			case '[':
				depth++
			case ']':
				depth--
			}
		}
		if ta := rest[:j-1]; depth == 0 && !seen[ta] {
			seen[ta] = true
			t.pre = append(t.pre, "_ = go2v.new_cell["+ta+"](go2v.raw_zero["+ta+"]())")
		}
	}
	// the hoisted fn lands in go2v_helpers.v, which imports every module
	// of the package: a param named like one of them is rejected there
	for i, hp := range hps {
		f := strings.Fields(strings.TrimPrefix(hp, "mut "))
		if len(f) == 0 {
			continue
		}
		nm := strings.TrimPrefix(f[0], "...")
		if t.isModName(nm) {
			hps[i] = strings.Replace(hp, nm, nm+"_imp", 1)
			body = renameIdent(body, nm, nm+"_imp")
		}
	}
	t.gcloN++
	name := fmt.Sprintf("go2v_gclo_%d", t.gcloN)
	gen := "[" + strings.Join(tps, ", ") + "]"
	t.hoisted = append(t.hoisted, "fn "+name+gen+"("+strings.Join(hps, ", ")+")"+res+" {\n"+body+"}\n")
	call := name + gen + "(" + strings.Join(args, ", ") + ")"
	r := strings.TrimSpace(res)
	switch {
	case r == "":
	case r == "!" || r == "?":
		call += r
	case strings.HasPrefix(r, "!") || strings.HasPrefix(r, "?"):
		call = "return " + call + r[:1]
	default:
		call = "return " + call
	}
	ind := strings.Repeat("\t", t.ind)
	return "fn " + capList(caps) + gen + " (" + params + ")" + res + " {\n" + ind + "\t" + call + "\n" + ind + "}"
}

// ptrMethodOnLocal: a pointer-receiver method value on a struct variable
// (Go takes its address implicitly).
func (t *pkgT) ptrMethodOnLocal(sel *types.Selection, x ast.Expr) bool {
	id, ok := ast.Unparen(x).(*ast.Ident)
	if !ok {
		return false
	}
	v, ok := t.info.Uses[id].(*types.Var)
	if !ok || v.Parent() == nil || v.Parent() == v.Pkg().Scope() {
		return false // (not package vars: V globals)
	}
	if _, isPtr := v.Type().Underlying().(*types.Pointer); isPtr {
		return false
	}
	if _, isSt := v.Type().Underlying().(*types.Struct); !isSt {
		return false
	}
	m, ok := sel.Obj().(*types.Func)
	if !ok {
		return false
	}
	_, ptrRecv := m.Type().(*types.Signature).Recv().Type().(*types.Pointer)
	return ptrRecv
}

// isModName reports whether nm is the import name of a module that a
// helpers file of this program may import (see importsIn).
func (t *pkgT) isModName(nm string) bool {
	switch nm {
	case "strings", "strconv", "math", "os", "go2v":
		return true
	}
	for _, pk := range t.prog.Pkgs {
		if m := pk.VMod; m[strings.LastIndexByte(m, '.')+1:] == nm {
			return true
		}
	}
	return false
}

// isStringOrBytes reports a (non-generic) string or []byte type.
func isStringOrBytes(tt types.Type) bool {
	if _, tp := tt.(*types.TypeParam); tp {
		return false
	}
	switch u := tt.Underlying().(type) {
	case *types.Basic:
		return u.Info()&types.IsString != 0
	case *types.Slice:
		b, ok := u.Elem().Underlying().(*types.Basic)
		return ok && b.Kind() == types.Byte
	}
	return false
}

// nilChan renders Go's nil channel of type tt (see go2v.nil_chan_slot).
func (t *pkgT) nilChan(tt types.Type) string {
	t.imports["go2v"] = true
	vt := t.vType(tt)
	// a local wrapper struct: V parses neither Cell[chan &T] nor casts to
	// chan types
	name := "Go2vNilChan_" + mangle(vt)
	if _, ok := t.helpers[name]; !ok {
		t.addHelper(name, "struct "+name+" {\n\tc "+vt+"\n}\n")
	}
	return "unsafe { (&" + name + "(go2v.nil_chan_slot())).c }"
}

// shadowedPromoted reports whether a shallower method of the receiver has
// the same V name as the promoted method sel selects.
func (t *pkgT) shadowedPromoted(sel *types.Selection) bool {
	base := derefType(sel.Recv())
	if types.IsInterface(base) {
		return false
	}
	name := t.objName(sel.Obj())
	ms := types.NewMethodSet(types.NewPointer(base))
	for i := 0; i < ms.Len(); i++ {
		m := ms.At(i)
		if m.Obj() != sel.Obj() && len(m.Index()) < len(sel.Index()) && t.objName(m.Obj()) == name {
			return true
		}
	}
	// another embedded field also provides it (deeper, so Go picks this
	// one; V reports the call as ambiguous)
	if st, ok := base.Underlying().(*types.Struct); ok && len(sel.Index()) > 1 {
		for i := 0; i < st.NumFields(); i++ {
			f := st.Field(i)
			if !f.Embedded() || i == sel.Index()[0] {
				continue
			}
			fms := types.NewMethodSet(types.NewPointer(derefType(f.Type())))
			for j := 0; j < fms.Len(); j++ {
				if t.objName(fms.At(j).Obj()) == name {
					return true
				}
			}
		}
	}
	return false
}

// enclosingTPs keeps the type parameter names that the enclosing function
// (or its receiver) declares: a closure in a non-generic function that
// calls generic code (F[T] instantiated) mentions the callee's T in
// recorded types but is not generic itself.
func (t *pkgT) enclosingTPs(names []string) []string {
	if len(names) == 0 {
		return names
	}
	f := t.fn
	for f != nil && f.parent != nil {
		f = f.parent
	}
	allowed := map[string]bool{}
	if f != nil && f.sig != nil {
		for i := 0; i < f.sig.TypeParams().Len(); i++ {
			allowed[tpName(f.sig.TypeParams().At(i))] = true
		}
		for i := 0; i < f.sig.RecvTypeParams().Len(); i++ {
			allowed[tpName(f.sig.RecvTypeParams().At(i))] = true
		}
	}
	for _, l := range t.duckLetters {
		allowed[l] = true
	}
	var out []string
	for _, n := range names {
		if allowed[n] {
			out = append(out, n)
		}
	}
	return out
}

// boolMapLitIndex renders map[bool]T{true: a, false: b}[c] as an if
// expression (V maps have no bool keys).
func (t *pkgT) boolMapLitIndex(x *ast.IndexExpr) (string, bool) {
	cl, ok := ast.Unparen(x.X).(*ast.CompositeLit)
	if !ok {
		return "", false
	}
	m, ok := t.typeOf(cl).Underlying().(*types.Map)
	if !ok {
		return "", false
	}
	if b, ok := m.Key().Underlying().(*types.Basic); !ok || b.Kind() != types.Bool {
		return "", false
	}
	valT, valF := t.zeroValue(m.Elem()), t.zeroValue(m.Elem())
	for _, e := range cl.Elts {
		kv, ok := e.(*ast.KeyValueExpr)
		if !ok {
			return "", false
		}
		tv := t.info.Types[kv.Key]
		if tv.Value == nil {
			return "", false
		}
		if constant.BoolVal(tv.Value) {
			valT = t.valueExpr(kv.Value, m.Elem(), false)
		} else {
			valF = t.valueExpr(kv.Value, m.Elem(), false)
		}
	}
	return "(if " + t.cond(x.Index) + " { " + valT + " } else { " + valF + " })", true
}

// isVariadicParam: e names the enclosing function's variadic parameter
// (already spelled out by variadicElemV).
func (t *pkgT) isVariadicParam(e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok || t.fn == nil || t.fn.sig == nil || !t.fn.sig.Variadic() {
		return false
	}
	ps := t.fn.sig.Params()
	return t.info.Uses[id] == ps.At(ps.Len()-1)
}

// isMethodCall: c calls a method (concrete or interface).
func isMethodCall(info *types.Info, c *ast.CallExpr) bool {
	f := calleeFunc(info, c)
	return f != nil && f.Type().(*types.Signature).Recv() != nil
}

func isLoweredArr(t *pkgT, n *types.Named) bool {
	a, ok := n.Underlying().(*types.Array)
	return ok && t.loweredArray(a)
}

func (t *pkgT) panicUnreachable() {
	t.p("panic('go2v: unreachable')")
}

// balanceChain rebuilds a long left-deep chain of one logical operator
// (a || b || c ...) as a balanced tree: V's checker stops at 40 nested
// expression levels.
func (t *pkgT) balanceChain(x *ast.BinaryExpr) (ast.Expr, bool) {
	if x.Op != token.LOR && x.Op != token.LAND {
		return nil, false
	}
	var ops []ast.Expr
	var walk func(e ast.Expr)
	walk = func(e ast.Expr) {
		if b, ok := e.(*ast.BinaryExpr); ok && b.Op == x.Op {
			walk(b.X)
			walk(b.Y)
			return
		}
		ops = append(ops, e)
	}
	walk(x)
	if len(ops) <= 16 {
		return nil, false
	}
	tv := t.info.Types[x]
	var build func(xs []ast.Expr) ast.Expr
	build = func(xs []ast.Expr) ast.Expr {
		if len(xs) == 1 {
			return xs[0]
		}
		m := len(xs) / 2
		be := &ast.BinaryExpr{X: build(xs[:m]), Op: x.Op, OpPos: x.OpPos, Y: build(xs[m:])}
		pe := &ast.ParenExpr{X: be}
		t.info.Types[be] = tv
		t.info.Types[pe] = tv
		return pe
	}
	l, r := build(ops[:len(ops)/2]), build(ops[len(ops)/2:])
	nb := &ast.BinaryExpr{X: l, Op: x.Op, OpPos: x.OpPos, Y: r}
	t.info.Types[nb] = tv
	return nb, true
}

// shimPkgVar reports a package variable of a shim package (io.Discard):
// the shims declare them as V constants, which cannot be passed as mut.
func (t *pkgT) shimPkgVar(e ast.Expr) bool {
	se, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	v, ok := t.info.Uses[se.Sel].(*types.Var)
	if !ok || v.Pkg() == nil || v.Pkg() == t.pkg || v.Parent() != v.Pkg().Scope() {
		return false
	}
	pk := t.prog.byPath[v.Pkg().Path()]
	return pk != nil && pk.Mode != modeTranslate
}

// fieldBase strips value field selections (a.b.c -> a), stopping at a
// pointer hop (the pointee is on the heap anyway).
func fieldBase(e ast.Expr) ast.Expr {
	e = ast.Unparen(e)
	for {
		se, ok := e.(*ast.SelectorExpr)
		if !ok {
			return e
		}
		e = ast.Unparen(se.X)
	}
}

// promotedFromShim: a method promoted from an embedded shim struct
// (sync.Mutex.Lock): V may find it at several depths (ambiguous method)
// where Go picks the shallowest, so the call names the embedding path.
func (t *pkgT) promotedFromShim(sel *types.Selection) bool {
	m, ok := sel.Obj().(*types.Func)
	if !ok || m.Pkg() == nil || t.isTranslated(m.Pkg().Path()) {
		return false
	}
	rn, ok := derefType(m.Type().(*types.Signature).Recv().Type()).(*types.Named)
	if !ok || types.IsInterface(rn) {
		return false
	}
	if bn, ok := derefType(sel.Recv()).(*types.Named); ok && bn.Obj().Pkg() != nil && !t.isTranslated(bn.Obj().Pkg().Path()) {
		return false // a shim type (net.UDPConn) flattens its own embeds
	}
	_, isStruct := rn.Underlying().(*types.Struct)
	return isStruct
}

// cellAddrRe matches `&x.v`, the address of a boxed local's value.
var cellAddrRe = regexp.MustCompile(`^&(\w+)\.v$`)

// tpFieldOperand: a struct field typed by a type parameter whose type set
// is strings and byte slices (`data T` with T ~string|~[]byte). V types
// such a field by the first instance inside the generic struct's methods,
// so Iterator[[]u8] indexed it with string_at: go through generic fns.
func (t *pkgT) tpFieldOperand(x ast.Expr) (*types.TypeParam, bool) {
	se, ok := ast.Unparen(x).(*ast.SelectorExpr)
	if !ok {
		return nil, false
	}
	if sel := t.info.Selections[se]; sel == nil || sel.Kind() != types.FieldVal {
		return nil, false
	}
	tp, ok := t.typeOf(x).(*types.TypeParam)
	if !ok {
		return nil, false
	}
	it, ok := tp.Constraint().Underlying().(*types.Interface)
	if !ok {
		return nil, false
	}
	str, bs := false, false
	for i := 0; i < it.NumEmbeddeds(); i++ {
		u, ok := it.EmbeddedType(i).(*types.Union)
		if !ok {
			continue
		}
		for j := 0; j < u.Len(); j++ {
			switch tu := u.Term(j).Type().Underlying().(type) {
			case *types.Basic:
				str = str || tu.Info()&types.IsString != 0
			case *types.Slice:
				if b, ok := tu.Elem().Underlying().(*types.Basic); ok && b.Kind() == types.Byte {
					bs = true
				}
			}
		}
	}
	return tp, str && bs
}

// orVal parenthesizes an `unsafe { ... }` or-block value: V 0.5.3 drops
// the value of a bare unsafe block that ends a map read's or block.
func orVal(s string) string {
	if strings.HasPrefix(s, "unsafe {") {
		return "(" + s + ")"
	}
	return s
}
