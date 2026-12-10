package transpiler

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
)

// Maps keyed by pointers or interfaces.
//
// V map keys must be strings, numbers or voidptr, so such Go maps (and maps
// keyed by structs) become
// &go2v.PMap[K, V], which keys entries by identity (go2v.ikey) and keeps the
// original keys for ranging. All map operations on them are method calls.

func (t *pkgT) isPMap(tt types.Type) (*types.Map, bool) {
	if tt == nil {
		return nil, false
	}
	m, ok := tt.Underlying().(*types.Map)
	if !ok {
		return nil, false
	}
	if n, ok := types.Unalias(tt).(*types.Named); ok && n.Obj().Pkg() != nil {
		if pk := t.prog.byPath[n.Obj().Pkg().Path()]; pk != nil && pk.Mode != modeTranslate {
			return nil, false // a shim's map type (http.Header) keeps its V map
		}
		if fixedVMap(n) {
			return nil, false // the go_net_http shim indexes url.Values as a V map
		}

	}
	if _, tp := m.Key().(*types.TypeParam); tp {
		// generic map[K]V: K is a type parameter (its underlying constraint
		// interface fools the interface-key check). V keeps these abstract,
		// so no PMap specialization happens inside generic declarations.
		return nil, false
	}
	switch m.Key().Underlying().(type) {
	case *types.Pointer, *types.Interface, *types.Struct, *types.Array, *types.Chan:
		return m, true
	case *types.Basic:
		if k := m.Key().Underlying().(*types.Basic).Kind(); k == types.Uintptr || k == types.Bool {
			return m, true // V maps reject usize and bool keys
		}
	}
	if t.prog.refMaps[refMapKey(m)] {
		return m, true
	}
	return nil, false
}

// refMaps/ifaceMethods are Program state (see Program in load.go): map
// types stored as elements of other maps become PMaps to keep aliasing;
// interface method names keep implementer parameter types unchanged.
// Package-level in early go2v, they made concurrent transpilations race.

func (p *Program) markRefMaps() {
	if p.refMaps == nil {
		p.refMaps = map[string]bool{}
	}
	var walk func(tt types.Type)
	seen := map[types.Type]bool{}
	walk = func(tt types.Type) {
		if tt == nil || seen[tt] {
			return
		}
		seen[tt] = true
		switch x := tt.(type) {
		case *types.Map:
			if inner, ok := x.Elem().Underlying().(*types.Map); ok && !fixedVMap(x.Elem()) {
				if os.Getenv("GO2V_DEBUG_REFMAPS") != "" && !p.refMaps[refMapKey(inner)] {
					fmt.Fprintf(os.Stderr, "refmap %s via %s\n", refMapKey(inner), x)
				}
				p.refMaps[refMapKey(inner)] = true
			}
			walk(x.Key())
			walk(x.Elem())
		case *types.Slice:
			walk(x.Elem())
		case *types.Pointer:
			walk(x.Elem())
		case *types.Array:
			walk(x.Elem())
		case *types.Struct:
			for i := 0; i < x.NumFields(); i++ {
				walk(x.Field(i).Type())
			}
		case *types.Signature:
			walk(x.Params())
			walk(x.Results())
		case *types.Tuple:
			for i := 0; i < x.Len(); i++ {
				walk(x.At(i).Type())
			}
		case *types.Named:
			walk(x.Underlying())
		}
	}
	p.ifaceMethods = map[string]bool{}
	p.collectAnyKeyTypes()
	for _, pk := range p.Pkgs {
		if (pk.Mode != modeTranslate && pk.Mode != modeShim) || pk.Info == nil {
			continue
		}
		for _, o := range pk.Info.Defs {
			if tn, ok := o.(*types.TypeName); ok {
				if it, ok := tn.Type().Underlying().(*types.Interface); ok {
					for i := 0; i < it.NumMethods(); i++ {
						p.ifaceMethods[it.Method(i).Name()] = true
					}
				}
			}
		}
		for e, tv := range pk.Info.Types {
			// anonymous interfaces (x.(interface{ M(ctx) })): their
			// implementers' params must stay plain too
			if _, ok := e.(*ast.InterfaceType); ok {
				if it, ok := tv.Type.(*types.Interface); ok && it.IsMethodSet() {
					for i := 0; i < it.NumMethods(); i++ {
						p.ifaceMethods[it.Method(i).Name()] = true
					}
				}
			}
		}
		if pk.Mode != modeTranslate {
			continue
		}
		p.markForeignFuncValues(pk)
		p.markLazyMaps(pk)
		p.markIfaceMaps(pk)
		p.markNilMaps(pk)
		p.markSelectSends(pk)
		for _, tv := range pk.Info.Types {
			walk(tv.Type)
		}
		for _, o := range pk.Info.Defs {
			if o != nil {
				walk(o.Type())
			}
		}
	}
}

// collectAnyKeyTypes fills Program.anyKeyStructs/anyKeyIfaces: the value
// types seen as map[any]V key expressions across all translated packages
// (struct types directly; other interface types for one-level implementer
// expansion), keyed by their types.TypeString form for dedup. The any-key
// helper enumerates only these instead of every exported named struct type
// of the visible packages, so generated output stays lean on large
// programs.
func (p *Program) collectAnyKeyTypes() {
	p.anyKeyStructs = map[string]*types.Named{}
	p.anyKeyIfaces = map[string]types.Type{}
	for _, pk := range p.Pkgs {
		if (pk.Mode != modeTranslate && pk.Mode != modeShim) || pk.Info == nil {
			continue
		}
		info := pk.Info
		for _, f := range pk.Files {
			ast.Inspect(f, func(n ast.Node) bool {
				var key ast.Expr
				var mapType types.Type
				switch x := n.(type) {
				case *ast.IndexExpr:
					key = x.Index
					if tv, ok := info.Types[x.X]; ok {
						mapType = tv.Type
					}
				case *ast.CallExpr:
					if id, ok := ast.Unparen(x.Fun).(*ast.Ident); ok {
						if b, ok := info.Uses[id].(*types.Builtin); ok && b.Name() == "delete" && len(x.Args) == 2 {
							key = x.Args[1]
							if tv, ok := info.Types[x.Args[0]]; ok {
								mapType = tv.Type
							}
						}
					}
				case *ast.CompositeLit:
					if tv, ok := info.Types[x]; ok {
						mapType = tv.Type
						if m, ok := mapType.Underlying().(*types.Map); ok && types.IsInterface(m.Key()) {
							for _, el := range x.Elts {
								if kv, ok := el.(*ast.KeyValueExpr); ok {
									p.recordAnyKey(info, kv.Key, m)
								}
							}
						}
					}
					return true
				}
				if key == nil || mapType == nil {
					return true
				}
				if m, ok := mapType.Underlying().(*types.Map); ok && types.IsInterface(m.Key()) {
					p.recordAnyKey(info, key, m)
				}
				return true
			})
		}
	}
}

// recordAnyKey notes the static type of one map-key expression. Pointer
// types are exact under identity keying; struct types become content cases;
// non-empty interfaces are remembered so their implementers can be expanded
// when the helper is generated (pkgT-scoped visibility applies there).
func (p *Program) recordAnyKey(info *types.Info, key ast.Expr, m *types.Map) {
	tv, ok := info.Types[key]
	if !ok || tv.Type == nil {
		return
	}
	t := tv.Type
	if _, isPtr := t.(*types.Pointer); isPtr {
		return
	}
	// Compute the key strings before the stores: a store into a
	// reference-valued map is wrapped in unsafe by the translation, and the
	// nil types.Qualifier argument would put unsafe{nil} inside it, which V
	// rejects (already inside unsafe block).
	ts := types.TypeString(t, nil)
	switch u := t.Underlying().(type) {
	case *types.Struct:
		if nt, ok := t.(*types.Named); ok {
			p.anyKeyStructs[ts] = nt
		}
	case *types.Interface:
		if !u.Empty() {
			p.anyKeyIfaces[ts] = t
		}
	}
}

func (t *pkgT) pmapArgs(m *types.Map) string {
	return "[" + t.fixedArgAlias(t.vType(m.Key())) + ", " + t.fixedArgAlias(t.elemType(m.Elem())) + "]"
}

// fixedArgAlias names a fixed-array type argument: V does not parse
// `f[K, [9]T](...)` as a generic call.
func (t *pkgT) fixedArgAlias(et string) string {
	if strings.HasPrefix(et, "chan ") && strings.Contains(et, "[") {
		name := "Go2vChan" + mangleFn(et[5:])
		t.addHelper("chanalias_"+name, "pub type "+name+" = "+et+"\n")
		return name
	}
	if !strings.HasPrefix(et, "[") || !fixedArrRe.MatchString(et) {
		return et
	}
	alias := "Go2vFixT_" + mangle(et)
	t.addHelper(alias, "type "+alias+" = "+et+"\n")
	return alias
}

func (t *pkgT) pmapType(m *types.Map) string {
	t.imports["go2v"] = true
	if n := t.pmapSpecial(m); n != "" {
		return "&" + n
	}
	return "&go2v.PMap" + t.pmapArgs(m)
}

func (t *pkgT) pmapNew(m *types.Map) string {
	t.imports["go2v"] = true
	if n := t.pmapSpecial(m); n != "" {
		return "&" + n + "{}"
	}
	return "go2v.new_pmap" + t.pmapArgs(m) + "()"
}

// isPtrToIface reports whether tt is a pointer to an interface type.
func isPtrToIface(tt types.Type) bool {
	p, ok := tt.(*types.Pointer)
	return ok && types.IsInterface(p.Elem())
}

// pmapSpecial returns the name of a non-generic copy of go2v.PMap when the
// generic form cannot produce Go semantics:
//   - keys or values that are pointers to an interface: V generics mistake
//     &Iface type arguments for Iface;
//   - interface keys whose struct / named-basic implementers must be keyed
//     by field values, like Go compares interface keys (generic mkey only
//     sees the interface type at compile time and falls back to identity).
//
// It returns "" for other maps.
func (t *pkgT) pmapSpecial(m *types.Map) string {
	owner := t
	// The special copy is emitted into one canonical module, under a name
	// every computing package derives from the map type, so a map passed
	// between packages keeps one V type. The copy references both the key's
	// and the value's module, so its owner must be able to name both: the
	// value type's package when translated and it can name the key type
	// (the usual case, e.g. types.Info), else the key interface's package
	// when it can name the value type (e.g. Checker's map[Type]ast.Expr,
	// whose key go/ast cannot name), else the computing package.
	if vp := namedOwnerPkg(m.Elem()); vp != nil && t.translatedPkg(vp) && t.pkgCanName(vp, m.Key()) {
		if ot := t.prog.pkgTOf(vp); ot != nil {
			owner = ot
		}
	} else if ipk := ifaceOwnerPkg(m.Key()); ipk != nil && ipk != t.pkg && t.translatedPkg(ipk) && t.pkgCanName(ipk, m.Elem()) {
		if ot := t.prog.pkgTOf(ipk); ot != nil {
			owner = ot
		}
	}
	mkeyCall := "go2v.mkey"
	if !isPtrToIface(m.Key()) && !isPtrToIface(m.Elem()) {
		h := owner.ifaceKeyHelper(m.Key())
		if h == "" {
			return ""
		}
		mkeyCall = h
	}
	// canonical name from path-qualified type strings: every computing
	// package derives the same name for the same map type
	q := func(tt types.Type) string {
		return types.TypeString(tt, func(p *types.Package) string { return p.Path() })
	}
	kt, vt := owner.vType(m.Key()), owner.elemType(m.Elem())
	name := "Go2vPMap" + mangleUpper(mangle(q(m.Key())+"_"+q(m.Elem())))
	if _, ok := owner.helpers[name]; ok {
		return t.qualifiedBox(name, owner)
	}
	src, err := vlib.ReadFile("vlib/go2v/go2v.v")
	if err != nil {
		panic(err)
	}
	code := string(src)
	i := strings.Index(code, "@[heap]\npub struct PMap[K, V]")
	j := strings.Index(code, "pub fn pmap_of[K, V]")
	code = code[i:j]
	code = strings.ReplaceAll(code, "pub fn new_pmap[K, V]() &PMap[K, V] {\n\treturn &PMap[K, V]{}\n}\n", "")
	code = strings.ReplaceAll(code, "PMap[K, V]", name)
	// keep everything pub: the copy is referenced from other packages
	code = strings.ReplaceAll(code, "pub mut:", "\x00M")
	code = strings.ReplaceAll(code, "mut:", "\x00M")
	code = strings.ReplaceAll(code, "\x00M", "pub mut:")
	code = strings.ReplaceAll(code, "mkey(", mkeyCall+"(")
	r := strings.NewReplacer(" K\n", " "+kt+"\n", " K)", " "+kt+")", "k K", "k "+kt, "]K\n", "]"+kt+"\n", "]K {", "]"+kt+" {", "]K{", "]"+kt+"{",
		" V\n", " "+vt+"\n", " V {", " "+vt+" {", "zero V", "zero "+vt, "v V", "v "+vt, "(V, bool)", "("+vt+", bool)",
		"]V\n", "]"+vt+"\n", "]V {", "]"+vt+" {", "]V{", "]"+vt+"{")
	code = r.Replace(code)
	code = strings.ReplaceAll(code, "return zero", "return unsafe { zero }")
	code = strings.ReplaceAll(code, "m.vals[p] = v", "unsafe { m.vals[p] = v }")
	owner.addHelper(name, code)
	return t.qualifiedBox(name, owner)
}

// ifaceOwnerPkg returns the package declaring an interface type (nil for
// non-named or universe interfaces).
func ifaceOwnerPkg(tt types.Type) *types.Package {
	if nt, ok := types.Unalias(tt).(*types.Named); ok {
		return nt.Obj().Pkg()
	}
	return nil
}

// pkgCanName reports whether the module of from can reference every
// package-defined type inside tt without an import cycle: its own types,
// those of the packages it imports, shim types (shims import no translated
// module) and std types with a hand-written V mapping. Unknown type kinds
// are assumed nameable.
func (t *pkgT) pkgCanName(from *types.Package, tt types.Type) bool {
	switch x := types.Unalias(tt).(type) {
	case *types.Basic:
		return true
	case *types.Named:
		obj := x.Obj()
		if obj.Pkg() == nil || obj.Pkg() == from {
			return true
		}
		if pp := t.prog.pkgOf(obj.Pkg()); pp != nil && pp.Mode == modeShim {
			return true
		}
		if _, mapped := stdTypes[obj.Pkg().Path()+"."+obj.Name()]; mapped {
			return true
		}
		return t.prog.importsPkg(from, obj.Pkg())
	case *types.Map:
		return t.pkgCanName(from, x.Key()) && t.pkgCanName(from, x.Elem())
	case *types.Struct:
		for i := 0; i < x.NumFields(); i++ {
			if !t.pkgCanName(from, x.Field(i).Type()) {
				return false
			}
		}
		return true
	case *types.Interface:
		for i := 0; i < x.NumMethods(); i++ {
			if !t.pkgCanName(from, x.Method(i).Type()) {
				return false
			}
		}
		return true
	case *types.Signature:
		return t.pkgCanName(from, x.Params()) && t.pkgCanName(from, x.Results())
	case *types.Tuple:
		for i := 0; i < x.Len(); i++ {
			if !t.pkgCanName(from, x.At(i).Type()) {
				return false
			}
		}
		return true
	}
	if e, ok := types.Unalias(tt).(interface{ Elem() types.Type }); ok {
		return t.pkgCanName(from, e.Elem()) // pointer, slice, array, chan
	}
	return true
}

// importsPkg reports whether from imports to, directly or transitively, in
// the Go import graph of the type-checked packages.
func (p *Program) importsPkg(from, to *types.Package) bool {
	if from == to {
		return true
	}
	seen := map[*types.Package]bool{from: true}
	queue := []*types.Package{from}
	for len(queue) > 0 {
		x := queue[0]
		queue = queue[1:]
		for _, im := range x.Imports() {
			if im == to {
				return true
			}
			if !seen[im] {
				seen[im] = true
				queue = append(queue, im)
			}
		}
	}
	return false
}

// namedOwnerPkg returns the package declaring a named type, dereferencing
// pointers (nil for non-named, universe or hoisted types).
func namedOwnerPkg(tt types.Type) *types.Package {
	if p, ok := tt.(*types.Pointer); ok {
		tt = p.Elem()
	}
	nt, ok := types.Unalias(tt).(*types.Named)
	if !ok || nt.Obj().Pkg() == nil {
		return nil
	}
	return nt.Obj().Pkg()
}

// pmapIndex renders an rvalue m[k].
func (t *pkgT) pmapIndex(x *ast.IndexExpr, m *types.Map) string {
	return t.expr(x.X) + ".get(" + t.valueExpr(x.Index, m.Key(), false) + ", " + t.zeroValue(m.Elem()) + ")"
}

// pmapStore renders m[k] = val, reporting false when l is not a PMap index.
func (t *pkgT) pmapStore(l ast.Expr, val string) bool {
	ix, ok := ast.Unparen(l).(*ast.IndexExpr)
	if !ok {
		return false
	}
	m, ok := t.isPMap(t.typeOf(ix.X))
	if !ok {
		return false
	}
	// A PMap read nested in the store target (m2[k2][k] = v) binds each
	// enclosing read to a fresh mut local: V rejects a mut method call on a
	// call result, and the inner map must be reached through its reference.
	if inner, ok := ast.Unparen(ix.X).(*ast.IndexExpr); ok {
		if _, pm := t.isPMap(t.typeOf(inner.X)); pm {
			tmp := t.pmapReadRecv(inner)
			t.p("%s.set(%s, %s)", tmp, t.valueExpr(ix.Index, m.Key(), false), val)
			return true
		}
	}
	recv := t.expr(ix.X)
	if _, isCall := ast.Unparen(ix.X).(*ast.CallExpr); isCall || strings.HasSuffix(recv, "()") {
		// a call result (or another module's global through its
		// accessor): V rejects a mut method call on it, bind it first
		tmp := t.tmp("pm")
		t.p("mut %s := %s", tmp, recv)
		recv = tmp
	}
	t.p("%s.set(%s, %s)", recv, t.valueExpr(ix.Index, m.Key(), false), val)
	return true
}

// pmapReadRecv renders PMap index reads that stand immediately before a
// mutating call: each enclosing read m2[k2] becomes `mut tmp := ...get(...)`
// and the temp name is returned as the receiver. Plain receivers pass
// through unchanged.
func (t *pkgT) pmapReadRecv(x ast.Expr) string {
	ix, ok := ast.Unparen(x).(*ast.IndexExpr)
	if !ok {
		return t.expr(x)
	}
	m, ok := t.isPMap(t.typeOf(ix.X))
	if !ok {
		return t.expr(x)
	}
	inner := t.pmapReadRecv(ix.X)
	tmp := t.tmp("pmr")
	t.p("mut %s := %s.get(%s, %s)", tmp, inner, t.valueExpr(ix.Index, m.Key(), false), t.zeroValue(m.Elem()))
	return tmp
}

// pmapMethodFunc names the free function standing in for method m when its
// receiver is a named map type represented as a PMap.
func (t *pkgT) pmapMethodFunc(m *types.Func) (string, bool) {
	sig := m.Type().(*types.Signature)
	if sig.Recv() == nil {
		return "", false
	}
	named, ok := derefType(sig.Recv().Type()).(*types.Named)
	if !ok {
		return "", false
	}
	if _, ok := t.isPMap(named); !ok && !genericNonStructRecv(named) && !plainChanNamed(named) {
		return "", false
	}
	return snake(named.Obj().Name()) + "_" + t.objName(m), true
}

// pmapMethodCall renders a call of a method of a named PMap type.
func (t *pkgT) pmapMethodCall(c *ast.CallExpr, sel *ast.SelectorExpr, s *types.Selection) (string, bool) {
	m, ok := s.Obj().(*types.Func)
	if !ok {
		return "", false
	}
	fname, ok := t.pmapMethodFunc(m)
	if !ok {
		return "", false
	}
	if m.Pkg() != t.pkg {
		fname = t.modRef(m.Pkg()) + "." + fname
	}
	if rn, ok := derefType(t.typeOf(sel.X)).(*types.Named); ok && genericNonStructRecv(rn) && rn.TypeArgs().Len() > 0 {
		var ta []string
		for i := 0; i < rn.TypeArgs().Len(); i++ {
			ta = append(ta, t.vType(rn.TypeArgs().At(i)))
		}
		fname += "[" + strings.Join(ta, ", ") + "]"
	}
	recv := t.expr(sel.X)
	recvT := t.typeOf(sel.X)
	if idx := s.Index(); len(idx) > 1 {
		// promoted from an embedded named map: call it on that field
		cur := derefType(recvT)
		for _, d := range idx[:len(idx)-1] {
			st, ok := cur.Underlying().(*types.Struct)
			if !ok || d >= st.NumFields() {
				return "", false
			}
			f := st.Field(d)
			if isIdentLike(recv) && !strings.Contains(recv, ".") {
				recv = "(" + recv + ")"
			}
			recv += "." + t.objName(f)
			recvT = f.Type()
			cur = derefType(recvT)
		}
	}
	if _, isPtr := m.Type().(*types.Signature).Recv().Type().(*types.Pointer); isPtr {
		if _, xPtr := recvT.(*types.Pointer); !xPtr {
			recv = "&" + recv
		}
	}
	if a := t.args(c, m.Type().(*types.Signature)); a != "" {
		recv += ", " + a
	}
	return fname + "(" + recv + ")", true
}

func (t *pkgT) pmapNil(m *types.Map) string {
	t.imports["go2v"] = true
	if n := t.pmapSpecial(m); n != "" {
		return "&" + n + "(unsafe { nil })"
	}
	return "go2v.nil_pmap" + t.pmapArgs(m) + "()"
}

// keyBasicKinds are the builtin kinds enumerated as content-key cases for
// map[any] keys: Go compares interface keys of builtin dynamic types by
// value, so int(5) and string("5") must both key deterministically.
var keyBasicKinds = []types.BasicKind{
	types.Bool, types.String,
	types.Int, types.Int8, types.Int16, types.Int32, types.Int64,
	types.Uint, types.Uint8, types.Uint16, types.Uint32, types.Uint64,
	types.Float32, types.Float64,
}

// ifaceKeyHelper returns the name of a generated mkey stand-in for an
// interface map-key type whose implementers must be keyed by content: Go
// compares interface keys by dynamic type and value, but go2v.mkey only
// sees the interface type at compile time and would key every boxed value
// by its (per-boxing) heap identity. The generated helper dispatches on the
// concrete value — named struct/basic implementers (by fields or value),
// builtin kinds for the empty interface — and falls back to identity for
// pointer implementers, error's none value and unknown dynamics. It returns
// "" when identity keying already matches Go (no content-keyable
// implementers, e.g. only pointer-receiver error types).
func (t *pkgT) ifaceKeyHelper(tt types.Type) string {
	tt = types.Unalias(tt)
	if tt == nil {
		return ""
	}
	iface, ok := tt.Underlying().(*types.Interface)
	if !ok {
		return ""
	}
	// The name and placeholder must be registered before the cases are
	// built: naming an implementer (t.vType) can meet a named map type with
	// an interface key, whose V type is a specialized PMap that asks for
	// this helper again. The placeholder memoizes that cycle and any
	// cross-helper recursion.
	name := "go2v_mkey_" + mangle(t.vType(tt))
	if body, done := t.helpers[name]; done {
		if body == "" {
			return name // placeholder: cycle in progress; an identity body is committed below so the reference stays valid
		}
		if !strings.Contains(body, "\tif k is ") {
			return "" // finalized identity-only: identity keying, no specialization
		}
		return name
	}
	t.imports["go2v"] = true
	t.addHelper(name, "")
	var cases []string
	seen := map[string]bool{}
	addStructCase := func(nt *types.Named) {
		if seen[t.vType(nt)] {
			return
		}
		seen[t.vType(nt)] = true
		u, ok := nt.Underlying().(*types.Struct)
		if !ok {
			return
		}
		var parts []string
		for j := 0; j < u.NumFields(); j++ {
			f := u.Field(j)
			if !f.Exported() && f.Pkg() != nil && f.Pkg() != t.pkg {
				return // V cannot read another package's unexported fields
			}
			switch f.Type().Underlying().(type) {
			case *types.Chan, *types.Pointer:
				// identity, as Go compares them
				parts = append(parts, "'${voidptr(k."+t.objName(f)+")}'+'\\x1f'")
				continue
			case *types.Basic:
				parts = append(parts, "'${k."+t.objName(f)+"}'+'\\x1f'")
				continue
			}
			// not '${k.f}': V 0.5.3 expands the auto str() of the field's
			// whole type graph (reflect.Value: >16 GB in markused)
			parts = append(parts, "go2v.mkey(k."+t.objName(f)+")+'\\x1f'")
		}
		// content-key prefix: same-named types from different packages must
		// not produce equal keys, so foreign implementers carry their full
		// package path (mangleUpper drops separators, keeping the path
		// components distinct in the prefix).
		pfx := t.vType(nt)
		if obj := nt.Obj(); obj.Pkg() != nil && obj.Pkg() != t.pkg {
			pfx = types.TypeString(nt, nil)
		}
		expr := "'" + mangleUpper(pfx) + "\\x1e'"
		if len(parts) > 0 {
			expr += " + " + strings.Join(parts, "+")
		}
		cases = append(cases, "\tif k is "+t.vType(nt)+" {\n\t\treturn "+expr+"\n\t}\n")
	}
	if iface.Empty() {
		// Named struct types are limited to those actually used as map keys
		// in the program (collected at index, delete and composite sites),
		// so the helper does not grow with unrelated exported types.
		var ss []string
		for s := range t.prog.anyKeyStructs {
			ss = append(ss, s)
		}
		sort.Strings(ss)
		for _, s := range ss {
			nt := t.prog.anyKeyStructs[s]
			if obj := nt.Obj(); obj.Pkg() != nil && obj.Pkg() != t.pkg && !obj.Exported() {
				continue // V cannot name another package's private type
			}
			addStructCase(nt)
		}
		// key expressions statically typed as other interfaces expand one
		// level to their value-implemented struct types
		var iss []string
		for s := range t.prog.anyKeyIfaces {
			iss = append(iss, s)
		}
		sort.Strings(iss)
		for _, s := range iss {
			implementers, ptrs := t.implementerTypes(t.prog.anyKeyIfaces[s].Underlying().(*types.Interface))
			for i, nt := range implementers {
				if !ptrs[i] {
					addStructCase(nt)
				}
			}
		}
		// builtin dynamic types stay complete: lowercase prefixes cannot
		// collide with named implementers (pascal-cased in V).
		for _, k := range keyBasicKinds {
			vt := t.vType(types.Typ[k])
			// explicit `as` (not the smart-cast `${k}`): V 0.5.3's markused
			// treats str() on a smart-cast Any as reaching every boxed type.
			conv := "(k as " + vt + ").str()"
			if vt == "string" {
				conv = "(k as string)" // V 0.5.3: .str() on an `as string` cast reads a bogus box flag
			}
			cases = append(cases, "\tif k is "+vt+" {\n\t\treturn '"+strings.ToLower(vt)+"\\x1e' + "+conv+"\n\t}\n")
		}
	} else {
		implementers, ptrs := t.implementerTypes(iface)
		for i, nt := range implementers {
			if ptrs[i] {
				// pointer holders carry their wrapper; key by the wrapped
				// pointer's identity (go2v.mkey would see only the wrapper
				// box, whose heap address differs per boxing). Pointers
				// without a wrapper keep the legacy representation and stay
				// on the identity fallback below.
				if box := t.ptrBoxName(types.NewPointer(nt)); box != "" {
					cond := t.tix("k", tt) + " == typeof[" + box + "]().idx"
					key := "u64(unsafe { voidptr(go2v.unbox2[" + t.vType(tt) + ", " + box + "](k).p) }).str()"
					cases = append(cases, "\tif "+cond+" {\n\t\treturn "+key+"\n\t}\n")
				}
				continue
			}
			switch nt.Underlying().(type) {
			case *types.Struct:
				addStructCase(nt)
			case *types.Basic:
				// named string/int implementers are left to the identity
				// fallback: V 0.5.2 miscompiles `is` smart casts of named
				// basic types inside interfaces (invalid deref in C).
			}
		}
	}
	if len(cases) == 0 {
		// identity keying already matches Go. Do not drop the placeholder:
		// while the cases were built, a recursive vType call may have met a
		// named map with an interface key whose specialized PMap already
		// references this helper by name - deleting would leave a dangling
		// reference. Keep an identity body instead; it is simply unused
		// when no map specializes through it.
		t.helpers[name] = "fn " + name + "(k " + t.vType(tt) + ") string {\n\treturn go2v.mkey(k)\n}\n"
		return ""
	}
	var b strings.Builder
	if sentinel := t.nilIface(tt); sentinel != "" {
		b.WriteString("\tif k is " + sentinel + " {\n\t\treturn 'nil'\n\t}\n")
	}
	for _, c := range cases {
		b.WriteString(c)
	}
	b.WriteString("\treturn go2v.mkey(k)\n")
	t.helpers[name] = "fn " + name + "(k " + t.vType(tt) + ") string {\n" + b.String() + "}\n"
	return name
}

// markLazyMaps makes PMaps of map types allocated lazily through a local
// alias: `m := x.f; if m == nil { m = make(...); x.f = m }; m[k] = v`.
// V maps are values, so the field would keep a stale copy of the local.
func (p *Program) markLazyMaps(pk *Package) {
	for _, f := range pk.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			is, ok := n.(*ast.IfStmt)
			if !ok {
				return true
			}
			cond, ok := is.Cond.(*ast.BinaryExpr)
			if !ok || cond.Op != token.EQL {
				return true
			}
			x, ok := cond.X.(*ast.Ident)
			if !ok {
				return true
			}
			obj, _ := pk.Info.Uses[x].(*types.Var)
			if obj == nil || obj.Parent() == pk.Types.Scope() {
				return true
			}
			m, ok := obj.Type().Underlying().(*types.Map)
			if !ok || fixedVMap(obj.Type()) {
				return true
			}
			for _, st := range is.Body.List {
				as, ok := st.(*ast.AssignStmt)
				if !ok || len(as.Lhs) != 1 || len(as.Rhs) != 1 {
					continue
				}
				if _, sel := as.Lhs[0].(*ast.SelectorExpr); !sel {
					continue
				}
				if r, ok := as.Rhs[0].(*ast.Ident); ok && pk.Info.Uses[r] == obj {
					p.refMaps[refMapKey(m)] = true
				}
			}
			return true
		})
	}
}

// markIfaceMaps makes PMaps of map types that are taken back out of an
// interface (type assertion or type switch, directly or through local
// copies) and then written: `switch t := h[k].(type) { case map[string]any:
// h = t }; h[k2] = v` (BurntSushi/toml's parser). Boxing a V map into an
// interface copies it, so the write would miss the map the interface holds.
func (p *Program) markIfaceMaps(pk *Package) {
	isMap := func(o types.Object) (*types.Map, bool) {
		if o == nil {
			return nil, false
		}
		m, ok := o.Type().Underlying().(*types.Map)
		return m, ok && !fixedVMap(o.Type())
	}
	from := map[types.Object]bool{}
	for _, o := range pk.Info.Implicits {
		if _, ok := isMap(o); ok {
			from[o] = true // type-switch case variable
		}
	}
	objOf := func(e ast.Expr) types.Object {
		if id, ok := ast.Unparen(e).(*ast.Ident); ok {
			if o := pk.Info.Uses[id]; o != nil {
				return o
			}
			return pk.Info.Defs[id]
		}
		return nil
	}
	for changed := true; changed; {
		changed = false
		for _, f := range pk.Files {
			ast.Inspect(f, func(n ast.Node) bool {
				var lhs, rhs []ast.Expr
				switch x := n.(type) {
				case *ast.AssignStmt:
					lhs, rhs = x.Lhs, x.Rhs
				case *ast.ValueSpec:
					for _, nm := range x.Names {
						lhs = append(lhs, nm)
					}
					rhs = x.Values
				default:
					return true
				}
				for i, l := range lhs {
					o := objOf(l)
					if _, ok := isMap(o); !ok || from[o] {
						continue
					}
					var r ast.Expr
					if len(rhs) == len(lhs) {
						r = rhs[i]
					} else if len(rhs) == 1 && i == 0 {
						r = rhs[0]
					}
					if r == nil {
						continue
					}
					_, ta := ast.Unparen(r).(*ast.TypeAssertExpr)
					if ro := objOf(r); ta || (ro != nil && from[ro]) {
						from[o] = true
						changed = true
					}
				}
				return true
			})
		}
	}
	if len(from) == 0 {
		return
	}
	mark := func(e ast.Expr) {
		if o := objOf(e); o != nil && from[o] {
			if m, ok := isMap(o); ok {
				p.refMaps[refMapKey(m)] = true
			}
		}
	}
	for _, f := range pk.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.AssignStmt:
				for _, l := range x.Lhs {
					if ix, ok := ast.Unparen(l).(*ast.IndexExpr); ok {
						mark(ix.X)
					}
				}
			case *ast.CallExpr:
				if id, ok := x.Fun.(*ast.Ident); ok && id.Name == "delete" && len(x.Args) == 2 {
					if _, b := pk.Info.Uses[id].(*types.Builtin); b {
						mark(x.Args[0])
					}
				}
			}
			return true
		})
	}
}

// markNilMaps makes PMaps of map-typed struct fields whose nil-ness carries
// meaning: compared with nil somewhere, and made only under a condition that
// is not that nil test (bbolt: `if tx.writable { b.nodes = make(...) }`,
// later `Assert(b.nodes != nil)`). V maps cannot be nil, and go2v reads
// `m != nil` as `m.len != 0`, which fails for a made but empty map. Lazy
// init (`if x.m == nil { x.m = make(...) }`) keeps the V map.
func (p *Program) markNilMaps(pk *Package) {
	fieldOf := func(e ast.Expr) *types.Var {
		sel, ok := ast.Unparen(e).(*ast.SelectorExpr)
		if !ok {
			return nil
		}
		v, _ := pk.Info.Uses[sel.Sel].(*types.Var)
		if v == nil || !v.IsField() {
			return nil
		}
		if _, ok := v.Type().Underlying().(*types.Map); !ok || fixedVMap(v.Type()) {
			return nil
		}
		return v
	}
	isNil := func(e ast.Expr) bool {
		id, ok := ast.Unparen(e).(*ast.Ident)
		if !ok {
			return false
		}
		_, n := pk.Info.Uses[id].(*types.Nil)
		return n
	}
	nilCmp := map[*types.Var]bool{}
	nilCmpOf := func(cond ast.Node) map[*types.Var]bool {
		out := map[*types.Var]bool{}
		if cond == nil || reflect.ValueOf(cond).IsNil() {
			return out
		}
		ast.Inspect(cond, func(n ast.Node) bool {
			if be, ok := n.(*ast.BinaryExpr); ok && (be.Op == token.EQL || be.Op == token.NEQ) {
				for _, pr := range [][2]ast.Expr{{be.X, be.Y}, {be.Y, be.X}} {
					if v := fieldOf(pr[0]); v != nil && isNil(pr[1]) {
						out[v] = true
					}
				}
			}
			return true
		})
		return out
	}
	condMade := map[*types.Var]bool{}
	for _, f := range pk.Files {
		for v := range nilCmpOf(f) {
			nilCmp[v] = true
		}
		ast.Inspect(f, func(n ast.Node) bool {
			is, ok := n.(*ast.IfStmt)
			if !ok {
				return true
			}
			guard := nilCmpOf(is.Cond)
			for _, st := range is.Body.List {
				as, ok := st.(*ast.AssignStmt)
				if !ok || len(as.Lhs) != len(as.Rhs) {
					continue
				}
				for i, l := range as.Lhs {
					v := fieldOf(l)
					if v == nil || guard[v] {
						continue
					}
					switch r := ast.Unparen(as.Rhs[i]).(type) {
					case *ast.CallExpr:
						if id, ok := r.Fun.(*ast.Ident); ok && id.Name == "make" {
							condMade[v] = true
						}
					case *ast.CompositeLit:
						condMade[v] = true
					}
				}
			}
			return true
		})
	}
	// refMaps is per map type, program-wide: only types naming one of this
	// package's own types qualify, so map[string]string stays a V map
	own := func(tt types.Type) bool {
		if pt, ok := tt.(*types.Pointer); ok {
			tt = pt.Elem()
		}
		n, ok := types.Unalias(tt).(*types.Named)
		return ok && n.Obj().Pkg() == pk.Types
	}
	for v := range condMade {
		m := v.Type().Underlying().(*types.Map)
		if nilCmp[v] && (own(m.Key()) || own(m.Elem())) {
			p.refMaps[refMapKey(v.Type().Underlying())] = true
		}
	}
	// a local map decoded by encoding/json and then compared with nil: JSON
	// null leaves it nil, {} makes it empty but non-nil (Reasonix's
	// replayableToolBatch: `Unmarshal(args, &m) != nil || m == nil`). A V
	// map cannot tell the two apart, so the map type becomes a PMap.
	localMap := func(e ast.Expr) *types.Var {
		id, ok := ast.Unparen(e).(*ast.Ident)
		if !ok {
			return nil
		}
		v, _ := pk.Info.Uses[id].(*types.Var)
		if v == nil || v.IsField() {
			return nil
		}
		if _, ok := v.Type().Underlying().(*types.Map); !ok || fixedVMap(v.Type()) {
			return nil
		}
		return v
	}
	jsonDec, localNil := map[*types.Var]bool{}, map[*types.Var]bool{}
	for _, f := range pk.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.BinaryExpr:
				if x.Op == token.EQL || x.Op == token.NEQ {
					for _, pr := range [][2]ast.Expr{{x.X, x.Y}, {x.Y, x.X}} {
						if v := localMap(pr[0]); v != nil && isNil(pr[1]) {
							localNil[v] = true
						}
					}
				}
			case *ast.CallExpr:
				sel, ok := ast.Unparen(x.Fun).(*ast.SelectorExpr)
				if !ok {
					return true
				}
				fn, _ := pk.Info.Uses[sel.Sel].(*types.Func)
				if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != "encoding/json" || (fn.Name() != "Unmarshal" && fn.Name() != "Decode") {
					return true
				}
				for _, a := range x.Args {
					if u, ok := ast.Unparen(a).(*ast.UnaryExpr); ok && u.Op == token.AND {
						if v := localMap(u.X); v != nil {
							jsonDec[v] = true
						}
					}
				}
			}
			return true
		})
	}
	for v := range jsonDec {
		if localNil[v] {
			p.refMaps[refMapKey(v.Type().Underlying())] = true
		}
	}
}

// markSelectSends records the element types of channels sent on in select
// arms. go2v's selects poll (try_push/try_pop), as does V's own select, and
// on an unbuffered channel neither side ever waits for the other: a select
// sender and a select receiver on the same channel never meet (Reasonix's
// provider stream). make(chan T) of these element types gets a one-slot
// buffer (expr.go).
func (p *Program) markSelectSends(pk *Package) {
	if p.selSendElems == nil {
		p.selSendElems = map[string]bool{}
	}
	for _, f := range pk.Files {
		ast.Inspect(f, func(n ast.Node) bool {
			sel, ok := n.(*ast.SelectStmt)
			if !ok {
				return true
			}
			var sends []*ast.SendStmt
			for _, c := range sel.Body.List {
				cc := c.(*ast.CommClause)
				if cc.Comm == nil {
					return true // a default: the send must not succeed unmet
				}
				if ss, ok := cc.Comm.(*ast.SendStmt); ok {
					sends = append(sends, ss)
				}
			}
			for _, ss := range sends {
				if ct, ok := pk.Info.TypeOf(ss.Chan).Underlying().(*types.Chan); ok {
					p.selSendElems[types.TypeString(ct.Elem(), nil)] = true
				}
			}
			return true
		})
	}
}

var anyWord = regexp.MustCompile(`(^|[^.\w])any\b`)

// refMapKey keys a map type for refMaps; `any` and interface{} are one
// type but print differently (types.Alias).
func refMapKey(m types.Type) string {
	return anyWord.ReplaceAllString(types.TypeString(m, nil), "${1}interface{}")
}

// genericNonStructRecv: V has no methods on (or generic aliases of) fn
// types (type Conv[T] = fn (int) !T): the type is spelled out and its
// methods become free functions too. (Generic maps and slices would need
// reference receivers: not supported.)
func genericNonStructRecv(n *types.Named) bool {
	if n.Origin().TypeParams().Len() == 0 || n.Obj().Pkg() == nil || n.Obj().Pkg().Path() == "iter" {
		return false // (iter.Seq is lowered to a slice)
	}
	_, ok := n.Underlying().(*types.Signature)
	return ok
}

// fixedVMap: translated map types that hand-written shims use as plain V
// maps (go_net_http reads url.Values and textproto.MIMEHeader).
func fixedVMap(tt types.Type) bool {
	n, ok := types.Unalias(tt).(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return false
	}
	switch n.Obj().Pkg().Path() + "." + n.Obj().Name() {
	case "net/url.Values", "net/textproto.MIMEHeader", "net/http.Header":
		return true
	}
	return false
}

// markForeignFuncValues records package functions of other packages that
// pk uses as values (run = proc.RunCommand): their V signature must keep
// plain parameters, like funcs used as values in their own package.
func (p *Program) markForeignFuncValues(pk *Package) {
	if p.foreignFuncValues == nil {
		p.foreignFuncValues = map[*types.Func]bool{}
	}
	for _, f := range pk.Files {
		called := map[*ast.Ident]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				switch fn := ast.Unparen(c.Fun).(type) {
				case *ast.Ident:
					called[fn] = true
				case *ast.SelectorExpr:
					called[fn.Sel] = true
				case *ast.IndexExpr:
					if se, ok := fn.X.(*ast.SelectorExpr); ok {
						called[se.Sel] = true
					} else if id, ok := fn.X.(*ast.Ident); ok {
						called[id] = true
					}
				}
			}
			return true
		})
		ast.Inspect(f, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok || called[id] {
				return true
			}
			if fo, ok := pk.Info.Uses[id].(*types.Func); ok && fo.Pkg() != nil && fo.Pkg() != pk.Types {
				if sig, ok := fo.Type().(*types.Signature); ok && sig.Recv() == nil {
					p.foreignFuncValues[fo] = true
				}
			}
			return true
		})
	}
}
