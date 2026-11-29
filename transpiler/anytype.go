package transpiler

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"strings"
)

// Type tests on interface values.
//
// V's `is` and `match` arms register the *value* type T even when Go means
// *T; once an interface has seen both T and &T, V emits C with duplicate
// union members. So go2v never uses them for Go type tests: it compares
// type indexes (x.type_idx() == typeof[T]().idx) and extracts with
// go2v.unref2 / go2v.unbox2, and type switches become if-chains. Nil
// sentinels are still tested with `is`, as they only ever exist as values.

func isEmptyIface(tt types.Type) bool {
	if tt == nil || isErrorType(tt) {
		return false
	}
	it, ok := tt.Underlying().(*types.Interface)
	return ok && it.Empty()
}

// implementerTypes lists translated named types implementing iface; ptr
// reports whether only the pointer type does.
func (t *pkgT) implementerTypes(iface *types.Interface) (ts []*types.Named, ptr []bool) {
	vis := t.visiblePkgs()
	for _, pk := range t.prog.Pkgs {
		if pk.Mode != modeTranslate || !vis[pk.Types] {
			continue
		}
		sc := pk.Types.Scope()
		for _, n := range sc.Names() {
			tn, ok := sc.Lookup(n).(*types.TypeName)
			if !ok || tn.IsAlias() || types.IsInterface(tn.Type()) || (!tn.Exported() && pk.Types != t.pkg) {
				continue
			}
			named, ok := tn.Type().(*types.Named)
			if !ok || named.TypeParams().Len() > 0 {
				continue
			}
			if _, isFn := named.Underlying().(*types.Signature); isFn {
				continue
			}
			switch {
			case iface.Empty():
				// V cannot tell T from *T inside an interface; guess *T for
				// structs with pointer-receiver methods.
				_, isStruct := named.Underlying().(*types.Struct)
				pm := types.NewMethodSet(types.NewPointer(named)).Len() > types.NewMethodSet(named).Len()
				ts, ptr = append(ts, named), append(ptr, isStruct && pm)
			case types.Implements(named, iface):
				ts, ptr = append(ts, named), append(ptr, false)
			case types.Implements(types.NewPointer(named), iface):
				ts, ptr = append(ts, named), append(ptr, true)
			}
		}
	}
	return
}

// ifaceTest renders the condition "dynamic type of subj (static interface
// type st) is ct". ct == nil tests for nil.
func (t *pkgT) ifaceTest(subj string, st, ct types.Type) string {
	t.imports["go2v"] = true
	if ct == nil {
		if isErrorType(st) {
			return subj + " is none"
		}
		if n := t.nilIface(st); n != "" {
			return "!(" + subj + " !is " + n + ")"
		}
		return "false"
	}
	if box, ok := t.errBoxOf(ct); ok && isErrorType(st) {
		return subj + ".type_idx() == typeof[" + box + "]().idx"
	}
	if p, ok := ct.(*types.Pointer); ok {
		return subj + ".type_idx() == typeof[" + t.vType(p.Elem()) + "]().idx"
	}
	if it, ok := ct.Underlying().(*types.Interface); ok {
		if it.Empty() {
			return "!(" + t.ifaceTest(subj, st, nil) + ")"
		}
		return t.ifaceHelper(st, ct, it) + "_is(" + subj + ")"
	}
	return subj + ".type_idx() == typeof[" + t.vType(ct) + "]().idx"
}

// ifaceExtract renders subj converted to ct (after ifaceTest succeeded).
func (t *pkgT) ifaceExtract(subj string, st, ct types.Type) string {
	t.imports["go2v"] = true
	sv := t.vType(st)
	if box, ok := t.errBoxOf(ct); ok && isErrorType(st) {
		return "go2v.unbox2[" + sv + ", " + box + "](" + subj + ").v"
	}
	if p, ok := ct.(*types.Pointer); ok {
		return "go2v.unref2[" + sv + ", " + t.vType(p.Elem()) + "](" + subj + ")"
	}
	if it, ok := ct.Underlying().(*types.Interface); ok {
		if it.Empty() || types.Identical(st, ct) {
			return t.ifaceConv(subj, st, ct)
		}
		return t.ifaceHelper(st, ct, it) + "_to(" + subj + ")"
	}
	if b, ok := ct.Underlying().(*types.Basic); ok && b.Info()&types.IsString != 0 {
		if _, named := ct.(*types.Named); named {
			return "go2v.unbox_str[" + sv + ", " + t.vType(ct) + "](" + subj + ")"
		}
	}
	return "go2v.unbox2[" + sv + ", " + t.vType(ct) + "](" + subj + ")"
}

// ifaceHelper generates helpers testing/converting a value of interface st
// to interface ct by enumerating ct's implementers.
func (t *pkgT) ifaceHelper(st, ct types.Type, it *types.Interface) string {
	sv, iv := t.vType(st), t.vType(ct)
	name := "go2v_" + mangle(sv) + "_as_" + mangle(iv)
	if _, done := t.helpers[name]; done {
		return name
	}
	t.addHelper(name, "")
	ts, ptr := t.implementerTypes(it)
	var isBody, conv strings.Builder
	for i, nt := range ts {
		var c types.Type = nt
		if ptr[i] {
			c = types.NewPointer(nt)
		}
		cond := t.ifaceTest("x", st, c)
		isBody.WriteString("\tif " + cond + " {\n\t\treturn true\n\t}\n")
		conv.WriteString(fmt.Sprintf("\tif %s {\n\t\treturn %s(%s)\n\t}\n", cond, iv, t.ifaceExtract("x", st, c)))
	}
	if isErrorType(ct) && isEmptyIface(st) {
		// V builtin error values (error('...')).
		isBody.WriteString("\tif go2v.is_error(x) {\n\t\treturn true\n\t}\n")
		conv.WriteString("\tif go2v.is_error(x) {\n\t\treturn go2v.to_error(x)\n\t}\n")
	}
	zero := t.zeroValue(ct)
	t.helpers[name] = fmt.Sprintf("fn %s_is(x %s) bool {\n%s\treturn false\n}\n\nfn %s_to(x %s) %s {\n%s\treturn %s\n}\n", name, sv, isBody.String(), name, sv, iv, conv.String(), zero)
	return name
}

// emitIfaceSwitch translates a type switch as an if-chain of type-index
// tests (see the package comment above).
func (t *pkgT) emitIfaceSwitch(s *ast.TypeSwitchStmt, x ast.Expr, bind *ast.Ident) {
	st := t.typeOf(x)
	subj := t.tmp("ts")
	t.p("%s := %s", subj, t.expr(x))
	hasBrk := switchHasBreak(s.Body)
	savedSw := t.swBreak
	if hasBrk {
		lbl := t.tmp("sw")
		t.p("%s: for {", lbl)
		t.ind++
		t.swBreak = lbl
	}
	var def *ast.CaseClause
	first := true
	// V reports typeof[T]().idx for interface values holding either a T
	// value or a &T pointer, so a `case T` next to a `case *T` cannot be
	// told apart at run time; the pointer case wins and T values
	// deterministically follow it (documented gap in README).
	ptrCase := map[string]bool{}
	for _, c := range s.Body.List {
		for _, e := range c.(*ast.CaseClause).List {
			if p, ok := t.typeOf(e).(*types.Pointer); ok {
				ptrCase[types.TypeString(p.Elem(), nil)] = true
			}
		}
	}
	for _, c := range s.Body.List {
		cc := c.(*ast.CaseClause)
		if cc.List == nil {
			def = cc
			continue
		}
		var conds []string
		for _, e := range cc.List {
			if id, ok := e.(*ast.Ident); ok && id.Name == "nil" {
				conds = append(conds, t.ifaceTest(subj, st, nil))
				continue
			}
			if et := t.typeOf(e); et != nil && ptrCase[types.TypeString(et, nil)] {
				if _, isPtr := et.(*types.Pointer); !isPtr {
					continue
				}
			}
			conds = append(conds, t.ifaceTest(subj, st, t.typeOf(e)))
		}
		if len(conds) == 0 {
			continue
		}
		kw := "} else if"
		if first {
			kw = "if"
			first = false
		}
		t.p("%s %s {", kw, strings.Join(conds, " || "))
		t.ind++
		if bind != nil {
			if obj := t.info.Implicits[cc]; obj != nil && t.usedIn(obj, cc.Body) {
				val := subj
				if len(cc.List) == 1 && t.typeOf(cc.List[0]) != nil {
					if id, ok := cc.List[0].(*ast.Ident); !ok || id.Name != "nil" {
						val = t.ifaceExtract(subj, st, obj.Type())
					}
				}
				t.p("%s", t.ifaceBindLine(obj, val, val == subj))
			}
		}
		t.stmtList(cc.Body)
		t.ind--
	}
	if def != nil {
		if first {
			t.p("{")
		} else {
			t.p("} else {")
		}
		t.ind++
		if bind != nil {
			if obj := t.info.Implicits[def]; obj != nil && t.usedIn(obj, def.Body) {
				t.p("%s", t.ifaceBindLine(obj, subj, true))
			}
		}
		t.stmtList(def.Body)
		t.ind--
		t.p("}")
	} else if !first {
		t.p("}")
	}
	if hasBrk {
		t.p("break")
		t.ind--
		t.p("}")
	}
	t.swBreak = savedSw
}

// visiblePkgs is the current package and everything it imports: types from
// elsewhere cannot be named without an import cycle.
func (t *pkgT) visiblePkgs() map[*types.Package]bool {
	if t.visible != nil {
		return t.visible
	}
	t.visible = map[*types.Package]bool{}
	var walk func(p *types.Package)
	walk = func(p *types.Package) {
		if t.visible[p] {
			return
		}
		t.visible[p] = true
		for _, q := range p.Imports() {
			walk(q)
		}
	}
	walk(t.pkg)
	return t.visible
}

// ifaceBindLine declares a type-switch binding. Bindings that keep the
// interface type are mut when the interface has mut methods, since fmt
// verbs call String/Error implicitly.
func (t *pkgT) ifaceBindLine(obj types.Object, val string, iface bool) string {
	line := t.defineLine(obj, val)
	if iface && !strings.HasPrefix(line, "mut ") {
		if it, ok := obj.Type().Underlying().(*types.Interface); ok {
			for i := 0; i < it.NumMethods(); i++ {
				if t.ifaceMethodMut(it.Method(i)) {
					return "mut " + line
				}
			}
		}
	}
	return line
}

// ifaceCompare renders == / != where an operand is a (non-error) interface:
// equal dynamic types, then value for basic types and Go-comparable structs
// (V's == on structs is field-by-field with pointer fields compared by
// identity, like Go); everything else compares by identity. Structs stored
// in an interface both as T values and *T pointers are indistinguishable in
// V and all compare field-wise (documented gap).
func (t *pkgT) ifaceCompare(x *ast.BinaryExpr, lt, rt types.Type) (string, bool) {
	var it types.Type
	switch {
	case lt != nil && types.IsInterface(lt) && !isErrorType(lt):
		it = lt
	case rt != nil && types.IsInterface(rt) && !isErrorType(rt):
		it = rt
	default:
		return "", false
	}
	if _, isTP := it.(*types.TypeParam); isTP {
		return "", false
	}
	name := t.ifaceEqHelper(it)
	s := name + "(" + t.valueExpr(x.X, it, false) + ", " + t.valueExpr(x.Y, it, false) + ")"
	if x.Op == token.NEQ {
		s = "!" + s
	}
	return s, true
}

func (t *pkgT) ifaceEqHelper(it types.Type) string {
	iv := t.vType(it)
	name := "go2v_ieq_" + mangle(iv)
	if _, done := t.helpers[name]; done {
		return name
	}
	t.addHelper(name, "")
	t.imports["go2v"] = true
	var b strings.Builder
	b.WriteString("\tif a.type_idx() != b.type_idx() {\n\t\treturn false\n\t}\n")
	b.WriteString("\tif " + t.ifaceTest("a", it, nil) + " {\n\t\treturn true\n\t}\n")
	var vals []types.Type
	iface := it.Underlying().(*types.Interface)
	if iface.Empty() {
		for _, k := range []types.BasicKind{types.Int, types.Int64, types.String, types.Bool, types.Float64, types.Int32, types.Uint8, types.Uint64} {
			vals = append(vals, types.Typ[k])
		}
	}
	ts, ptr := t.implementerTypes(iface)
	for i, nt := range ts {
		if ptr[i] {
			// only *T implements the interface, so T values never occur;
			// holders are pointers and compare by identity below
			continue
		}
		switch u := nt.Underlying().(type) {
		case *types.Basic:
			vals = append(vals, nt)
		case *types.Struct:
			if goComparableStruct(u, 0) {
				// V's == on such structs matches Go field-by-field
				vals = append(vals, nt)
			}
		}
	}
	for _, vt := range vals {
		cond := t.ifaceTest("a", it, vt)
		b.WriteString("\tif " + cond + " {\n\t\treturn " + t.ifaceExtract("a", it, vt) + " == " + t.ifaceExtract("b", it, vt) + "\n\t}\n")
	}
	b.WriteString("\treturn go2v.ikey(a) == go2v.ikey(b)\n")
	t.helpers[name] = "fn " + name + "(a " + iv + ", b " + iv + ") bool {\n" + b.String() + "}\n"
	return name
}

// goComparableStruct reports whether every field of u has a type whose Go ==
// and V == agree (basics, pointers compared by identity, arrays and nested
// structs of those). Slices, maps, funcs and interfaces make the struct not
// Go-comparable or compare differently in V, so such structs stay on the
// identity path.
func goComparableStruct(u *types.Struct, depth int) bool {
	if depth > 8 {
		return false
	}
	for i := 0; i < u.NumFields(); i++ {
		if !goComparableType(u.Field(i).Type(), depth+1) {
			return false
		}
	}
	return true
}

func goComparableType(tt types.Type, depth int) bool {
	if depth > 8 {
		return false
	}
	switch u := tt.Underlying().(type) {
	case *types.Basic:
		return true
	case *types.Pointer:
		return true
	case *types.Array:
		return goComparableType(u.Elem(), depth+1)
	case *types.Struct:
		return goComparableStruct(u, depth+1)
	}
	return false
}
