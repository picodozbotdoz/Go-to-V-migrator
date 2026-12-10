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
// reports whether the entry is the pointer form. Both forms can appear for
// the same type: V boxes T values and wrapped pointers to different type
// indexes now, so consumers must handle each form.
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
			if !ok || named.TypeParams().Len() > 0 || skipFuncs[pk.Path+"."+tn.Name()] {
				continue
			}
			if _, pm := t.isPMap(named); pm && !iface.Empty() {
				continue
			}
			if _, isFn := named.Underlying().(*types.Signature); isFn {
				continue
			}
			if iface.Empty() {
				// only the forms the program ever boxes (boxedTypes)
				bx := t.prog.boxedTypes()[tn]
				if bx&1 != 0 {
					ts, ptr = append(ts, named), append(ptr, false)
				}
				if bx&2 != 0 {
					ts, ptr = append(ts, named), append(ptr, true)
				}
				continue
			}
			if implementsV(named, iface) {
				ts, ptr = append(ts, named), append(ptr, false)
			}
			if implementsV(types.NewPointer(named), iface) {
				ts, ptr = append(ts, named), append(ptr, true)
			}
		}
	}
	// named basic types defined by shims (values only: no pointer boxes)
	for _, key := range shimNamedBasics {
		i := strings.LastIndex(key, ".")
		pk := t.prog.byPath[key[:i]]
		if pk == nil || pk.Mode != modeShim || pk.Types == nil {
			continue
		}
		tn, isTN := pk.Types.Scope().Lookup(key[i+1:]).(*types.TypeName)
		if !isTN {
			continue
		}
		named, isNamed := tn.Type().(*types.Named)
		if !isNamed {
			continue
		}
		if iface.Empty() || types.Implements(named, iface) {
			ts, ptr = append(ts, named), append(ptr, false)
		}
	}
	// *os.File (go2v.File) behind mapped interfaces such as io/fs.File
	if pk := t.prog.byPath["os"]; pk != nil && pk.Types != nil && !iface.Empty() {
		if tn, ok := pk.Types.Scope().Lookup("File").(*types.TypeName); ok {
			vHas := true // only methods go2v.File defines
			for i := 0; i < iface.NumMethods(); i++ {
				switch iface.Method(i).Name() {
				case "Read", "ReadAt", "Write", "WriteString", "Seek", "Close", "Stat", "Sync", "Name", "Fd", "Chmod":
				default:
					vHas = false
				}
			}
			if named, ok := tn.Type().(*types.Named); ok && vHas && types.Implements(types.NewPointer(named), iface) {
				ts, ptr = append(ts, named), append(ptr, true)
			}
		}
	}
	return
}

// shimNamedBasics are the named basic types the V shims define as their
// own alias types, so they keep a distinct type_idx inside interfaces.
var shimNamedBasics = []string{
	"time.Duration",
	"time.Month",
	"time.Weekday",
	"log/slog.Level",
	"encoding/json.Number",
}

// ifaceTest renders the condition "dynamic type of subj (static interface
// type st) is ct". ct == nil tests for nil.
// tix renders the V type index of interface value subj. For go2v.Any it is
// go2v.any_tix (a cached O(1) lookup); V's own x.type_idx() walks every
// implementer of the interface in turn (thousands for Any).
func (t *pkgT) tix(subj string, st types.Type) string {
	if t.vType(st) == "go2v.Any" && t.pkg.Name() != "main" {
		// V 0.5.3 resolves main's implementer names in the module that
		// calls type_idx(), so outside main the numbers of main's types are
		// wrong; go2v.any_tix asks main (go2v.set_tix_hook)
		return "go2v.any_tix(" + subj + ")"
	}
	return subj + ".type_idx()"
}

func (t *pkgT) ifaceTest(subj string, st, ct types.Type) string {
	t.imports["go2v"] = true
	if ct == nil {
		if isErrorType(st) {
			return subj + " is none"
		}
		if n := t.nilIface(st); n != "" {
			return "(" + subj + " !is " + n + ") == false"
		}
		return "false"
	}
	if box, ok := t.errBoxOf(ct); ok && isErrorType(st) {
		return t.tix(subj, st) + " == typeof[" + box + "]().idx"
	}
	if tp, ok := ct.(*types.TypeParam); ok && t.vType(st) == "go2v.Any" {
		return "go2v.any_is[" + t.vType(tp) + "](" + subj + ")"
	}
	if p, ok := ct.(*types.Pointer); ok {
		// wrapped pointers carry their own type index. V's own conversions
		// inside generic bodies still canonicalize pointers to the value
		// index; for pointer-only implementers such holders are accepted
		// through the legacy index too (values of T cannot implement the
		// interface, so the legacy index can only be a pointer). Dual-form
		// types reserve the canonical index for their values. The error
		// lane keeps the legacy canonicalized boxing throughout.
		if name := t.ptrBoxName(p); name != "" && !isErrorType(st) {
			// when the value form also satisfies the interface it owns the
			// canonical index, so pointer cases test the wrapper only
			valueForm := false
			if it, iok := st.Underlying().(*types.Interface); iok {
				switch e := p.Elem().(type) {
				case *types.Named:
					valueForm = types.Implements(e, it)
				case *types.Basic:
					valueForm = types.Implements(e, it)
				}
			}
			if valueForm {
				return t.tix(subj, st) + " == typeof[" + name + "]().idx"
			}
			return "(" + t.tix(subj, st) + " == typeof[" + name + "]().idx || " + t.tix(subj, st) + " == typeof[" + t.vType(p.Elem()) + "]().idx)"
		}
		return t.tix(subj, st) + " == typeof[" + t.vType(p.Elem()) + "]().idx"
	}
	if at, ok := ct.(*types.Array); ok {
		return t.tix(subj, st) + " == typeof[" + t.arrBoxName(at) + "]().idx"
	}
	if it, ok := ct.Underlying().(*types.Interface); ok {
		if it.Empty() {
			return "!(" + t.ifaceTest(subj, st, nil) + ")"
		}
		return t.ifaceHelper(st, ct, it) + "_is(" + subj + ")"
	}
	vt := t.vType(ct)
	if vt == "rune" {
		vt = "i32" // rune values box as i32
	}
	// reference types (&go2v.PMap...) box under their value index
	vt = strings.TrimPrefix(vt, "&")
	return t.tix(subj, st) + " == typeof[" + vt + "]().idx"
}

// ifaceExtract renders subj converted to ct (after ifaceTest succeeded).
func (t *pkgT) ifaceExtract(subj string, st, ct types.Type) string {
	t.imports["go2v"] = true
	sv := t.vType(st)
	if box, ok := t.errBoxOf(ct); ok && isErrorType(st) {
		return "go2v.unbox2[" + sv + ", " + box + "](" + subj + ").v"
	}
	if tp, ok := ct.(*types.TypeParam); ok && sv == "go2v.Any" {
		return "go2v.any_as[" + t.vType(tp) + "](" + subj + ")"
	}
	if p, ok := ct.(*types.Pointer); ok {
		if name := t.ptrBoxName(p); name != "" && !isErrorType(st) {
			// prefer the wrapper; fall back to V's canonicalized boxing
			// (values converted inside generic bodies)
			elem := t.vType(p.Elem())
			return "if " + t.tix(subj, st) + " == typeof[" + name + "]().idx { go2v.unbox2[" + sv + ", " + name + "](" + subj + ").p } else { go2v.unref2[" + sv + ", " + elem + "](" + subj + ") }"
		}
		return "go2v.unref2[" + sv + ", " + t.vType(p.Elem()) + "](" + subj + ")"
	}
	if at, ok := ct.(*types.Array); ok {
		return "go2v.unbox2[" + sv + ", " + t.arrBoxName(at) + "](" + subj + ").v"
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
	if t.vType(ct) == "rune" {
		return "rune(go2v.unbox2[" + sv + ", i32](" + subj + "))"
	}
	cv := t.vType(ct)
	i := strings.Index(cv, "][")
	bad := (i >= 0 && i+2 < len(cv) && cv[i+2] >= '0' && cv[i+2] <= '9') || (strings.HasPrefix(cv, "map[") && strings.Count(cv, "[") > 1)
	if bad && sv == "go2v.Any" {
		// V misparses a second generic argument like [][2]T or
		// map[K]G[A]: a one-argument wrapper parses
		t.imports["go2v"] = true
		return "go2v.unbox_from[" + cv + "](" + subj + ")"
	}
	if strings.HasPrefix(cv, "fn ") && strings.HasSuffix(cv, ")") {
		// `[A, fn (T)]`: V wants a return type before `]` (one type
		// argument parses)
		if sv == "go2v.Any" {
			t.imports["go2v"] = true
			return "go2v.unbox_from[" + cv + "](" + subj + ")"
		}
		if !hasTypeParam(ct) {
			cv = t.elemType(ct)
		}
	}
	if strings.HasPrefix(cv, "&") {
		// a reference type (&go2v.PMap...) is held by its pointer
		return "go2v.unref2[" + sv + ", " + cv[1:] + "](" + subj + ")"
	}
	return "go2v.unbox2[" + sv + ", " + cv + "](" + subj + ")"
}

// shimIfaceAs: interface conversions a shim answers for its unexported
// implementers ("srcPath.Name>dstPath.Name" -> V function returning a 0/1
// element array).
var shimIfaceAs = map[string]string{
	"net/http.ResponseWriter>net/http.Hijacker": "go_net_http.shim_as_hijacker",
	"net/http.ResponseWriter>net/http.Flusher":  "go_net_http.shim_as_flusher",
}

// typeKey names a named type as "pkgPath.Name" ("" otherwise).
func typeKey(tt types.Type) string {
	if n, ok := types.Unalias(tt).(*types.Named); ok && n.Obj().Pkg() != nil {
		return n.Obj().Pkg().Path() + "." + n.Obj().Name()
	}
	return ""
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
	if f, ok := shimIfaceAs[typeKey(st)+">"+typeKey(ct)]; ok {
		// the shim's own (unexported) implementer
		t.imports[strings.Split(f, ".")[0]] = true
		isBody.WriteString("\tif " + f + "(x).len > 0 {\n\t\treturn true\n\t}\n")
		conv.WriteString("\tr0 := " + f + "(x)\n\tif r0.len > 0 {\n\t\treturn r0[0]\n\t}\n")
	}
	for i, nt := range ts {
		var c types.Type = nt
		if ptr[i] {
			c = types.NewPointer(nt)
		}
		cond := t.ifaceTest("x", st, c)
		isBody.WriteString("\tif " + cond + " {\n\t\treturn true\n\t}\n")
		extract := t.ifaceExtract("x", st, c)
		if ptr[i] {
			// the extracted pointer re-boxes into the target interface,
			// keeping pointer holders distinguishable there too
			if p, ok := c.(*types.Pointer); ok {
				if name := t.ptrBoxName(p); name != "" {
					extract = "unsafe { " + name + "{p: " + extract + "} }"
				}
			}
		}
		if isErrorType(ct) && !ptr[i] {
			// non-struct error types live in IError through their ErrBox
			conv.WriteString(fmt.Sprintf("\tif %s {\n\t\treturn %s\n\t}\n", cond, t.toError(extract, c)))
			continue
		}
		if k := typeKey(ct); k == "io/fs.FileInfo" || k == "io/fs.DirEntry" {
			// mapped onto go2v structs: build one from the methods
			pre, v := t.fsInfoBuild("fiv_", c, strings.TrimPrefix(k, "io/fs."), "fmt_")
			conv.WriteString(fmt.Sprintf("\tif %s {\n\t\tfiv_ := %s\n", cond, extract))
			for _, l := range pre {
				conv.WriteString("\t\t" + l + "\n")
			}
			conv.WriteString("\t\treturn " + v + "\n\t}\n")
			continue
		}
		conv.WriteString(fmt.Sprintf("\tif %s {\n\t\treturn %s(%s)\n\t}\n", cond, iv, extract))
	}
	if isErrorType(ct) && isEmptyIface(st) {
		// V builtin error values (error('...')).
		isBody.WriteString("\tif go2v.is_error(x) {\n\t\treturn true\n\t}\n")
		conv.WriteString("\tif go2v.is_error(x) {\n\t\treturn go2v.to_error(x)\n\t}\n")
	}
	zero := t.zeroValue(ct)
	hooks := ""
	if t.registerIfaceHooks(name, st, ct, it) {
		// implementers in packages this module cannot import register
		// converters from their own module init
		// (__global names are program-wide: qualify by module)
		g := name + "_hooks_" + t.vpkg.VMod
		// hooks return a 0/1-element array: ?IError would read as a Result
		hooks = fmt.Sprintf("__global %s []fn (%s) []%s\n\npub fn %s_register(f fn (%s) []%s) {\n\t%s << f\n}\n\n", g, sv, iv, name, sv, iv, g)
		isBody.WriteString(fmt.Sprintf("\tfor f in %s {\n\t\tif f(x).len > 0 {\n\t\t\treturn true\n\t\t}\n\t}\n", g))
		conv.WriteString(fmt.Sprintf("\tfor f in %s {\n\t\tr := f(x)\n\t\tif r.len > 0 {\n\t\t\treturn r[0]\n\t\t}\n\t}\n", g))
	}
	t.helpers[name] = hooks + fmt.Sprintf("fn %s_is(x %s) bool {\n%s\treturn false\n}\n\nfn %s_to(x %s) %s {\n%s\treturn %s\n}\n", name, sv, isBody.String(), name, sv, iv, conv.String(), zero)
	return name
}

// ifaceHook asks a downstream package to register, with the upstream
// interface-assertion helper name, a converter for its own implementers.
type ifaceHook struct {
	owner  *pkgT
	helper string
	st, ct types.Type
	it     *types.Interface
}

// registerIfaceHooks queues hooks in translated packages that import this
// one (so it cannot name their types) and implement it. Reports whether
// any were queued.
func (t *pkgT) registerIfaceHooks(name string, st, ct types.Type, it *types.Interface) bool {
	if _, named := ct.(*types.Named); !named && interfaceTParams(it) != "" {
		return false // generic anonymous interfaces render per module
	}
	if _, named := st.(*types.Named); !named && !isEmptyIface(st) {
		return false
	}
	vis := t.visiblePkgs()
	any := false
	for _, pk := range t.prog.Pkgs {
		if pk.Mode != modeTranslate || vis[pk.Types] {
			continue
		}
		dt := t.prog.tOf[pk.Types]
		if dt == nil || !dt.visiblePkgs()[t.pkg] || len(dt.implementersIn(pk, it)) == 0 {
			continue
		}
		dt.ifaceHooks = append(dt.ifaceHooks, ifaceHook{owner: t, helper: name, st: st, ct: ct, it: it})
		any = true
	}
	return any
}

// implementersIn lists the named types of pk (including unexported ones)
// whose value or pointer implements it; pointer forms are *types.Pointer.
func (t *pkgT) implementersIn(pk *Package, it *types.Interface) []types.Type {
	var out []types.Type
	sc := pk.Types.Scope()
	for _, n := range sc.Names() {
		tn, ok := sc.Lookup(n).(*types.TypeName)
		if !ok || tn.IsAlias() || types.IsInterface(tn.Type()) {
			continue
		}
		named, ok := tn.Type().(*types.Named)
		if !ok || named.TypeParams().Len() > 0 || skipFuncs[pk.Path+"."+tn.Name()] {
			continue
		}
		if _, isFn := named.Underlying().(*types.Signature); isFn {
			continue
		}
		if implementsV(named, it) {
			out = append(out, named)
		}
		if implementsV(types.NewPointer(named), it) {
			out = append(out, types.NewPointer(named))
		}
	}
	return out
}

// ifaceHookInits renders the module-init registrations queued by
// registerIfaceHooks, adding one converter helper per hook.
func (t *pkgT) ifaceHookInits() []string {
	var lines []string
	for i, h := range t.ifaceHooks {
		sv, iv := t.vType(h.st), t.vType(h.ct)
		if _, named := h.ct.(*types.Named); !named {
			// an anonymous interface is the owner module's AnonN
			iv = t.modRef(h.owner.pkg) + "." + h.owner.vType(h.ct)
		}
		fn := fmt.Sprintf("go2v_iface_hook_%d", i+1)
		var body strings.Builder
		for _, c := range t.implementersIn(t.vpkg, h.it) {
			extract := t.ifaceExtract("x", h.st, c)
			if p, ok := c.(*types.Pointer); ok {
				if bn := t.ptrBoxName(p); bn != "" {
					extract = "unsafe { " + bn + "{p: " + extract + "} }"
				}
			}
			conv := iv + "(" + extract + ")"
			if _, isPtr := c.(*types.Pointer); isErrorType(h.ct) && !isPtr {
				// non-struct error types live in IError through their ErrBox
				conv = t.toError(extract, c)
			}
			body.WriteString(fmt.Sprintf("\tif %s {\n\t\treturn [%s]\n\t}\n", t.ifaceTest("x", h.st, c), conv))
		}
		t.addHelper(fn, fmt.Sprintf("fn %s(x %s) []%s {\n%s\treturn []%s{}\n}\n", fn, sv, iv, body.String(), iv))
		lines = append(lines, h.owner.vpkg.VMod+"."+h.helper+"_register("+fn+")")
	}
	return lines
}

// emitIfaceSwitch translates a type switch as an if-chain of type-index
// tests (see the package comment above).
func (t *pkgT) emitIfaceSwitch(s *ast.TypeSwitchStmt, x ast.Expr, bind *ast.Ident) {
	st := t.typeOf(x)
	subj := t.tmp("ts")
	t.p("%s := %s", subj, t.expr(x))
	var closeWrap func()
	if switchHasBreak(s.Body) {
		closeWrap = t.openBreakWrapper(s.Body)
	}
	var def *ast.CaseClause
	first := true
	// Wrapped pointer conversions give T values and *T pointers distinct
	// type indexes, so mixed `case T` / `case *T` switches are exact.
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
		t.p("%s %s {", kw, joinBalanced(conds, " || "))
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
	if closeWrap != nil {
		closeWrap()
	}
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
		if pk := t.prog.pkgOf(p); pk == nil || pk.Mode != modeTranslate {
			// a shim's Go imports never reach the V output
			return
		}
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
	var b, ptrCases strings.Builder
	b.WriteString("\tif ta != " + t.tix("b", it) + " {\n\t\treturn false\n\t}\n")
	b.WriteString("\tif " + t.ifaceTest("a", it, nil) + " {\n\t\treturn true\n\t}\n")
	if iv == "go2v.OsSignal" {
		// os.Signal values are shim syscall.Signal numbers
		b.WriteString("\tif a.go2v_signal_num() == b.go2v_signal_num() {\n\t\treturn true\n\t}\n")
	}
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
			// pointer holders compare by pointer identity. go2v_pptr_<I>
			// unwraps wrapped holders and falls back to go2v.ikey for V's
			// canonicalized holders (pointers converted inside generic
			// bodies), so mixed forms compare correctly too. Cases are
			// emitted after the value cases, which own the canonical index
			// for dual-form types.
			box := t.ptrBoxName(types.NewPointer(nt))
			if box == "" {
				continue
			}
			pp := t.pptrHelper(it)
			cond := "ta == typeof[" + box + "]().idx"
			if !types.Implements(nt, iface) {
				cond = t.ifaceTest("a", it, types.NewPointer(nt))
			}
			if pp == "" {
				// any: never V's == on the interface (V 0.5.3 emits broken C
				// for it once a map or generic instance was boxed in any)
				ptrCases.WriteString("\tif " + cond + " {\n\t\treturn go2v.iface_id(a) == go2v.iface_id(b)\n\t}\n")
				continue
			}
			ptrCases.WriteString("\tif " + cond + " {\n\t\treturn " + pp + "(a) == " + pp + "(b)\n\t}\n")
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
	b.WriteString(ptrCases.String())
	b.WriteString("\treturn go2v.ikey(a) == go2v.ikey(b)\n")
	// read a's type index once: each arm would otherwise call V's
	// type_idx lookup again (thousands of arms for any in big programs)
	body := strings.NewReplacer("go2v.any_tix(a)", "ta", "a.type_idx()", "ta").Replace(b.String())
	t.helpers[name] = "fn " + name + "(a " + iv + ", b " + iv + ") bool {\n\tta := " + t.tix("a", it) + "\n" + body + "}\n"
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

// implementsV is types.Implements minus methods V boxes cannot forward:
// those promoted from template-mapped std types (bytes.Buffer embeds).
func implementsV(t types.Type, it *types.Interface) bool {
	if !types.Implements(t, it) {
		return false
	}
	ms := types.NewMethodSet(t)
	for i := 0; i < it.NumMethods(); i++ {
		sel := ms.Lookup(it.Method(i).Pkg(), it.Method(i).Name())
		if sel == nil || len(sel.Index()) < 2 {
			continue
		}
		recv := sel.Obj().(*types.Func).Type().(*types.Signature).Recv()
		if rn, ok := derefType(recv.Type()).(*types.Named); ok && rn.Obj().Pkg() != nil {
			if _, mapped := stdTypes[rn.Obj().Pkg().Path()+"."+rn.Obj().Name()]; mapped {
				return false
			}
		}
	}
	return true
}

// regAnyEqs registers Go == for this package's comparable types boxed as
// any by value (go2v.any_key_eq, used for context keys): V's own == on an
// interface breaks in C once a map or generic instance was boxed into it.
func (t *pkgT) regAnyEqs() {
	anyT := types.NewInterfaceType(nil, nil)
	sc := t.pkg.Scope()
	for _, n := range sc.Names() {
		tn, ok := sc.Lookup(n).(*types.TypeName)
		if !ok || tn.IsAlias() || types.IsInterface(tn.Type()) || skipFuncs[t.pkg.Path()+"."+n] {
			continue
		}
		named, ok := tn.Type().(*types.Named)
		if !ok || named.TypeParams().Len() > 0 || t.prog.boxedTypes()[tn]&1 == 0 || t.prog.mentionsPruned(named) {
			continue
		}
		switch u := named.Underlying().(type) {
		case *types.Basic:
		case *types.Struct:
			if !goComparableStruct(u, 0) || t.prog.mentionsPruned(u) {
				continue
			}
		default:
			continue
		}
		vt := t.vType(named)
		t.imports["go2v"] = true
		t.addHelper("aeq_"+vt, "const go2v_aeq_"+strings.ToLower(mangle(vt))+" = go2v.reg_any_eq(go2v.iface_typ(go2v.Any("+t.zeroValue(named)+")), fn (a go2v.Any, b go2v.Any) bool {\n\treturn "+t.ifaceExtract("a", anyT, named)+" == "+t.ifaceExtract("b", anyT, named)+"\n})\n")
	}
}

// structMentionsIface reports whether a struct (through nested struct and
// array fields) holds an interface. V 0.5.3 lowers == on such a struct
// inline over every boxed implementer of each interface, recursing through
// their fields: one `id == other` on jsonrpc2.ID{value any} grew to ~180k
// cases and OOM-killed picoclaw's build.
func structMentionsIface(tt types.Type, depth int) bool {
	if depth > 8 {
		return false
	}
	switch u := tt.Underlying().(type) {
	case *types.Interface:
		return true
	case *types.Array:
		return structMentionsIface(u.Elem(), depth+1)
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if structMentionsIface(u.Field(i).Type(), depth+1) {
				return true
			}
		}
	}
	return false
}

// structCompare renders Go == / != on struct values that hold interfaces
// as a field-wise helper (go2v_seq_<T>) using the interface/error helpers.
func (t *pkgT) structCompare(x *ast.BinaryExpr, lt, rt types.Type) (string, bool) {
	if lt == nil || rt == nil || !types.Identical(lt, rt) {
		return "", false
	}
	if _, ok := lt.Underlying().(*types.Struct); !ok {
		return "", false
	}
	if _, tp := lt.(*types.TypeParam); tp {
		return "", false
	}
	if !structMentionsIface(lt, 0) || hasTypeParam(lt) {
		return "", false
	}
	name := t.valueEqHelper(lt)
	if name == "" {
		return "", false
	}
	s := name + "(" + t.valueExpr(x.X, lt, false) + ", " + t.valueExpr(x.Y, lt, false) + ")"
	if x.Op == token.NEQ {
		s = "!" + s
	}
	return s, true
}

// valueEq renders Go == of two V values a and b of Go type tt.
func (t *pkgT) valueEq(tt types.Type, a, b string, depth int) string {
	switch u := tt.Underlying().(type) {
	case *types.Interface:
		if isErrorType(tt) && t.vType(tt) == "IError" {
			t.imports["go2v"] = true
			return "go2v.ierr_eq(" + a + ", " + b + ")"
		}
		return t.ifaceEqHelper(tt) + "(" + a + ", " + b + ")"
	case *types.Struct:
		if depth < 8 && structMentionsIface(tt, 0) {
			if h := t.valueEqHelper(tt); h != "" {
				return h + "(" + a + ", " + b + ")"
			}
		}
	case *types.Array:
		if depth < 8 && structMentionsIface(u.Elem(), 0) {
			return "go2v_all_eq_" + t.arrEqHelper(u) + "(" + a + ", " + b + ")"
		}
	}
	return "(" + a + " == " + b + ")"
}

func (t *pkgT) arrEqHelper(u *types.Array) string {
	m := mangle(t.vType(u))
	name := "go2v_all_eq_" + m
	if _, done := t.helpers[name]; done {
		return m
	}
	t.addHelper(name, "")
	vt := t.vType(u)
	t.helpers[name] = "fn " + name + "(a " + vt + ", b " + vt + ") bool {\n\tfor i in 0 .. a.len {\n\t\tif !" + t.valueEq(u.Elem(), "a[i]", "b[i]", 1) + " {\n\t\t\treturn false\n\t\t}\n\t}\n\treturn true\n}\n"
	return m
}

// valueEqHelper emits go2v_seq_<T> comparing a struct field by field.
func (t *pkgT) valueEqHelper(tt types.Type) string {
	st, ok := tt.Underlying().(*types.Struct)
	if !ok {
		return ""
	}
	vt := t.vType(tt)
	if vt == "" || strings.HasPrefix(vt, "struct ") {
		return ""
	}
	name := "go2v_seq_" + mangle(vt)
	if _, done := t.helpers[name]; done {
		return name
	}
	if hasTypeParam(tt) {
		return ""
	}
	for i := 0; i < st.NumFields(); i++ {
		if hasTypeParam(st.Field(i).Type()) {
			return ""
		}
	}
	t.addHelper(name, "")
	var conds []string
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if f.Name() == "_" {
			continue
		}
		fn := t.objName(f)
		if f.Embedded() {
			fn = t.embedFieldName(f)
		}
		conds = append(conds, t.valueEq(f.Type(), "a."+fn, "b."+fn, 1))
	}
	body := "true"
	if len(conds) > 0 {
		body = strings.Join(conds, " && ")
	}
	t.helpers[name] = "fn " + name + "(a " + vt + ", b " + vt + ") bool {\n\treturn " + body + "\n}\n"
	return name
}

// hasGoString reports whether tt has a Go String() string method.
func hasGoString(tt types.Type) bool {
	ms := types.NewMethodSet(tt)
	for i := 0; i < ms.Len(); i++ {
		if f, ok := ms.At(i).Obj().(*types.Func); ok && isStringMethod(f) {
			return true
		}
	}
	return false
}
