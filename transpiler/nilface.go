package transpiler

import (
	"go/types"
	"slices"
	"strings"
)

// Nil interface values.
//
// V interface values cannot be nil, so every translated interface type I
// gets a sentinel struct Go2vNil<I> implementing I's methods (they panic like
// a nil dereference in Go). A nil I is I(Go2vNil<I>{}); `x == nil` becomes
// `x is Go2vNil<I>`. The empty interface maps to go2v.Any with go2v.Nil.
// Conversions between interface types go through a helper that maps one
// sentinel to the other, so nil-ness survives `var n Named = shape`.

// nilIface returns the V sentinel type for interface type tt, or "" when tt
// has no sentinel (error, interfaces of non-translated packages).
func (t *pkgT) nilIface(tt types.Type) string {
	if isErrorType(tt) {
		return ""
	}
	tt = types.Unalias(tt)
	iface, ok := tt.Underlying().(*types.Interface)
	if !ok {
		return ""
	}
	if iface.Empty() {
		t.imports["go2v"] = true
		return "go2v.Nil"
	}
	switch x := tt.(type) {
	case *types.Named:
		pk := t.prog.pkgOf(x.Obj().Pkg())
		if pk == nil || pk.Mode != modeTranslate {
			return ""
		}
		name := "Go2vNil" + t.objName(x.Obj())
		if x.Obj().Pkg() != t.pkg {
			return t.modRef(x.Obj().Pkg()) + "." + name
		}
		return name
	case *types.Interface:
		an := t.anonType(x)
		if i := strings.LastIndex(strings.Split(an, "[")[0], "."); i >= 0 {
			return an[:i+1] + "Go2vNil" + an[i+1:] // another module's Anon
		}
		return "Go2vNil" + an
	}
	return ""
}

// nilIfaceValue renders a nil value of interface type tt.
func (t *pkgT) nilIfaceValue(tt types.Type) string {
	if n := t.nilIface(tt); n != "" {
		return t.vType(tt) + "(" + n + "{})"
	}
	return ""
}

// emitNilStruct declares the sentinel for interface `name` with method set
// u. Generic interfaces (those mentioning type parameters) get a generic
// sentinel: struct and methods carry the same parameter list.
func (t *pkgT) emitNilStruct(pub, name string, u *types.Interface) {
	nm := "Go2vNil" + name + interfaceTParams(u)
	if interfaceTParams(u) != "" {
		t.eraseTP = true
		defer func() { t.eraseTP = false }()
	}
	t.p("%sstruct %s {}", pub, nm)
	t.p("")
	for i := 0; i < u.NumMethods(); i++ {
		m := u.Method(i)
		// immutable: V accepts it for mut and immutable interface methods
		// alike (an embedded go2v.Stringer keeps str immutable)
		recv := "_ " + nm
		t.sigMut0 = t.shimIfaceMutParam(m, 0)
		t.sigNoNames = true // `session bool` would clash with an import
		sigS := t.sigString2(m.Type().(*types.Signature), false, true)
		t.sigMut0, t.sigNoNames = false, false
		t.p("%sfn (%s) %s%s {", pub, recv, t.objName(m), sigS)
		t.p("\tpanic('runtime error: invalid memory address or nil pointer dereference')")
		t.p("}")
		t.p("")
	}
	for i := 0; i < u.NumMethods(); i++ {
		if m := u.Method(i); m.Name() == "Error" && t.objName(m) == "msg" {
			// V 0.5.3 wants IError's code() on implementers of interfaces
			// embedding it
			t.p("%sfn (_ %s) code() int {", pub, nm)
			t.p("\treturn 0")
			t.p("}")
			t.p("")
			if !hasGoString(u) {
				t.p("%sfn (_ %s) str() string {", pub, nm)
				t.p("\treturn '<nil>'")
				t.p("}")
				t.p("")
			}
		}
	}
	hasStr := false
	for i := 0; i < u.NumMethods(); i++ {
		hasStr = hasStr || isStringMethod(u.Method(i))
	}
	if stringerOnly(u) || hasStr {
		// (an embedded fmt.Stringer is go2v.Stringer, which carries the marker)
		t.p("%sfn (_ %s) go2v_stringer() {}", pub, nm)
		t.p("")
	}
}

// ifaceConv converts V expression v of interface type from to interface
// type to, preserving nil.
func (t *pkgT) ifaceConv(v string, from, to types.Type) string {
	fromNil := t.nilIface(from)
	if types.Identical(from, to) {
		return v
	}
	if fromNil == "" {
		if it, ok := to.Underlying().(*types.Interface); ok && !it.Empty() && t.vType(from) == "go2v.FsFile" {
			// go2v cannot embed go_io interfaces: enumerate implementers
			return t.ifaceHelper(from, to, it) + "_to(" + v + ")"
		}
		if toV := t.vType(to); t.nilIface(to) == "" && toV != t.vType(from) && toV != "go2v.Any" && !isErrorType(to) && !strings.HasPrefix(v, toV+"(") {
			// shim to shim interface (hash.Hash -> io.Writer): V casts
			// to an embedded interface
			return toV + "(" + v + ")"
		}
		if it, ok := to.Underlying().(*types.Interface); ok && !it.Empty() && types.IsInterface(from) && !isTypeParam(from) && !isEmptyIface(from) && !isErrorType(from) && !isErrorType(to) && t.nilIface(to) != "" {
			// shim interface to a translated one (hash.Hash into a
			// hashWriter field): V's interface-to-interface `as`
			return "(" + v + " as " + t.vType(to) + ")"
		}
		if t.vType(to) == "go2v.Any" && types.IsInterface(from) && !isTypeParam(from) && !isEmptyIface(from) && !strings.HasPrefix(v, "go2v.Any(") {
			// explicit: V's implicit cast inside a generic instance (PMap
			// value param) records a second, generic-flagged conversion
			// and emits I_X_as_I_Any twice
			if isErrorType(from) {
				return "go2v.err_any(" + v + ")" // a nil error is a nil any
			}
			// direct cast: an interface needs no copy, and two interface
			// instances of the generic pany inside one generic fn confuse V
			return "(" + v + " as go2v.Any)" // V 0.5.3: no Iface(iface) casts
		}
		return v
	}
	toV := t.vType(to)
	toNil := t.nilIface(to)
	if toNil == "" {
		if it, ok := to.Underlying().(*types.Interface); ok && !it.Empty() && types.IsInterface(from) && !isEmptyIface(from) && !isErrorType(to) {
			// V cannot convert between unrelated interfaces
			return t.ifaceHelper(from, to, it) + "_to(" + v + ")"
		}
		if types.IsInterface(from) {
			return "(" + v + " as " + toV + ")" // V 0.5.3: no Iface(iface) casts
		}
		return toV + "(" + v + ")"
	}
	if it, ok := to.Underlying().(*types.Interface); ok && !it.Empty() {
		// V cannot convert between distinct interfaces: enumerate implementers
		return t.ifaceHelper(from, to, it) + "_to(" + v + ")"
	}
	if _, tp := from.(*types.TypeParam); tp {
		// a non-generic helper cannot take T; box directly
		if toV == "go2v.Any" {
			return "go2v.any_of(" + v + ")" // see anyFrom
		}
		return toV + "(" + v + ")"
	}
	key := "iconv_" + mangle(t.vType(from)) + "_" + mangle(toV)
	fn := "go2v_" + strings.ToLower(key)
	tps := ""
	if hasTypeParam(to) || hasTypeParam(from) {
		names := typeParamNames(to)
		for _, n := range typeParamNames(from) {
			if !slices.Contains(names, n) {
				names = append(names, n)
			}
		}
		tps = "[" + strings.Join(names, ", ") + "]"
	}
	t.addHelper(key, "fn "+fn+tps+"(x "+t.vType(from)+") "+toV+" {\n\tif x is "+fromNil+" {\n\t\treturn "+toV+"("+toNil+"{})\n\t}\n\treturn x as "+toV+"\n}\n")
	if tps != "" {
		return fn + tps + "(" + v + ")" // (a result-only T is not inferable)
	}
	return fn + "(" + v + ")"
}

// implementerNames lists the V match names of all translated named types
// implementing interface iface. Both the value and the pointer form of an
// implementer are listed (pointer holders carry their wrapper's type index,
// so its name is the wrapper). V cannot match an interface value against
// another interface type, so such cases enumerate concrete types instead.
func (t *pkgT) implementerNames(iface types.Type) []string {
	it := iface.Underlying().(*types.Interface)
	seen := map[string]bool{}
	var out []string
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
			if named, ok := tn.Type().(*types.Named); ok && named.TypeParams().Len() > 0 {
				continue
			}
			if _, pm := t.isPMap(tn.Type()); pm && !it.Empty() {
				continue // boxed as <Name>IBox in interfaces
			}
			if skipFuncs[pk.Path+"."+tn.Name()] {
				continue // left out of translation
			}
			if it.Empty() {
				for _, ptr := range []bool{false, true} {
					var name string
					if ptr {
						if box := t.ptrBoxName(types.NewPointer(tn.Type())); box != "" {
							name = box
						} else {
							continue
						}
					} else {
						name = t.matchTypeName(tn.Type())
					}
					if !seen[name] {
						seen[name] = true
						out = append(out, name)
					}
				}
				continue
			}
			if !implementsV(tn.Type(), it) && !implementsV(types.NewPointer(tn.Type()), it) {
				continue
			}
			if !implementsV(tn.Type(), it) {
				// pointer-only implementer: the wrapper carries the index
				if box := t.ptrBoxName(types.NewPointer(tn.Type())); box != "" {
					if !seen[box] {
						seen[box] = true
						out = append(out, box)
					}
					continue
				}
			}
			name := t.matchTypeName(tn.Type())
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	if len(out) == 0 {
		if n := t.nilIface(iface); n != "" {
			out = append(out, n) // never matches: nil values are normalised
		}
	}
	return out
}

// isIfaceCase reports whether a type-switch/assertion target needs
// implementer expansion.
func (t *pkgT) isIfaceCase(target, subject types.Type) bool {
	return types.IsInterface(target) && !isErrorType(target) && subject != nil && types.IsInterface(subject)
}
