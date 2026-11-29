package transpiler

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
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
	if id, ok := e.(*ast.Ident); ok && id.Name == "nil" {
		if _, isNil := t.info.Uses[id].(*types.Nil); isNil {
			return t.nilFor(target)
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
					}
					return t.vType(target) + "(" + lit + ")"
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
		}
		if vt := t.vType(target); !strings.HasPrefix(s, vt+"(") {
			return vt + "(" + s + ")"
		}
	}
	if isErrorType(target) {
		if st := t.typeOf(e); st != nil && !types.IsInterface(st) {
			if _, ok := t.errBoxOf(st); ok {
				return t.toError(s, st)
			}
		}
	}
	if alias {
		switch target.Underlying().(type) {
		case *types.Slice, *types.Map:
			switch e.(type) {
			case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr, *ast.SliceExpr, *ast.StarExpr:
				return "unsafe { " + s + " }"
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
	if pm, ok := isPMap(target); ok {
		return t.pmapNew(pm)
	}
	switch target.Underlying().(type) {
	case *types.Slice, *types.Map:
		return t.vType(target) + "{}"
	case *types.Pointer:
		return "unsafe { nil }"
	case *types.Interface:
		if z := t.nilIfaceValue(target); z != "" {
			return z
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
		return t.ident(x)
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
		return t.selector(x)
	case *ast.StarExpr:
		if t.derefdIdent(x.X) {
			return t.expr(x.X)
		}
		return "*" + t.expr(x.X)
	case *ast.UnaryExpr:
		return t.unary(x)
	case *ast.BinaryExpr:
		return t.binary(x)
	case *ast.CallExpr:
		return t.call(x)
	case *ast.IndexExpr:
		if tv := t.info.Types[x.X]; tv.Type != nil {
			if _, isSig := tv.Type.(*types.Signature); isSig {
				// generic instantiation f[T]
				return t.expr(x.X)
			}
		}
		if tv := t.info.Types[x]; tv.Value != nil {
			return t.constLit(tv.Value, tv.Type)
		}
		xt := t.typeOf(x.X)
		lv := t.lvalue
		t.lvalue = false
		idx := t.expr(x.Index)
		if xt != nil {
			if pm, ok := isPMap(xt); ok {
				t.lvalue = lv
				return t.pmapIndex(x, pm)
			}
			if mt, ok := xt.Underlying().(*types.Map); ok {
				idx = t.valueExpr(x.Index, mt.Key(), false)
				if z := t.nilIfaceValue(mt.Elem()); z != "" && !lv {
					// a missing key yields Go's nil, not V's zero interface
					return "(" + t.expr(x.X) + "[" + idx + "] or { " + z + " })"
				}
			}
		}
		t.lvalue = lv
		return t.expr(x.X) + "[" + idx + "]"
	case *ast.IndexListExpr:
		return t.expr(x.X)
	case *ast.SliceExpr:
		lo, hi := "", ""
		if x.Low != nil {
			lo = t.expr(x.Low)
		}
		if x.High != nil {
			hi = t.expr(x.High)
		}
		base := t.expr(x.X)
		if st := t.typeOf(x.X); st != nil {
			if _, isArr := st.Underlying().(*types.Array); isArr {
				base = base + "[..]"
				return base + "[" + lo + ".." + hi + "]"
			}
		}
		return base + "[" + lo + ".." + hi + "]"
	case *ast.CompositeLit:
		return t.compositeLit(x)
	case *ast.FuncLit:
		return t.funcLit(x)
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
		if _, done := t.helpers[fn]; !done {
			t.addHelper(fn, "")
			t.helpers[fn] = "fn " + fn + "(x " + t.vType(st) + ") " + t.vType(ct) + " {\n\tif " + t.ifaceTest("x", st, ct) + " {\n\t\treturn " + t.ifaceExtract("x", st, ct) + "\n\t}\n\tpanic(" + vQuote("interface conversion: interface is not "+ct.String()) + ")\n}\n"
		}
		return fn + "(" + sv + ")"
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
		if o.Pkg() == t.pkg && o.Parent() == t.pkg.Scope() && isUntyped(o.Type()) && tv.Type != nil &&
			t.vType(tv.Type) == t.vType(types.Default(o.Type())) {
			if _, named := tv.Type.(*types.Named); !named {
				return t.objName(obj)
			}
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
			return mod + "." + t.objName(obj)
		}
	}
	return t.objName(obj)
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
			if t.isMapped(pn.Imported().Path()) {
				t.warn(x, "unmapped stdlib symbol %s", key)
			}
			mod := t.modRef(pn.Imported())
			return mod + "." + t.objName(obj)
		}
	}
	sel := t.info.Selections[x]
	if sel != nil && sel.Kind() == types.FieldVal {
		return t.expr(x.X) + "." + t.objName(sel.Obj())
	}
	if sel != nil && (sel.Kind() == types.MethodVal || sel.Kind() == types.MethodExpr) {
		recv := t.expr(x.X)
		if m, ok := sel.Obj().(*types.Func); ok && sel.Kind() == types.MethodVal {
			rx := ast.Unparen(x.X)
			if u, ok := rx.(*ast.UnaryExpr); ok && u.Op == token.AND {
				rx = ast.Unparen(u.X)
			}
			mutM := t.mutRecvMethods[m.Origin()] || t.stdMethodMut(m) || (types.IsInterface(sel.Recv()) && t.ifaceMethodMut(m))
			if _, isConv := t.info.Types[rx]; mutM && isConv && !t.addressable(rx) && !t.info.Types[rx].IsType() {
				tmp := t.tmp("recv")
				t.pre = append(t.pre, "mut "+tmp+" := "+recv)
				recv = tmp
			}
		}
		return recv + "." + t.objName(sel.Obj())
	}
	return t.expr(x.X) + "." + safeIdent(snake(x.Sel.Name))
}

func (t *pkgT) needImportsFor(v string) {
	for _, m := range []string{"os.", "strings.", "strconv.", "math.", "time.", "rand.", "json.", "sync.", "go2v."} {
		if strings.Contains(v, m) && !strings.Contains(v, "."+m) {
			t.imports[strings.TrimSuffix(m, ".")] = true
		}
	}
}

func (t *pkgT) unary(x *ast.UnaryExpr) string {
	switch x.Op {
	case token.AND:
		if cl, ok := x.X.(*ast.CompositeLit); ok {
			return "&" + t.compositeLit(cl)
		}
		if ix, ok := ast.Unparen(x.X).(*ast.IndexExpr); ok {
			if _, isSl := t.typeOf(ix.X).Underlying().(*types.Slice); isSl {
				return "unsafe { &" + t.expr(x.X) + " }"
			}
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
	if tv := t.info.Types[x]; tv.Value != nil {
		return t.constLit(tv.Value, tv.Type)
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
	l := t.operand(x.X, rt, x.Op)
	r := t.operand(x.Y, lt, x.Op)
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
		if tv := t.info.Types[x.Y]; tv.Value != nil {
			r = tv.Value.ExactString()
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
	if isErrorType(tt) {
		if eq {
			return s + " is none"
		}
		return s + " !is none"
	}
	op := "!="
	if eq {
		op = "=="
	}
	switch tt.Underlying().(type) {
	case *types.Slice, *types.Map:
		return s + ".len " + op + " 0"
	case *types.Interface:
		if n := t.nilIface(tt); n != "" {
			if eq {
				// not `x is N`: V would treat that as a smart cast of a mut x
				return "!(" + s + " !is " + n + ")"
			}
			return s + " !is " + n
		}
		t.warn(e, "nil comparison of interface value approximated")
		return "voidptr(&" + s + ") " + op + " unsafe { nil }"
	}
	return s + " " + op + " unsafe { nil }"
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
			// error used as a value: capture it via a closure
			caps := t.capturesOf(c)
			inner := t.rawExpr(c)
			return "(fn " + capList(caps) + "() IError {\n" + strings.Repeat("\t", t.ind+1) + inner + " or { return err }\n" + strings.Repeat("\t", t.ind+1) + "return IError(none)\n" + strings.Repeat("\t", t.ind) + "}())"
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
	return t.expr(fun) + "(" + t.args(c, sig) + ")"
}

func (t *pkgT) args(c *ast.CallExpr, sig *types.Signature) string {
	var out []string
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
			case i < n:
				pv = sig.Params().At(i)
				pt = pv.Type()
			}
		}
		s := t.valueExpr(a, pt, false)
		if i == 0 && t.shimMutCall(c) {
			s = "mut " + s
		} else if pv != nil && t.mutParam[pv] && !t.copyParm[pv] {
			if vt := t.vType(pt) + "("; types.IsInterface(pt) && strings.HasPrefix(s, vt) && strings.HasSuffix(s, ")") {
				s = s[len(vt) : len(s)-1] // V cannot pass a conversion as mut
			}
			inner := ast.Unparen(a)
			if u, ok := inner.(*ast.UnaryExpr); ok && u.Op == token.AND {
				s = t.expr(u.X)
				inner = ast.Unparen(u.X)
			}
			if !t.addressable(inner) {
				// V can only pass variables as mut
				tmp := t.tmp("marg")
				t.pre = append(t.pre, "mut "+tmp+" := "+s)
				s = tmp
			}
			s = "mut " + s
		}
		if c.Ellipsis.IsValid() && i == len(c.Args)-1 {
			s = "..." + s
		}
		out = append(out, s)
	}
	return strings.Join(out, ", ")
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
	if tb, ok := tu.(*types.Basic); ok && tb.Info()&types.IsString != 0 {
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
				return a
			}
		}
	}
	if ts, ok := tu.(*types.Slice); ok {
		if fb, ok := fu.(*types.Basic); ok && fb.Info()&types.IsString != 0 {
			if eb, ok := ts.Elem().Underlying().(*types.Basic); ok && eb.Kind() == types.Rune {
				return a + ".runes()"
			}
			return a + ".bytes()"
		}
	}
	if types.IsInterface(to) && !isErrorType(to) {
		return t.vType(to) + "(" + a + ")"
	}
	if isErrorType(to) {
		return "IError(" + a + ")"
	}
	if p, ok := to.(*types.Pointer); ok {
		return "&" + t.vType(p.Elem()) + "(" + a + ")"
	}
	if _, ok := tu.(*types.Signature); ok {
		return a
	}
	return t.vType(to) + "(" + a + ")"
}

func (t *pkgT) builtinCall(name string, c *ast.CallExpr) string {
	switch name {
	case "len":
		if _, ok := isPMap(t.typeOf(c.Args[0])); ok {
			return t.expr(c.Args[0]) + ".len()"
		}
		return t.expr(c.Args[0]) + ".len"
	case "cap":
		return t.expr(c.Args[0]) + ".cap"
	case "append":
		st := t.typeOf(c).Underlying().(*types.Slice)
		elem := t.vType(st.Elem())
		// b is a plain array: V mis-checks variadic interface parameters
		t.addHelper("append_"+elem, fmt.Sprintf("fn go2v_append_%s(a []%s, b []%s) []%s {\n\tmut r := unsafe { a }\n\tr << b\n\treturn r\n}\n", mangle(elem), elem, elem, elem))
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
			return fn + "(" + base + ", " + rest + ")"
		}
		var as []string
		for i, a := range c.Args[1:] {
			v := t.valueExpr(a, st.Elem(), false)
			if i == 0 {
				v = t.typedFirst(v, a, st.Elem())
			}
			as = append(as, v)
		}
		return fn + "(" + base + ", [" + strings.Join(as, ", ") + "])"
	case "make":
		ty := t.typeOf(c.Args[0])
		switch u := ty.Underlying().(type) {
		case *types.Slice:
			vt := t.vType(ty)
			if len(c.Args) == 1 {
				return vt + "{}"
			}
			base := vt
			if _, named := ty.(*types.Named); named {
				base = "[]" + t.vType(u.Elem()) // V miscompiles Named{len: n}
			}
			s := base + "{len: " + t.expr(c.Args[1])
			if len(c.Args) > 2 {
				s += ", cap: " + t.expr(c.Args[2])
			}
			if base != vt {
				return vt + "(" + s + "})"
			}
			return s + "}"
		case *types.Map:
			if pm, ok := isPMap(ty); ok {
				return t.pmapNew(pm)
			}
			return t.vType(ty) + "{}"
		case *types.Chan:
			if len(c.Args) > 1 {
				return "chan " + t.vType(u.Elem()) + "{cap: " + t.expr(c.Args[1]) + "}"
			}
			return "chan " + t.vType(u.Elem()) + "{}"
		}
	case "new":
		ty := t.typeOf(c.Args[0])
		switch ty.Underlying().(type) {
		case *types.Struct:
			return "&" + t.vType(ty) + "{}"
		case *types.Slice, *types.Map, *types.Array:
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
		t.addHelper("copy_"+elem, fmt.Sprintf("fn go2v_copy_%s(mut dst []%s, src []%s) int {\n\tn := if dst.len < src.len { dst.len } else { src.len }\n\tfor i in 0 .. n {\n\t\tdst[i] = src[i]\n\t}\n\treturn n\n}\n", mangle(elem), elem, elem))
		src := t.expr(c.Args[1])
		if b, ok := t.typeOf(c.Args[1]).Underlying().(*types.Basic); ok && b.Info()&types.IsString != 0 {
			src += ".bytes()"
		}
		return "go2v_copy_" + mangle(elem) + "(mut " + t.expr(c.Args[0]) + ", " + src + ")"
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
		t.addHelper(key, fmt.Sprintf("fn go2v_%s_%s(a %s, b ...%s) %s {\n\tmut m := a\n\tfor x in b {\n\t\tif x %s m {\n\t\t\tm = x\n\t\t}\n\t}\n\treturn m\n}\n", name, mangle(vt), vt, vt, vt, op))
		return fmt.Sprintf("go2v_%s_%s(%s)", name, mangle(vt), strings.Join(as, ", "))
	case "clear":
		at := t.typeOf(c.Args[0])
		if _, ok := at.Underlying().(*types.Map); ok { // V maps and PMap both have clear()
			return t.expr(c.Args[0]) + ".clear()"
		}
		x := t.expr(c.Args[0])
		if _, isSl := ast.Unparen(c.Args[0]).(*ast.SliceExpr); isSl {
			tmp := t.tmp("cl")
			t.pre = append(t.pre, "mut "+tmp+" := "+x)
			x = tmp
		}
		return "for i_ in 0 .. " + x + ".len { " + x + "[i_] = " + t.zeroValue(at.Underlying().(*types.Slice).Elem()) + " }"
	case "recover":
		t.warn(c, "recover() is not supported; returns nil")
		t.imports["go2v"] = true
		return "go2v.Any(go2v.Nil{})"
	case "close":
		return t.expr(c.Args[0]) + ".close()"
	}
	t.warn(c, "unsupported builtin %s", name)
	return "UNSUPPORTED_" + name
}

func mangle(s string) string {
	r := strings.NewReplacer("[]", "arr_", "&", "ref_", "[", "_", "]", "_", ".", "_", " ", "", "(", "_", ")", "_", ",", "_", "!", "res_", "?", "opt_")
	return snake(r.Replace(s))
}

// ---- literals ----

func (t *pkgT) compositeLit(cl *ast.CompositeLit) string {
	ty := t.info.Types[cl].Type
	if p, ok := ty.(*types.Pointer); ok {
		// &T elided inside slice literals
		return "&" + t.compositeOf(cl, p.Elem())
	}
	return t.compositeOf(cl, ty)
}

func (t *pkgT) compositeOf(cl *ast.CompositeLit, ty types.Type) string {
	s := t.compositeOf2(cl, ty)
	if _, named := ty.(*types.Named); named && strings.HasPrefix(s, "[") {
		switch ty.Underlying().(type) {
		case *types.Slice, *types.Array:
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
				parts = append(parts, t.objName(f)+": "+t.fieldValue(kv.Value, f.Type()))
				continue
			}
			f := u.Field(i)
			parts = append(parts, t.objName(f)+": "+t.fieldValue(el, f.Type()))
		}
		return t.vType(ty) + "{" + strings.Join(parts, ", ") + "}"
	case *types.Slice:
		if len(cl.Elts) == 0 {
			return t.vType(ty) + "{}"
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
			return t.vType(ty) + "{}"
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
		if pm, ok := isPMap(ty); ok {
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
				ks += t.vType(pm.Key()) + "(" + t.elemValue(kv.Key, pm.Key()) + ")"
				vs += t.elemValue(kv.Value, pm.Elem())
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
		s += "!"
	}
	return s
}

func (t *pkgT) fieldValue(e ast.Expr, ft types.Type) string {
	return t.elemValue(e, ft)
}

// elemValue renders an element of a composite literal, filling elided types.
func (t *pkgT) elemValue(e ast.Expr, et types.Type) string {
	if cl, ok := e.(*ast.CompositeLit); ok && cl.Type == nil {
		if p, ok := et.(*types.Pointer); ok {
			return "&" + t.compositeOf(cl, p.Elem())
		}
		return t.compositeOf(cl, et)
	}
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		if cl, ok := u.X.(*ast.CompositeLit); ok && cl.Type == nil {
			return "&" + t.compositeOf(cl, derefType(et))
		}
	}
	return t.valueExpr(e, et, false)
}

// typedFirst makes V infer the element type from the first element.
func (t *pkgT) typedFirst(v string, e ast.Expr, et types.Type) string {
	if types.IsInterface(et) {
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
	caps := t.capturesOf(fl)
	t.fn = &funcCtx{sig: sig, result: isResultSig(sig), parent: saved}
	t.out = newBuf()
	t.ind = savedInd + 1
	params, copies := t.paramList(sig, fl.Type.Params)
	for _, c := range copies {
		t.p("%s", c)
	}
	if sig.Results().Len() > 0 && sig.Results().At(0).Name() != "" {
		for i := 0; i < sig.Results().Len(); i++ {
			r := sig.Results().At(i)
			t.fn.named = append(t.fn.named, r)
			t.p("mut %s := %s", t.objName(r), t.zeroValue(r.Type()))
		}
	}
	t.emitDeferSetup(fl.Body)
	t.stmtList(fl.Body.List)
	if len(t.fn.named) > 0 && !terminates(fl.Body.List) {
		t.emitReturn(&ast.ReturnStmt{})
	}
	body := t.out.String()
	t.fn, t.out, t.ind = saved, savedOut, savedInd
	return "fn " + capList(caps) + "(" + params + ")" + t.resultString(sig) + " {\n" + body + strings.Repeat("\t", t.ind) + "}"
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
	if !ok || f.Pkg() == nil || !t.isShim(f.Pkg().Path()) {
		return false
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
		_, isPkg := t.info.Uses[identOf(x.X)].(*types.PkgName)
		return !isPkg || t.info.Uses[x.Sel] != nil
	case *ast.IndexExpr, *ast.StarExpr:
		return true
	}
	return false
}

func identOf(e ast.Expr) *ast.Ident {
	id, _ := e.(*ast.Ident)
	return id
}
