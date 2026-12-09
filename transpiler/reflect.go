package transpiler

import (
	"fmt"
	"go/ast"
	"go/types"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// reflect support: the go_reflect shim is a generic runtime driven by type
// descriptors (go_reflect.RType) that go2v generates for the types each
// package uses and registers from the package's init function, keyed by V
// type index. Struct fields are reached through __offsetof, and the
// type-specific operations (zeroing, boxing into go2v.Any and back, map and
// interface access) are generated closures.

// stdPkg reports whether tp is a translated standard-library package: its
// types are registered opaque (no fields) by the packages that use them,
// which keeps go2v from generating descriptors for std internals.
func (t *pkgT) stdPkg(tp *types.Package) bool {
	pk := t.prog.pkgOf(tp)
	if pk == nil || t.prog.ctxt.GOROOT == "" {
		return false
	}
	if !strings.HasPrefix(pk.Dir, filepath.Join(t.prog.ctxt.GOROOT, "src")+string(filepath.Separator)) {
		return false
	}
	for _, im := range tp.Imports() {
		if im.Path() == "reflect" {
			return false // reflects on its own types (encoding/asn1): full descriptors
		}
	}
	return true
}

// reflectOn reports whether a translated package imports reflect.
func (t *pkgT) reflectOn() bool {
	p := t.prog
	if p.reflectState == 0 {
		p.reflectState = 1
		if os.Getenv("GO2V_NO_REFLECT") != "" {
			return false // debugging aid: no type descriptors
		}
		for _, pk := range p.Pkgs {
			if pk.Mode != modeTranslate || pk.Types == nil {
				continue
			}
			for _, im := range pk.Types.Imports() {
				if im.Path() == "reflect" {
					p.reflectState = 2
				}
			}
		}
	}
	return p.reflectState == 2
}

var reflectKinds = map[types.BasicKind]int{
	types.Bool: 1, types.Int: 2, types.Int8: 3, types.Int16: 4, types.Int32: 5, types.Int64: 6,
	types.Uint: 7, types.Uint8: 8, types.Uint16: 9, types.Uint32: 10, types.Uint64: 11, types.Uintptr: 12,
	types.Float32: 13, types.Float64: 14, types.Complex64: 15, types.Complex128: 16,
	types.String: 24, types.UnsafePointer: 26,
}

// replaceAnyWord replaces the identifier `any` (not part of a longer or
// qualified name) with `interface {}`.
func replaceAnyWord(s string) string {
	var b strings.Builder
	isID := func(c byte) bool {
		return c == '_' || c == '.' || c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
	}
	for i := 0; i < len(s); i++ {
		if strings.HasPrefix(s[i:], "any") && (i == 0 || !isID(s[i-1])) && (i+3 == len(s) || !isID(s[i+3])) {
			b.WriteString("interface {}")
			i += 2
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func reflectKind(tt types.Type) int {
	switch u := tt.Underlying().(type) {
	case *types.Basic:
		return reflectKinds[u.Kind()]
	case *types.Array:
		return 17
	case *types.Chan:
		return 18
	case *types.Signature:
		return 19
	case *types.Interface:
		return 20
	case *types.Map:
		return 21
	case *types.Pointer:
		return 22
	case *types.Slice:
		return 23
	case *types.Struct:
		return 25
	}
	return 0
}

// reflectTypeString renders tt the way Go's reflect.Type.String does.
func reflectTypeString(tt types.Type) string {
	s := types.TypeString(tt, func(p *types.Package) string { return p.Name() })
	s = strings.ReplaceAll(s, "interface{}", "interface {}")
	s = replaceAnyWord(s)
	return s
}

// reflectable reports whether go2v can name tt from this package.
func (t *pkgT) reflectable(tt types.Type) bool {
	ok := true
	// (no visited set: recursion only passes through unnamed types and
	// type arguments, which cannot be cyclic; a map keyed by types.Type
	// also breaks the self-hosted C build)
	var walk func(types.Type)
	walk = func(tt types.Type) {
		if !ok {
			return
		}
		switch x := types.Unalias(tt).(type) {
		case *types.TypeParam, *types.Tuple, *types.Chan:
			ok = false
		case *types.Basic:
			if x.Info()&types.IsUntyped != 0 || x.Kind() == types.Complex64 || x.Kind() == types.Complex128 || x.Kind() == types.Invalid {
				ok = false
			}
		case *types.Named:
			if x.TypeParams().Len() > 0 && x.TypeArgs().Len() == 0 {
				ok = false
				return
			}
			if x.Obj().Pkg() != nil && x.Obj().Pkg() != t.pkg && !x.Obj().Exported() {
				ok = false
				return
			}
			if pk := t.prog.pkgOf(x.Obj().Pkg()); x.Obj().Pkg() != nil && (pk == nil || (pk.Mode != modeTranslate && pk.Mode != modeShim)) {
				ok = false // mapped packages have no V module
				return
			}
			if x.Obj().Pkg() != nil && x.Obj().Parent() != x.Obj().Pkg().Scope() && x.Obj().Pkg() != t.pkg {
				ok = false
				return
			}
			for i := 0; i < x.TypeArgs().Len(); i++ {
				walk(x.TypeArgs().At(i))
			}
		case *types.Pointer:
			if _, isArr := x.Elem().Underlying().(*types.Array); isArr {
				ok = false // V rejects typeof[&[N]T] ("arrays are already references")
				return
			}
			walk(x.Elem())
		case *types.Slice:
			walk(x.Elem())
		case *types.Array:
			walk(x.Elem())
		case *types.Map:
			walk(x.Key())
			walk(x.Elem())
		case *types.Signature:
			if x.TypeParams().Len() > 0 {
				ok = false
			}
			for _, tu := range []*types.Tuple{x.Params(), x.Results()} {
				for i := 0; i < tu.Len(); i++ {
					walk(tu.At(i).Type())
				}
			}
		case *types.Struct:
			for i := 0; i < x.NumFields(); i++ {
				walk(x.Field(i).Type())
			}
		case *types.Interface:
		}
	}
	walk(tt)
	return ok
}

// shimType reports whether tt is a named type of a hand-written shim package.
func (t *pkgT) shimType(tt types.Type) bool {
	if n, ok := types.Unalias(tt).(*types.Named); ok && n.Obj().Pkg() != nil {
		pk := t.prog.pkgOf(n.Obj().Pkg())
		return pk != nil && pk.Mode != modeTranslate
	}
	return false
}

// translatedStruct reports whether struct fields of tt mirror its V layout
// (translated packages; shim and mapped types are opaque).
func (t *pkgT) translatedLayout(tt types.Type) bool {
	if n, ok := types.Unalias(tt).(*types.Named); ok && n.Obj().Pkg() != nil {
		pk := t.prog.pkgOf(n.Obj().Pkg())
		return pk != nil && pk.Mode == modeTranslate && !t.stdPkg(n.Obj().Pkg())
	}
	return true
}

// reflectInits renders the registration statements for every type this
// package declares or uses.
func (t *pkgT) reflectInits() []string {
	if !t.reflectOn() || t.pkg.Path() == "reflect" || t.stdPkg(t.pkg) {
		return nil
	}
	seen := map[string]bool{}
	var queue []types.Type
	add := func(tt types.Type) {
		tt = types.Unalias(tt)
		if tt == nil || !t.reflectable(tt) || t.prog.mentionsPruned(tt) {
			return
		}
		if n, ok := types.Unalias(derefType(tt)).(*types.Named); ok && n.Obj().Pkg() != nil && skipFuncs[n.Obj().Pkg().Path()+"."+n.Obj().Name()] {
			return // a skipped type is never declared
		}
		if b, ok := tt.(*types.Basic); ok && b.Kind() != types.UnsafePointer {
			return // registered by go_reflect itself
		}
		if at, ok := tt.Underlying().(*types.Array); ok && (t.loweredArray(at) || tt != types.Type(at)) {
			return // lowered arrays are V slices; V generics mishandle named fixed arrays
		}
		if _, isFn := tt.Underlying().(*types.Signature); isFn {
			return
		}
		if p, ok := tt.(*types.Pointer); ok {
			if _, isFn := p.Elem().Underlying().(*types.Signature); isFn {
				return
			}
		}
		if n, ok := tt.(*types.Named); ok && n.Obj().Pkg() != nil && n.Obj().Pkg() != t.pkg && n.TypeArgs().Len() == 0 {
			if pk := t.prog.pkgOf(n.Obj().Pkg()); pk != nil && pk.Mode == modeTranslate && !t.stdPkg(n.Obj().Pkg()) {
				return // registered by its own package
			}
		}
		if isErrorType(tt) {
			return
		}
		if n, ok := tt.(*types.Named); ok {
			if _, pm := t.isPMap(n); pm {
				return // same for named maps lowered to &go2v.PMap aliases
			}
			if _, isPtr := n.Underlying().(*types.Pointer); isPtr {
				// V alias of &T: boxing it into any makes V's any ==
				// call T's struct eq on pointers (invalid C)
				return
			}
		}
		if t.shimLacks(tt) {
			return // the shim does not define it (http.ResponseController)
		}
		if n, ok := tt.(*types.Named); ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "reflect" {
			return
		}
		if p, ok := tt.(*types.Pointer); ok {
			if n, ok := types.Unalias(p.Elem()).(*types.Named); ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "reflect" {
				return
			}
		}
		if _, sig := tt.(*types.Signature); sig {
			return // V cannot name function types in typeof/sizeof
		}
		k := t.vType(tt)
		if strings.Contains(k, "strings.Builder") || strings.Contains(k, "EmbedFS") {
			// V aliases of arrays: boxing them into go2v.Any breaks V's
			// interface codegen (duplicate union members, array ==)
			return
		}
		if seen[k] {
			return
		}
		seen[k] = true
		queue = append(queue, tt)
	}
	sc := t.pkg.Scope()
	for _, n := range sc.Names() {
		if tn, ok := sc.Lookup(n).(*types.TypeName); ok && !tn.IsAlias() && (t.prog.flowsToIface(tn.Type()) || t.prog.flowsToIface(types.NewPointer(tn.Type()))) {
			add(tn.Type())
			add(types.NewPointer(tn.Type()))
		}
	}
	var exprTypes []types.Type
	for e, tv := range t.info.Types {
		if tv.Type == nil || tv.IsVoid() || tv.IsBuiltin() || t.inSkippedSpec(e) {
			continue
		}
		if tv.IsType() {
			continue // type expressions (closure over uses covers them)
		}
		if t.prog.flowsToIface(tv.Type) {
			exprTypes = append(exprTypes, tv.Type)
		}
	}
	// types named only in type expressions: reflect.TypeFor[X]() and
	// reflect.TypeOf((*X)(nil))
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			c, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			fun := ast.Unparen(c.Fun)
			if ix, ok := fun.(*ast.IndexExpr); ok {
				if fn, ok := t.info.Uses[selIdent(ix.X)].(*types.Func); ok && fn.Pkg() != nil && fn.Pkg().Path() == "reflect" && fn.Name() == "TypeFor" {
					if tv := t.info.Types[ix.Index]; tv.Type != nil {
						exprTypes = append(exprTypes, tv.Type)
					}
				}
			}
			if t.info.Types[fun].IsType() && len(c.Args) == 1 && t.info.Types[c.Args[0]].IsNil() {
				if pt, ok := t.info.Types[fun].Type.(*types.Pointer); ok {
					exprTypes = append(exprTypes, pt.Elem())
				}
			}
			return true
		})
	}
	// deterministic output
	sort.Slice(exprTypes, func(i, j int) bool { return exprTypes[i].String() < exprTypes[j].String() })
	for _, tt := range exprTypes {
		add(tt)
		if n, ok := types.Unalias(tt).(*types.Named); ok && n.Obj().Pkg() == t.pkg {
			add(types.NewPointer(tt))
		}
	}
	var out []string
	for i := 0; i < len(queue); i++ {
		tt := queue[i]
		// component types
		switch u := tt.Underlying().(type) {
		case *types.Pointer:
			add(u.Elem())
		case *types.Slice:
			add(u.Elem())
		case *types.Array:
			add(u.Elem())
		case *types.Map:
			add(u.Key())
			add(u.Elem())
		case *types.Struct:
			if t.translatedLayout(tt) {
				for j := 0; j < u.NumFields(); j++ {
					add(u.Field(j).Type())
				}
			}
		}
		out = append(out, t.rtypeDesc(tt))
	}
	if len(out) > 0 {
		out = append(out, "go_reflect.link_types()")
	}
	return out
}

func (t *pkgT) idxOf(tt types.Type) string {
	vt := t.vType(tt)
	if vt == "rune" {
		vt = "i32"
	}
	// reference maps sit in interfaces under their value index
	vt = strings.TrimPrefix(vt, "&go2v.PMap[")
	if vt != t.vType(tt) && vt != "i32" {
		vt = "go2v.PMap[" + vt
	}
	if vt == "IError" {
		t.imports["go2v"] = true
		return "go2v.ierror_idx()" // V 0.5.3: typeof[IError] differs per module
	}
	return "typeof[" + vt + "]().idx"
}

// anyFrom boxes V expression s of Go type st into go2v.Any (as valueExpr).
func (t *pkgT) anyFrom(s string, st types.Type) string {
	t.imports["go2v"] = true
	if _, tp := st.(*types.TypeParam); tp {
		// V reuses one instantiation's Any(x) cast in all instances of a
		// generic struct's method; a generic fn call instantiates per T
		return "go2v.any_of(" + s + ")"
	}
	if p, ok := st.(*types.Pointer); ok {
		if _, tp := p.Elem().(*types.TypeParam); tp {
			// &T: V types the operand (a generic struct's field) by the
			// first instance; the explicit type argument instantiates per T
			return "go2v.any_ptr[" + t.vType(p.Elem()) + "](" + s + ")"
		}
	}
	anyT := types.NewInterfaceType(nil, nil)
	if types.IsInterface(st) {
		if isErrorType(st) {
			// a nil error is a nil any (V's `none` is not go2v.Nil)
			return "go2v.err_any(" + s + ")"
		}
		return t.ifaceConv(s, st, anyT)
	}
	if named, ok := st.(*types.Named); ok && named.NumMethods() > 0 {
		if _, isFn := named.Underlying().(*types.Signature); isFn {
			return "go2v.Any(" + t.vType(named) + "IBox{v: " + s + "})"
		}
	}
	if _, isFn := st.Underlying().(*types.Signature); isFn && !isIterSeq(st) {
		return "go2v.Any(go2v.FnVal{p: voidptr(" + s + ")})"
	}
	if cvt := t.boxWrap(st, s); cvt != "" {
		return anyWrap(cvt)
	}
	if t.vType(st) == "rune" {
		return "go2v.Any(i32(" + s + "))"
	}
	if _, isTP := st.(*types.TypeParam); !isTP && types.IsInterface(st) && isIdentLike(s) {
		return "go2v.Any(" + s + ")" // see nilface: no generic pany for interfaces
	}
	if vt := strings.TrimPrefix(t.vType(st), "&"); strings.HasPrefix(vt, "map[") || (strings.Contains(vt, "[") && !strings.HasPrefix(vt, "[")) {
		// V 0.5.3 emits broken C for `==` on an interface that a map or a
		// generic instance was boxed into directly; a generic box is fine
		return "go2v.pany(" + s + ")"
	}
	return anyWrap(s)
}

// unsafeWrap wraps s in unsafe{} unless it already holds one (V rejects
// nested unsafe blocks).
func unsafeWrap(s string) string {
	if strings.Contains(s, "unsafe {") {
		return s
	}
	return "unsafe { " + s + " }"
}

func methodSig(name string, sig *types.Signature) string {
	s := types.TypeString(sig, func(p *types.Package) string { return p.Name() })
	return name + strings.TrimPrefix(s, "func")
}

func (t *pkgT) rtypeDesc(tt types.Type) string {
	vt := t.vType(tt)
	var b strings.Builder
	kind := reflectKind(tt)
	n0 := t.rtFnN
	f := func(format string, a ...any) {
		b.WriteString("\t\t" + t.liftRTFn(fmt.Sprintf(format, a...)) + "\n")
	}
	b.WriteString("go_reflect.register(&go_reflect.RType{\n")
	f("kind: go_reflect.Kind(%d)", kind)
	f("idx: %s", t.idxOf(tt))
	if n, ok := types.Unalias(tt).(*types.Named); ok {
		name := n.Obj().Name()
		if n.TypeArgs().Len() > 0 {
			name = strings.TrimPrefix(reflectTypeString(n), n.Obj().Pkg().Name()+".")
		}
		f("name_: %s", vQuote(name))
		if n.Obj().Pkg() != nil {
			f("pkg_path_: %s", vQuote(n.Obj().Pkg().Path()))
		}
	}
	f("str_: %s", vQuote(reflectTypeString(tt)))
	f("size: int(sizeof(%s))", vt)
	f("comparable_: %v", types.Comparable(tt))
	switch u := tt.Underlying().(type) {
	case *types.Pointer:
		f("elem_idx: %s", t.fieldIdx(u.Elem()))
		if p, ok := tt.(*types.Pointer); ok {
			if box := t.ptrBoxName(p); box != "" {
				f("box_idx: typeof[%s]().idx", box)
			}
		}
	case *types.Slice:
		f("elem_idx: %s", t.fieldIdx(u.Elem()))
	case *types.Array:
		f("elem_idx: %s", t.fieldIdx(u.Elem()))
		f("len_: %d", u.Len())
		if _, named := tt.(*types.Named); !named {
			f("box_idx: typeof[%s]().idx", t.arrBoxName(u))
		}
	case *types.Map:
		f("key_idx: %s", t.fieldIdx(u.Key()))
		f("elem_idx: %s", t.fieldIdx(u.Elem()))
		_, named := tt.(*types.Named)
		if strings.HasPrefix(vt, "map[") || (named && strings.HasPrefix(t.vType(u), "map[")) {
			// concrete bodies: V mis-instantiates generic helpers taking
			// map[K]V when several map types share K or V
			kt, et := t.vType(u.Key()), t.vType(u.Elem())
			f("map_len: fn (m voidptr) int { mm := go_reflect.load[%s](m)\n\t\t\treturn mm.len }", vt)
			f("map_get: fn (m voidptr, k voidptr, o voidptr) bool { mm := go_reflect.load[%s](m)\n\t\t\tkk := go_reflect.load[%s](k)\n\t\t\tif kk in mm { go_reflect.store[%s](o, mm[kk])\n\t\t\t\treturn true }\n\t\t\treturn false }", vt, kt, et)
			f("map_set: fn (m voidptr, k voidptr, v voidptr) { mut mm := go_reflect.load[%s](m)\n\t\t\tmm[go_reflect.load[%s](k)] = go_reflect.load[%s](v)\n\t\t\tgo_reflect.store[%s](m, mm) }", vt, kt, et, vt)
			f("map_del: fn (m voidptr, k voidptr) { mut mm := go_reflect.load[%s](m)\n\t\t\tmm.delete(go_reflect.load[%s](k))\n\t\t\tgo_reflect.store[%s](m, mm) }", vt, kt, vt)
			f("map_keys: fn (m voidptr) []voidptr { mm := go_reflect.load[%s](m)\n\t\t\tmut out := []voidptr{}\n\t\t\tfor k, _ in mm { kp := unsafe { malloc(int(sizeof(%s))) }\n\t\t\t\tgo_reflect.store[%s](kp, k)\n\t\t\t\tout << kp }\n\t\t\treturn out }", vt, kt, kt)
			f("map_new: fn (m voidptr) { go_reflect.store[%s](m, %s(%s{})) }", vt, vt, t.vType(u))
		} else if pm, ok := t.isPMap(tt); ok && strings.HasPrefix(vt, "&go2v.PMap[") && !isFuncType(pm.Elem()) {
			// (fn-valued PMaps are skipped: V 0.5.2 names their generic
			// method instances inconsistently, so the C does not compile)
			// reference maps: the slot holds the &PMap pointer
			kt, et := t.vType(pm.Key()), t.vType(pm.Elem())
			zero := t.zeroValue(pm.Elem())
			f("map_len: fn (m voidptr) int { mm := go_reflect.load[%s](m)\n\t\t\treturn mm.len() }", vt)
			f("map_get: fn (m voidptr, k voidptr, o voidptr) bool { mm := go_reflect.load[%s](m)\n\t\t\tgo2v_val, go2v_ok := mm.lookup(go_reflect.load[%s](k), %s)\n\t\t\tif go2v_ok { go_reflect.store[%s](o, go2v_val) }\n\t\t\treturn go2v_ok }", vt, kt, zero, et)
			f("map_set: fn (m voidptr, k voidptr, v voidptr) { mut mm := go_reflect.load[%s](m)\n\t\t\tif isnil(mm) { mm = %s\n\t\t\t\tgo_reflect.store[%s](m, mm) }\n\t\t\tmm.set(go_reflect.load[%s](k), go_reflect.load[%s](v)) }", vt, t.pmapNew(pm), vt, kt, et)
			f("map_del: fn (m voidptr, k voidptr) { mut mm := go_reflect.load[%s](m)\n\t\t\tmm.delete(go_reflect.load[%s](k)) }", vt, kt)
			f("map_keys: fn (m voidptr) []voidptr { mm := go_reflect.load[%s](m)\n\t\t\tmut out := []voidptr{}\n\t\t\tfor k in mm.key_list() { kp := unsafe { malloc(int(sizeof(%s))) }\n\t\t\t\tgo_reflect.store[%s](kp, k)\n\t\t\t\tout << kp }\n\t\t\treturn out }", vt, kt, kt)
			f("map_new: fn (m voidptr) { go_reflect.store[%s](m, %s) }", vt, t.pmapNew(pm))
		}
	case *types.Struct:
		if t.translatedLayout(tt) && u.NumFields() > 0 {
			// one packed string and one int array per struct instead of an
			// RField literal per field: the literals were most of the init code
			var packed strings.Builder
			var nums []string
			for i := 0; i < u.NumFields(); i++ {
				fl := u.Field(i)
				vname := t.objName(fl)
				if fl.Embedded() {
					if !isRefEmbed(fl.Type()) {
						vname = t.vType(derefType(fl.Type()))
						if j := strings.Index(vname, "["); j >= 0 {
							vname = vname[:j]
						}
						if j := strings.LastIndex(vname, "."); j >= 0 {
							vname = vname[j+1:]
						}
					}
				}
				pp := ""
				if !fl.Exported() && fl.Pkg() != nil {
					pp = fl.Pkg().Path()
				}
				off := "int(__offsetof(" + vt + ", " + vname + "))"
				if cReservedField[vname] {
					// V renames C keywords (_v_class) but __offsetof does not
					off = "(fn () int { z := " + vt + "{}\n\t\t\t\treturn int(u64(unsafe { voidptr(&z." + vname + ") }) - u64(unsafe { voidptr(&z) }))  }())"
				}
				emb := "0"
				if fl.Embedded() {
					emb = "1"
				}
				packed.WriteString(fl.Name() + "\x1f" + pp + "\x1f" + u.Tag(i) + "\x1f" + emb + "\x1e")
				nums = append(nums, t.fieldIdx(fl.Type()), off)
			}
			b.WriteString(fmt.Sprintf("\t\tfpacked: %s\n\t\tfnums: [%s]\n", vQuote(packed.String()), strings.Join(nums, ", ")))
		}
	}
	// exported methods
	var ms []string
	if it, ok := tt.Underlying().(*types.Interface); ok {
		for i := 0; i < it.NumMethods(); i++ {
			if m := it.Method(i); m.Exported() {
				ms = append(ms, methodSig(m.Name(), m.Type().(*types.Signature)))
			}
		}
	} else {
		mset := types.NewMethodSet(tt)
		for i := 0; i < mset.Len(); i++ {
			if m := mset.At(i).Obj(); m.Exported() {
				ms = append(ms, methodSig(m.Name(), m.Type().(*types.Signature)))
			}
		}
	}
	if len(ms) > 0 {
		sort.Strings(ms)
		qs := make([]string, len(ms))
		for i, m := range ms {
			qs[i] = vQuote(m)
		}
		f("methods: [%s]", strings.Join(qs, ", "))
	}
	t.reflectCall0(tt, vt, f)
	// operations
	_, isPtr := tt.Underlying().(*types.Pointer)
	_, isBasic := tt.Underlying().(*types.Basic)
	isArr := false
	if at, ok := tt.(*types.Array); ok && !t.loweredArray(at) {
		isArr = true
	}
	if _, ok := tt.Underlying().(*types.Struct); ok && t.shimType(tt) {
		// shim struct: may hold reference fields V will not zero-init
		f("zero_fn: fn (p voidptr) { unsafe { vmemset(p, 0, int(sizeof(%s))) } }", vt)
	} else if !isPtr && !isBasic && !isArr {
		f("zero_fn: fn (p voidptr) { go_reflect.store[%s](p, %s) }", vt, t.zeroValue(tt))
	}
	anyT := types.NewInterfaceType(nil, nil)
	if at, ok := tt.(*types.Array); ok && !t.loweredArray(at) {
		// V cannot name fixed arrays as generic arguments, but the box
		// (a one-field struct with the array's layout) is exactly what
		// go2v stores in interfaces
		box := t.arrBoxName(at)
		f("zero_fn: fn (p voidptr) { go_reflect.store[%s](p, %s{}) }", box, box)
		f("to_any: fn (p voidptr) go2v.Any { return go2v.Any(go_reflect.load[%s](p)) }", box)
		f("from_any: fn (a go2v.Any, p voidptr) { go_reflect.store[%s](p, go2v.unbox2[go2v.Any, %s](a)) }", box, box)
	} else if types.IsInterface(tt) {
		f("iface_get: fn (p voidptr) go2v.Any { v := go_reflect.load[%s](p)\n\t\t\treturn %s }", vt, t.anyFrom("v", tt))
		if it := tt.Underlying().(*types.Interface); it.Empty() {
			f("iface_set: fn (p voidptr, a go2v.Any) bool { go_reflect.store[%s](p, a)\n\t\t\treturn true }", vt)
		} else {
			f("iface_set: fn (p voidptr, a go2v.Any) bool { if a is go2v.Nil { go_reflect.store[%s](p, %s)\n\t\t\treturn true }\n\t\t\tif !(%s) { return false }\n\t\t\tgo_reflect.store[%s](p, %s)\n\t\t\treturn true }",
				vt, t.zeroValue(tt), t.ifaceTest("a", anyT, tt), vt, t.ifaceExtract("a", anyT, tt))
		}
	} else if !isBasic || types.Unalias(tt) != tt.Underlying() {
		if p, ok := tt.Underlying().(*types.Pointer); ok && !t.reflectPtrBoxable(p) {
			// pointers to interfaces and non-struct legacy pointees cannot
			// be boxed into V interfaces from a voidptr
		} else if p, ok := tt.Underlying().(*types.Pointer); ok && isGenericInst(p.Elem()) {
			// V cannot cast a voidptr to &Generic[Args]: not boxable
		} else if isPtr {
			// V generics mis-handle T = &X in *(&T(p)); go through voidptr
			f("to_any: fn (p voidptr) go2v.Any { v := unsafe { %s(go_reflect.load_ptr(p)) }\n\t\t\treturn %s }", vt, t.anyFrom("v", tt))
			f("from_any: fn (a go2v.Any, p voidptr) { go_reflect.store_ptr(p, voidptr(%s)) }", t.ifaceExtract("a", anyT, tt))
		} else if _, isSt := tt.Underlying().(*types.Struct); isSt && (t.shimType(tt) || ptrIsError(tt) || t.errPtrEmitted(vt)) {
			// shim struct values: V names T and &T alike in an interface's
			// C union, so both in go2v.Any fail to compile; hold a pointer
			// (ikey() reads both the same way)
			f("to_any: fn (p voidptr) go2v.Any { return go2v.Any(go2v.new_val[%s](go_reflect.load[%s](p))) }", vt, vt)
			f("from_any: fn (a go2v.Any, p voidptr) { go_reflect.store[%s](p, %s) }", vt, t.ifaceExtract("a", anyT, tt))
		} else {
			f("to_any: fn (p voidptr) go2v.Any { v := go_reflect.load[%s](p)\n\t\t\treturn %s }", vt, unsafeWrap(t.anyFrom("v", tt)))
			f("from_any: fn (a go2v.Any, p voidptr) { go_reflect.store[%s](p, %s) }", vt, t.ifaceExtract("a", anyT, tt))
		}
	}
	if t.rtFnN > n0 {
		b.WriteString("\t\trtd: go2v_rtd\n")
	}
	b.WriteString("\t})")
	t.imports["go_reflect"] = true
	return b.String()
}

func (t *pkgT) reflectPtrBoxable(p *types.Pointer) bool {
	// (V will not cast a voidptr to a pointer to a string, array or map
	// alias, so only struct pointees round-trip)
	_, isStruct := p.Elem().Underlying().(*types.Struct)
	return isStruct
}

func (t *pkgT) fieldIdx(tt types.Type) string {
	if isErrorType(tt) {
		t.imports["go2v"] = true
		return "go2v.ierror_idx()" // V 0.5.3: typeof[IError] differs per module
	}
	if _, sig := types.Unalias(tt).(*types.Signature); sig {
		return "typeof[go2v.FnVal]().idx"
	}
	return t.idxOf(tt)
}

// reflectStaticType rewrites reflect.TypeOf(x) for a statically typed
// (non-interface) x, and reflect.TypeFor[T](), to a descriptor lookup.
func (t *pkgT) reflectStaticType(tt types.Type) string {
	t.imports["go_reflect"] = true
	return "go_reflect.type_of_idx(" + t.fieldIdx(tt) + ")"
}

// cReservedField lists V names that V's C backend renames (_v_<name>).
var cReservedField = map[string]bool{}

func init() {
	for _, n := range strings.Fields("asm array auto bool break calloc case char class complex const continue default delete do double else enum error exit export extern false float for free goto if inline int long malloc namespace new nil panic register restrict return short signed sizeof static string struct switch typedef typename typeof union unix unsigned void volatile while template true stdout stdin stderr errno environ requires") {
		cReservedField[n] = true
	}
}

// reflectCall0 emits the call0 stub: exported zero-argument methods of
// tt (a named type or a pointer to one) callable through reflect.
func (t *pkgT) reflectCall0(tt types.Type, vt string, f func(string, ...any)) {
	if types.IsInterface(tt) {
		return
	}
	base := tt
	if p, ok := tt.(*types.Pointer); ok {
		base = p.Elem()
		if _, isSt := base.Underlying().(*types.Struct); !isSt {
			return // V mis-casts a voidptr to &NamedSlice
		}
	}
	if _, ok := base.(*types.Named); !ok {
		return
	}
	if _, pm := t.isPMap(base); pm {
		return // PMap-lowered named maps have free-function methods
	}
	if bn := base.(*types.Named); bn.TypeArgs().Len() > 0 {
		return // V cannot cast a voidptr to a generic instance pointer
	}
	mset := types.NewMethodSet(tt)
	var cases []string
	want, all := t.prog.methodByNameNames()
	for i := 0; i < mset.Len(); i++ {
		m, ok := mset.At(i).Obj().(*types.Func)
		if !ok || !m.Exported() || (!all && !want[m.Name()]) {
			continue
		}
		sig := m.Type().(*types.Signature)
		if sig.Params().Len() != 0 || isResultSig(sig) || t.skippedStdMethod(m) || sig.Results().Len() > 3 {
			continue
		}
		if !t.translatedPkg(m.Pkg()) {
			continue
		}
		if len(mset.At(i).Index()) > 1 && !t.promotedViaStructs(base, mset.At(i).Index()) {
			continue // promoted through a non-struct embed (no V forwarder)
		}
		call := "r." + t.objName(m) + "()"
		var names, outs []string
		for j := 0; j < sig.Results().Len(); j++ {
			nm := fmt.Sprintf("x%d", j)
			names = append(names, nm)
			outs = append(outs, unsafeWrap(t.anyFrom(nm, sig.Results().At(j).Type())))
		}
		body := call + "\n\t\t\t\treturn []go2v.Any{}"
		if len(names) > 0 {
			body = strings.Join(names, ", ") + " := " + call + "\n\t\t\t\treturn [" + strings.Join(outs, ", ") + "]"
		}
		cases = append(cases, fmt.Sprintf("\t\t\t%s {\n\t\t\t\t%s\n\t\t\t}", vQuote(m.Name()), body))
	}
	if len(cases) == 0 {
		return
	}
	recv := fmt.Sprintf("mut r := go_reflect.load[%s](p)", vt)
	if _, isPtr := tt.(*types.Pointer); isPtr {
		recv = fmt.Sprintf("rp := unsafe { %s(go_reflect.load_ptr(p)) }\n\t\t\tmut r := unsafe { rp }", vt)
	}
	f("call0: fn (p voidptr, name string) ?[]go2v.Any {\n\t\t\t%s\n\t\t\tmatch name {\n%s\n\t\t\t\telse {}\n\t\t\t}\n\t\t\treturn none\n\t\t}", recv, strings.Join(cases, "\n"))
}

// ptrIsError reports whether only *tt implements error: V then stores &tt in
// IError, and IError -> go2v.Any conversions carry &tt into Any.
func ptrIsError(tt types.Type) bool {
	if _, ok := tt.(*types.Named); !ok {
		return false
	}
	errT := types.Universe.Lookup("error").Type().Underlying().(*types.Interface)
	return types.Implements(types.NewPointer(tt), errT) && !types.Implements(tt, errT)
}

// errPtrEmitted reports whether this package's output converts &vt{...}
// into IError (V would then name vt and &vt alike in go2v.Any's union).
func (t *pkgT) errPtrEmitted(vt string) bool {
	pat := "IError(&" + vt + "{"
	for _, b := range t.fileBody {
		if strings.Contains(b, pat) {
			return true
		}
	}
	return false
}

func isGenericInst(tt types.Type) bool {
	n, ok := types.Unalias(tt).(*types.Named)
	return ok && n.TypeArgs().Len() > 0
}

// shimLacks reports a named type (or pointer to one) of a shim package
// that the shim module does not declare.
func (t *pkgT) shimLacks(tt types.Type) bool {
	n, ok := types.Unalias(derefType(tt)).(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return false
	}
	pk := t.prog.pkgOf(n.Obj().Pkg())
	if pk == nil || pk.Mode != modeShim {
		return false
	}
	vt := t.vType(n)
	if i := strings.Index(vt, "["); i >= 0 {
		vt = vt[:i]
	}
	if i := strings.LastIndex(vt, "."); i >= 0 {
		vt = vt[i+1:]
	}
	return !shimHasType(pk.VMod, vt)
}

// promotedViaStructs reports whether every embedded hop of a promoted
// method's index path is a struct (or pointer to struct) field, which V
// embeds natively.
func (t *pkgT) promotedViaStructs(base types.Type, idx []int) bool {
	cur := base
	for _, d := range idx[:len(idx)-1] {
		st, ok := derefType(cur).Underlying().(*types.Struct)
		if !ok || d >= st.NumFields() {
			return false
		}
		ft := st.Field(d).Type()
		if _, ok := derefType(ft).Underlying().(*types.Struct); !ok {
			return false
		}
		cur = ft
	}
	return true
}

// liftRTFn turns a descriptor field `name: fn (params) ret { body }` into a
// reference to a top-level function. V gives every fn literal a type of its
// own, and the full picoclaw build has ~55k descriptor closures, which
// overflows V's 65535-type table; named functions share one fn type per
// signature. (The closures capture nothing.)
func (t *pkgT) liftRTFn(line string) string {
	k := strings.Index(line, ": fn (")
	if k < 0 || strings.ContainsAny(line[:k], " ({") {
		return line
	}
	po := k + len(": fn ")
	pc := matchClose(line, po, '(', ')')
	if pc < 0 {
		return line
	}
	bo := strings.IndexByte(line[pc:], '{')
	if bo < 0 {
		return line
	}
	bo += pc
	bc := matchClose(line, bo, '{', '}')
	if bc != len(line)-1 {
		return line
	}
	field := line[:k]
	if _, ok := rtDispArgs[field]; !ok {
		return line
	}
	t.rtFnN++
	name := fmt.Sprintf("go2v_rt%d", t.rtFnN)
	t.hoisted = append(t.hoisted, "fn "+name+line[po:])
	t.rtFields = append(t.rtFields, field)
	return fmt.Sprintf("%s_id: %d", field, t.rtFnN)
}

// rtDispArgs maps a descriptor fn field to the call of its lifted function
// inside the module dispatcher and how the result is boxed in RtRes.
var rtDispArgs = map[string][2]string{
	"zero_fn":   {"p", ""},
	"to_any":    {"p", "any"},
	"from_any":  {"a, p", ""},
	"map_len":   {"p", "n"},
	"map_get":   {"p, q, r", "b"},
	"map_set":   {"p, q, r", ""},
	"map_del":   {"p, q", ""},
	"map_keys":  {"p", "ptrs"},
	"map_new":   {"p", ""},
	"iface_get": {"p", "any"},
	"iface_set": {"p, a", "b"},
	"call0":     {"p, s", "call"},
}

// rtDispatcher is the module's single descriptor dispatcher. Referencing a
// named V function as a value also registers a fn type per function, so
// descriptors carry ids and one dispatcher per module; go_reflect.register
// builds the per-field closures from it.
func (t *pkgT) rtDispatcher() string {
	var b strings.Builder
	b.WriteString("fn go2v_rtd(go2v_rid int, p voidptr, q voidptr, r voidptr, a go2v.Any, s string) go_reflect.RtRes {\n\tmatch go2v_rid {\n")
	for i, f := range t.rtFields {
		d := rtDispArgs[f]
		call := fmt.Sprintf("go2v_rt%d(%s)", i+1, d[0])
		switch d[1] {
		case "":
			fmt.Fprintf(&b, "\t\t%d { %s }\n", i+1, call)
		case "call":
			fmt.Fprintf(&b, "\t\t%d { if x := %s { return go_reflect.RtRes{anys: x, ok: true} } }\n", i+1, call)
		default:
			fmt.Fprintf(&b, "\t\t%d { return go_reflect.RtRes{%s: %s} }\n", i+1, d[1], call)
		}
	}
	b.WriteString("\t\telse {}\n\t}\n\treturn go_reflect.RtRes{}\n}\n")
	return b.String()
}

// anyWrap boxes s as go2v.Any. V's parser reads the element type of an
// array literal inside `mod.Type(...)` as mod-qualified (go2v.u8), so array
// literals go through the generic go2v.pany instead.
func anyWrap(s string) string {
	if strings.HasPrefix(s, "[") {
		return "go2v.pany(" + s + ")"
	}
	if isIdentLike(s) && !strings.Contains(s, ".") && s != "true" && s != "false" {
		// a for-in value variable cannot be boxed directly (V: "might be
		// stored on stack"); unsafe lets V box it (as a heap copy). (A
		// generic pany here made ~22k instances, which V's unused-code
		// pass walks quadratically.)
		return "go2v.Any(unsafe { " + s + " })"
	}
	return "go2v.Any(" + s + ")"
}

// isFuncType reports whether t's underlying type is a func type.
func isFuncType(t types.Type) bool {
	_, ok := t.Underlying().(*types.Signature)
	return ok
}
