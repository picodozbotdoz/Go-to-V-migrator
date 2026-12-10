package transpiler

import (
	"fmt"
	"go/ast"
	"go/types"
	"strings"
)

// Method promotion through embedded pointer fields.
//
// V has no pointer embedding: an embedded field always holds the value, and
// assigning &T to it copies the pointee, which breaks Go's shared-mutation
// semantics. emitStructFields therefore emits embedded *T fields as plain
// reference fields, and this file generates explicit forwarding methods on
// the outer struct for every method in Go's promoted method set (V promotes
// nothing through a plain field). Forwarders dereference the field, so a
// boxed copy - which shares the reference - still mutates the common target.

const fwdRecv = "r0_" // forwarder receiver name; params shadowed to p<i>_

// Pointer wrappers ("boxes").
//
// V reports the value type index for interface values holding either a T
// value or a &T pointer, so the two forms were indistinguishable: type
// switches dropped `case T` next to `case *T`, %T guessed *T, and mixed
// == compared field-wise. Converting pointers now boxes them in a
// generated wrapper (Go2vPtrBox_W{p: &w}) with forwarding methods for the
// full method set of *W, giving each form its own type index while
// preserving dispatch and mutation. Fixed arrays cannot be boxed by V at
// all ("cannot cast a fixed array"), so they convert through Go2vArrBox.
// Wrapper declarations live in the pointee's OWNING package so the type
// index is program-wide (see emitAll/assemble in transpiler.go).

// ptrBoxName returns the qualified V name of the generated pointer wrapper
// for p (*T), emitting the declaration into T's owning package. It returns
// "" when pointers of this type keep the legacy representation: shim or
// mapped pointees, interfaces, errors, type parameters, and basic types
// (no owning package: their boxes are per converting package).
func (t *pkgT) ptrBoxName(p *types.Pointer) string {
	el := types.Unalias(p.Elem())
	if b, ok := el.(*types.Basic); ok && b.Kind() != types.UnsafePointer {
		// basic pointees have no owning package: the box is declared in
		// the converting package (cross-package *basic switches in other
		// packages keep the legacy representation)
		vn := basicV(b)
		name := "Go2vPtrBox" + vn
		key := "pbox_" + name + "|" + t.pkg.Path()
		if _, done := t.helpers[key]; done {
			return name
		}
		t.addHelper(key, "")
		t.hoisted = append(t.hoisted, "pub struct "+name+" {\npub mut:\n\tp &"+vn+" = unsafe { nil }\n}\n")
		t.regPtrBox(name)
		return name
	}
	if st, ok := el.(*types.Struct); ok && st.NumFields() > 0 && !hasEmbedded(st) {
		// *struct{...}: like basics, boxed per converting package (the
		// hoisted AnonN is named per package), so reflect sees a pointer
		// (toml.Decode(text, &struct{...}{}))
		vn := t.vType(el)
		if strings.ContainsAny(vn, ".[ ") {
			return ""
		}
		name := "Go2vPtrBox" + vn
		key := "pbox_" + name + "|" + t.pkg.Path()
		if _, done := t.helpers[key]; done {
			return name
		}
		t.addHelper(key, "")
		t.hoisted = append(t.hoisted, "pub struct "+name+" {\npub mut:\n\tp &"+vn+" = unsafe { nil }\n}\n")
		t.regPtrBox(name)
		return name
	}
	if _, pm := t.isPMap(el); pm {
		if _, named := el.(*types.Named); !named {
			// *map[K]V of a PMap-lowered map is &&go2v.PMap, which V's
			// interfaces flatten to the map itself (toml.Decode(s, &m)
			// then sees a non-pointer): box the pointer like *struct{...}
			vn := t.vType(el)
			name := "Go2vPtrBox" + mangle(vn)
			key := "pbox_" + name + "|" + t.pkg.Path()
			if _, done := t.helpers[key]; done {
				return name
			}
			t.addHelper(key, "")
			t.imports["go2v"] = true
			t.hoisted = append(t.hoisted, "pub struct "+name+" {\npub mut:\n\tp &"+vn+" = unsafe { nil }\n}\n")
			t.regPtrBox(name)
			t.regPtrBox(name)
			return name
		}
	}
	nt, ok := el.(*types.Named)
	if !ok || isErrorType(el) || types.IsInterface(el) {
		return ""
	}
	if _, pm := t.isPMap(nt); pm {
		// methods of PMap-lowered named maps are free functions: the
		// legacy representation is kept
		return ""
	}
	if nt.Obj().Pkg() != nil && skipFuncs[nt.Obj().Pkg().Path()+"."+nt.Obj().Name()] {
		return "" // left out of translation
	}
	if t.vType(el) == "strings.Builder" {
		// *bytes.Buffer / *strings.Builder: V cannot hold its array alias
		// in interfaces that get compared (alias == on arrays)
		t.imports["go2v"] = true
		return "go2v.Go2vPtrBoxBuilder"
	}
	if nt.TypeArgs().Len() == 0 && nt.TypeParams().Len() > 0 {
		// uninstantiated generic origin: no concrete wrapper
		return ""
	}
	if opk := nt.Obj().Pkg(); opk == nil || nt.Obj().Parent() == nil || nt.Obj().Parent() != opk.Scope() {
		// hoisted anonymous types (AnonN, generated PMaps) are named per
		// package context, so a wrapper name cannot be canonical; they keep
		// the legacy representation
		return ""
	}
	if _, prenamed := t.nm.names[nt.Obj()]; !prenamed {
		// not named by assignPackage (created lazily during emission, e.g.
		// PMap instantiations): names would differ per computing package
		return ""
	}
	opk := nt.Obj().Pkg()
	if opk == nil || !t.translatedPkg(opk) {
		return ""
	}
	// t.objName resolves through the shared program namer (types are
	// prenamed by assignPackage), so local is identical in every computing
	// package and unique per owner module (Error_ vs Error__ stay distinct
	// under mangleUpper, unlike under snake-cased mangle)
	// t.objName resolves through the shared program namer (types are
	// prenamed by assignPackage), so local is identical in every computing
	// package and unique per owner module (Error_ vs Error__ stay distinct,
	// unlike under snake-cased mangle). The box name keeps only letters,
	// digits and underscores of local: type arguments render as [int] etc.
	local := t.objName(nt.Obj()) + t.typeArgs(nt)
	var sb strings.Builder
	for _, r := range local {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' {
			sb.WriteRune(r)
		}
	}
	name := "Go2vPtrBox" + sb.String()
	key := "pbox_" + name + "|" + opk.Path()
	owner := t
	local2 := local
	inRequester := false
	if opk != t.pkg {
		if t.typeArgsFrom(nt, opk) {
			// a generic instance over this package's types: the owner
			// may not import us (cycle), so the box lives here
			inRequester = true
			local2 = t.vType(nt)
			key = "pbox_" + name + "|" + t.pkg.Path() + "|req"
		} else {
			name = t.modRef(opk) + "." + name
			if ot := t.prog.pkgTOf(opk); ot != nil {
				owner = ot
			}
		}
	}
	local = local2
	// a box of a generic instance over type parameters (ServerRequest[T]
	// inside a generic function) is itself generic
	gen := ""
	if hasTypeParam(nt) {
		var tps []string
		seen := map[string]bool{}
		var walk func(types.Type)
		walk = func(x types.Type) {
			switch y := x.(type) {
			case *types.TypeParam:
				if n := tpName(y); !seen[n] {
					seen[n] = true
					tps = append(tps, n)
				}
			case *types.Pointer:
				walk(y.Elem())
			case *types.Slice:
				walk(y.Elem())
			case *types.Map:
				walk(y.Key())
				walk(y.Elem())
			case *types.Named:
				for i := 0; i < y.TypeArgs().Len(); i++ {
					walk(y.TypeArgs().At(i))
				}
			}
		}
		walk(nt)
		gen = "[" + strings.Join(tps, ", ") + "]"
	}
	if _, done := owner.helpers[key]; done {
		return name + gen
	}
	owner.addHelper(key, "")
	var b strings.Builder
	b.WriteString("pub struct " + stripMod(name) + gen + " {\npub mut:\n\tp &" + local + " = unsafe { nil }\n}\n")
	if gen == "" {
		owner.regPtrBox(stripMod(name))
	}
	// forward the full method set of *W, including methods promoted
	// through embedded fields, so the wrapper satisfies every interface
	// *W satisfies
	ms := types.NewMethodSet(types.NewPointer(nt))
	// Go's Unpack and a promoted unpack are one V name: keep the shallowest
	minDepth := map[string]int{}
	for i := 0; i < ms.Len(); i++ {
		vn := owner.objName(ms.At(i).Obj())
		if d, ok := minDepth[vn]; !ok || len(ms.At(i).Index()) < d {
			minDepth[vn] = len(ms.At(i).Index())
		}
	}
	for i := 0; i < ms.Len(); i++ {
		sel := ms.At(i)
		m, ok := sel.Obj().(*types.Func)
		if !ok {
			continue
		}
		if len(sel.Index()) > minDepth[owner.objName(m)] {
			continue
		}
		if inRequester && !m.Exported() {
			continue
		}
		if mpk := m.Pkg(); mpk != nil && !m.Exported() && mpk != opk && !t.translatedPkg(mpk) {
			continue // unexported methods of shim/mapped interfaces (reflect.Type.uncommon)
		}
		if mpk := m.Pkg(); mpk != nil && mpk != opk && !m.Exported() && !types.IsInterface(m.Type().(*types.Signature).Recv().Type()) && !t.translatedPkg(mpk) {
			continue // unexported foreign methods cannot be named (translated ones are pub in V)
		}
		if owner.skippedPromoted(nt, m, sel.Index()) {
			continue // excluded by skipFuncs: absent from the V type too
		}
		if owner.shimIfaceLacks(m) {
			continue // not declared by the shim interface
		}
		mappedPromo := false
		if rn, ok := derefType(m.Type().(*types.Signature).Recv().Type()).(*types.Named); ok && rn.Obj().Pkg() != nil && rn.Obj().Pkg() != opk {
			if _, mapped := stdTypes[rn.Obj().Pkg().Path()+"."+rn.Obj().Name()]; mapped {
				if fwdMappedBodies[t.stdMethodKey(m)] == "" {
					continue // promoted from a template-mapped type (bytes.Buffer)
				}
				mappedPromo = true // the struct has a forwarder (fwdMappedBodies)
			}
		}
		sig := m.Type().(*types.Signature)
		params, args, pre, fok := owner.forwardParams(sig, "b", m)
		if !fok {
			continue // method signatures referencing unmapped types
		}
		mut := owner.forwardMut(m)
		recv := "(b " + stripMod(name) + gen + ")"
		if mut {
			recv = "(mut b " + stripMod(name) + gen + ")"
		}
		// embedding path from W to the method's receiver
		path := []string{"b.p"}
		lastPtr := false
		var cur types.Type = nt
		broken := false
		for _, d := range sel.Index()[:len(sel.Index())-1] {
			st2, sok := cur.Underlying().(*types.Struct)
			if !sok || d >= st2.NumFields() {
				broken = true
				break
			}
			f := st2.Field(d)
			if !owner.translatedPkg(f.Pkg()) && len(path) > 1 {
				break // promoted inside a shim struct: declared on it
			}
			path = append(path, owner.objName(f))
			cur = f.Type()
			lastPtr = false
			if p2, pok := cur.(*types.Pointer); pok {
				cur = p2.Elem()
				lastPtr = true
			}
		}
		if broken {
			continue
		}
		if mappedPromo {
			// inline the struct forwarder's template (fwdMappedBodies)
			path[0] = "bp_"
			val := strings.Join(path, ".")
			if lastPtr {
				val = "(*" + val + ")"
			}
			body := strings.ReplaceAll(strings.ReplaceAll(fwdMappedBodies[owner.stdMethodKey(m)], "$r", strings.Join(path, ".")), "$v", val)
			for i, a := range splitArgs(args) {
				body = strings.ReplaceAll(body, fmt.Sprintf("$%d", i), strings.TrimPrefix(a, "mut "))
			}
			// immutable receiver: satisfies mut and immutable interface
			// methods alike; mutation goes through the pointer
			b.WriteString("fn (b " + stripMod(name) + gen + ") " + owner.objName(m) + "(" + params + ")" + owner.resultString(sig) + " {\n\tmut bp_ := unsafe { b.p }\n" + strings.Join(pre, "\n") + "\n\t" + body + "\n}\n")
			if isStringMethod(m) {
				b.WriteString("fn (b " + stripMod(name) + gen + ") go2v_stringer() {}\n")
			}
			continue
		}
		ret := ""
		if sig.Results().Len() > 0 {
			ret = "return "
		}
		// an immutable receiver satisfies both mut and immutable interface
		// methods; mutation (also of value fields along the path, b.p.cmd)
		// goes through the pointer
		recv = "(b " + stripMod(name) + gen + ")"
		body := "\tmut bp_ := unsafe { b.p }\n"
		path[0] = "bp_"
		for _, s := range pre {
			body += s + "\n"
		}
		body += "\t" + ret + owner.fwdCall(path, m, args) + "\n"
		b.WriteString("fn " + recv + " " + owner.objName(m) + "(" + params + ")" + owner.resultString(sig) + " {\n" + body + "}\n")
		if isStringMethod(m) {
			b.WriteString("fn (b " + stripMod(name) + gen + ") go2v_stringer() {}\n")
		}
	}
	if types.Implements(types.NewPointer(nt), types.Universe.Lookup("error").Type().Underlying().(*types.Interface)) {
		// the wrapper stands in for the pointer in IError too
		b.WriteString("fn (b " + stripMod(name) + gen + ") code() int {\n\treturn 0\n}\n")
		if !hasGoString(types.NewPointer(nt)) {
			// explicit str() (see go2vWrapErr): avoids V 0.5.3's per-implementer walk
			b.WriteString("fn (b " + stripMod(name) + gen + ") str() string {\n\treturn b.msg()\n}\n")
		}
	}
	owner.hoisted = append(owner.hoisted, b.String())
	return name + gen
}

// stripMod drops a module qualifier from a generated box name for use
// inside its owning module.
func stripMod(name string) string {
	if i := strings.LastIndex(name, "."); i >= 0 {
		return name[i+1:]
	}
	return name
}

// qualifiedBox qualifies a generated declaration name for use from the
// current package when the declaration was emitted into another package.
func (t *pkgT) qualifiedBox(name string, owner *pkgT) string {
	if owner == nil || owner.pkg == t.pkg {
		return name
	}
	return t.modRef(owner.pkg) + "." + name
}

// pptrHelper returns the name of a generated %p helper for interface type
// tt: pointer holders unwrap their wrapper (the wrapped pointer is the
// printed address), everything else keeps go2v.ikey identity.
func (t *pkgT) pptrHelper(tt types.Type) string {
	tt = types.Unalias(tt)
	iface, ok := tt.Underlying().(*types.Interface)
	if !ok || iface.Empty() {
		// the empty interface has every type as implementer; %p on such
		// holders keeps go2v.ikey identity (documented limitation)
		return ""
	}
	name := "go2v_pptr_" + mangle(t.vType(tt))
	if _, done := t.helpers[name]; done {
		return name
	}
	t.imports["go2v"] = true
	t.addHelper(name, "")
	iv := t.vType(tt)
	var b strings.Builder
	implementers, ptrs := t.implementerTypes(iface)
	for i, nt := range implementers {
		if !ptrs[i] {
			continue
		}
		box := t.ptrBoxName(types.NewPointer(nt))
		if box == "" {
			continue
		}
		b.WriteString("\tif " + t.tix("x", tt) + " == typeof[" + box + "]().idx {\n\t\treturn unsafe { voidptr(go2v.unbox2[" + iv + ", " + box + "](x).p) }\n\t}\n")
	}
	b.WriteString("\treturn go2v.ikey(x)\n")
	t.helpers[name] = "fn " + name + "(x " + iv + ") voidptr {\n" + b.String() + "}\n"
	return name
}

// forwardParams renders the parameter list of sig (mirroring paramList's
// copy/mut forms) and the matching argument list, renaming any parameter
// that collides with recvName. The returned prelude statements rebind
// mutable reference parameters to fresh locals (see below). ok is false
// when a parameter or result type is not nameable in V (e.g. types of
// mapped-only packages), which callers treat as "skip this method".
// forwardParams renders the parameter list of a forwarder for m. The
// method is passed so a parameter the method's own V signature declares mut
// to satisfy a shim interface is declared mut by the forwarder too.
func (t *pkgT) forwardParams(sig *types.Signature, recvName string, m *types.Func) (string, string, []string, bool) {
	var ps, as, pre []string
	taken := map[string]bool{}
	arg := ""
	for i := 0; i < sig.Params().Len(); i++ {
		v := sig.Params().At(i)
		if !t.typeNameable(v.Type()) {
			return "", "", nil, false
		}
		variadic := sig.Variadic() && i == sig.Params().Len()-1
		ty := t.paramVType(v.Type())
		if variadic {
			ty = "..." + t.variadicElemV(v.Type().(*types.Slice).Elem(), true)
		}
		// positional names: Go's may shadow modules the helpers file
		// imports (html, session, tools), and a and A both snake to a
		nm := fmt.Sprintf("p%d_", i)
		mut := ""
		switch {
		case m != nil && t.shimIfaceMutParam(m, i):
			// the method implements a shim interface whose V signature
			// declares this parameter mut (io.Reader.Read); a forwarder
			// must match it to keep satisfying the interface
			mut = "mut "
		case t.copyParm[v.Origin()]:
			// the method reassigns a copy; forwarding by value preserves
			// its V contract, so no mut anywhere
		case t.mutParam[v.Origin()]:
			// the method takes the pointee by mutable value: deref
			// pointer parameter types and mark both form and argument
			_, declPtr := v.Origin().Type().(*types.Pointer) // not a type param bound to a pointer
			if p, pok := v.Type().(*types.Pointer); pok && declPtr && !variadic {
				ty = t.vType(p.Elem())
			}
			mut = "mut "
		}
		if mut != "" && strings.HasPrefix(ty, "&") && !variadic {
			// V 0.5.2 rejects a forwarder passing its own `mut x &T`
			// parameter on as `mut x` (it compares the arg as &T against
			// the callee's &&T), while the same call from a local
			// variable compiles; rebinding to a fresh mutable local keeps
			// the aliasing - the callee mutates the same pointee.
			cp := nm + "cp"
			for taken[cp] {
				cp = "c" + cp
			}
			taken[cp] = true
			pre = append(pre, "\tmut "+cp+" := "+nm)
			arg = mut + cp
		} else {
			arg = mut + nm
		}
		if m != nil && mut == "" && !variadic && erasableTP(v.Type()) && t.prog.erasedTPMethod(m.Name()) {
			// generic interface method parameter erased to voidptr
			// (erasedTPParam): load the typed value back
			ty = "voidptr"
			arg = "go2v.load_as(" + nm + ", " + t.typedDummy(v.Type()) + ")"
			t.imports["go2v"] = true
		}
		taken[nm] = true
		if variadic {
			as = append(as, "..."+arg)
		} else {
			as = append(as, arg)
		}
		ps = append(ps, mut+nm+" "+ty)
	}
	for i := 0; i < sig.Results().Len(); i++ {
		if !t.typeNameable(sig.Results().At(i).Type()) {
			return "", "", nil, false
		}
	}
	return strings.Join(ps, ", "), strings.Join(as, ", "), pre, true
}

// typeNameable reports whether every named type inside tt can be rendered
// in V: translated and shim packages are fine, mapped packages only when
// they have a hand-written V mapping for the type (e.g. strings.Builder).
func (t *pkgT) typeNameable(tt types.Type) bool {
	switch x := tt.(type) {
	case *types.Named:
		if x.Obj().Pkg() == nil {
			return true
		}
		pp := t.prog.pkgOf(x.Obj().Pkg())
		if pp == nil {
			return false
		}
		// shim types render as their module-qualified name (go_io.Writer),
		// so a forwarder may name them like any translated type
		if pp.Mode == modeTranslate || pp.Mode == modeShim {
			return true
		}
		if _, mapped := stdTypes[x.Obj().Pkg().Path()+"."+x.Obj().Name()]; mapped {
			return true
		}
		return false
	case *types.Pointer:
		return t.typeNameable(x.Elem())
	case *types.Slice:
		return t.typeNameable(x.Elem())
	case *types.Array:
		return t.typeNameable(x.Elem())
	case *types.Map:
		return t.typeNameable(x.Key()) && t.typeNameable(x.Elem())
	case *types.Chan:
		return t.typeNameable(x.Elem())
	case *types.Signature:
		for i := 0; i < x.Params().Len(); i++ {
			if !t.typeNameable(x.Params().At(i).Type()) {
				return false
			}
		}
		for i := 0; i < x.Results().Len(); i++ {
			if !t.typeNameable(x.Results().At(i).Type()) {
				return false
			}
		}
		return true
	}
	return true
}

// arrBoxName returns the qualified V name of the generated fixed-array box
// for tt, declaring it in the current package, or "" for slices.
func (t *pkgT) arrBoxName(tt *types.Array) string {
	name := "Go2vArrBox" + mangle(t.vType(tt))
	key := "arrbox_" + name
	if _, done := t.helpers[key]; done {
		return name
	}
	t.addHelper(key, "")
	t.hoisted = append(t.hoisted, "pub struct "+name+" {\npub mut:\n\tv "+t.vType(tt)+"\n}\n")
	return name
}

// boxWrap renders the boxed conversion of expression s of pointer or fixed
// array type st, or "" when st converts directly. The literal is wrapped in
// unsafe{} when s itself contains none: V refuses storing references to
// possibly-stack objects in heap structs outside unsafe blocks, but rejects
// nested unsafe blocks, and go2v already places unsafe{} around exactly the
// aliasing sub-expressions that need it.
func (t *pkgT) boxWrap(st types.Type, s string) string {
	var inner string
	switch x := st.(type) {
	case *types.Pointer:
		if name := t.ptrBoxName(x); name != "" {
			// The box literal must sit in unsafe{} (V refuses storing
			// possibly-stack references outside), but V heap-allocates an
			// address-taken local only for &x outside unsafe - inside
			// unsafe{} the pointee stays on the stack and the box outlives
			// it. Bind the pointer in a hoisted statement first; V's
			// address-taken analysis then moves the pointee to the heap and
			// every later use of the local hits the same cell.
			// (struct locals too: `t2 := *t; return I(&t2)` otherwise
			// returns a box over a dead stack slot)
			if strings.HasPrefix(s, "&") {
				tmp := t.tmp("pbx")
				t.pre = append(t.pre, "mut "+tmp+" := "+s)
				s = tmp
			}
			inner = name + "{p: " + s + "}"
		}
	case *types.Array:
		inner = t.arrBoxName(x) + "{v: " + s + "}"
	}
	if inner == "" {
		return ""
	}
	if strings.Contains(s, "unsafe {") {
		return inner
	}
	return "unsafe { " + inner + " }"
}

// ifaceTemplate is a hoisted generic anonymous interface (the anonymous
// constraint of a generic function). Later anonymous interfaces that match
// its shape with the type parameters substituted become instantiations of
// it instead of fresh declarations V cannot convert to.
type ifaceTemplate struct {
	name string             // V name, e.g. Anon1
	tt   *types.Interface   // the generic constraint interface
	tps  []*types.TypeParam // parameters in interfaceTParams order
}

// matchIfaceTemplate finds a hoisted generic anonymous interface whose
// shape matches u with its type parameters substituted, returning the V
// type name of the instantiation (Anon1[int]) when one matches.
func (t *pkgT) matchIfaceTemplate(u *types.Interface) string {
	for _, tpl := range t.anonTpl {
		binds := map[*types.TypeParam]types.Type{}
		if !unifyIface(tpl.tt, u, binds) {
			continue
		}
		var args []string
		okSoFar := true
		for _, tp := range tpl.tps {
			b, ok := binds[tp]
			if !ok {
				okSoFar = false
				break
			}
			args = append(args, t.vType(b))
		}
		if okSoFar {
			return tpl.name + "[" + strings.Join(args, ", ") + "]"
		}
	}
	return ""
}

// unifyIface reports whether candidate u has the same method set shape as
// the template interface, binding the template's type parameters to the
// candidate's concrete types.
func unifyIface(tpl, u *types.Interface, binds map[*types.TypeParam]types.Type) bool {
	if tpl.NumMethods() != u.NumMethods() {
		return false
	}
	byName := map[string]*types.Func{}
	for i := 0; i < u.NumMethods(); i++ {
		m := u.Method(i)
		byName[m.Name()] = m
	}
	for i := 0; i < tpl.NumMethods(); i++ {
		mt := tpl.Method(i)
		mu, ok := byName[mt.Name()]
		if !ok {
			return false
		}
		if !unifySig(mt.Type().(*types.Signature), mu.Type().(*types.Signature), binds) {
			return false
		}
	}
	return true
}

func unifySig(a, b *types.Signature, binds map[*types.TypeParam]types.Type) bool {
	if a.Params().Len() != b.Params().Len() || a.Results().Len() != b.Results().Len() || a.Variadic() != b.Variadic() {
		return false
	}
	for i := 0; i < a.Params().Len(); i++ {
		if !unifyType(a.Params().At(i).Type(), b.Params().At(i).Type(), binds) {
			return false
		}
	}
	for i := 0; i < a.Results().Len(); i++ {
		if !unifyType(a.Results().At(i).Type(), b.Results().At(i).Type(), binds) {
			return false
		}
	}
	return true
}

func unifyType(a, b types.Type, binds map[*types.TypeParam]types.Type) bool {
	if ap, ok := a.(*types.TypeParam); ok {
		if bound, done := binds[ap]; done {
			return types.Identical(bound, b)
		}
		binds[ap] = b
		return true
	}
	if types.Identical(a, b) {
		return true
	}
	switch av := a.(type) {
	case *types.Pointer:
		bv, ok := b.(*types.Pointer)
		return ok && unifyType(av.Elem(), bv.Elem(), binds)
	case *types.Slice:
		bv, ok := b.(*types.Slice)
		return ok && unifyType(av.Elem(), bv.Elem(), binds)
	case *types.Array:
		bv, ok := b.(*types.Array)
		return ok && av.Len() == bv.Len() && unifyType(av.Elem(), bv.Elem(), binds)
	case *types.Map:
		bv, ok := b.(*types.Map)
		return ok && unifyType(av.Key(), bv.Key(), binds) && unifyType(av.Elem(), bv.Elem(), binds)
	case *types.Chan:
		bv, ok := b.(*types.Chan)
		return ok && av.Dir() == bv.Dir() && unifyType(av.Elem(), bv.Elem(), binds)
	case *types.Signature:
		bv, ok := b.(*types.Signature)
		return ok && unifySig(av, bv, binds)
	}
	return false
}

// embeddedPath returns the V field path of a promoted field selection, or
// nil when the single-level rendering applies. Embeddings in packages
// without translated sources (shims and mapped std packages) flatten their
// structs by hand, so promoted fields already exist at the top level there.
func (t *pkgT) embeddedPath(sel *types.Selection) []string {
	idx := sel.Index()
	if len(idx) < 2 {
		return nil
	}
	cur := sel.Recv()
	if p, ok := cur.(*types.Pointer); ok {
		cur = p.Elem()
	}
	var segs []string
	lastPtr := false
	for d := 0; d < len(idx)-1; d++ {
		st, ok := cur.Underlying().(*types.Struct)
		if !ok || idx[d] >= st.NumFields() {
			return nil
		}
		f := st.Field(idx[d])
		if !t.translatedPkg(f.Pkg()) {
			return nil
		}
		if nt, ok := f.Type().(*types.Named); ok && f.Embedded() && nt.TypeArgs().Len() > 0 {
			return nil // V 0.5.3 mangles a generic embed's C member name: use promotion
		}
		segs = append(segs, t.objName(f))
		cur = f.Type()
		lastPtr = false
		if p, ok := cur.(*types.Pointer); ok {
			cur = p.Elem()
			lastPtr = true
		}
	}
	if f, ok := sel.Obj().(*types.Var); ok && !t.translatedPkg(f.Pkg()) && !lastPtr {
		return nil
	}
	return segs
}

// translatedPkg reports whether pkg's V sources are generated from Go
// source (nil package or shim/mapped packages report false).
func (t *pkgT) translatedPkg(pk *types.Package) bool {
	if pk == nil {
		return false
	}
	pp := t.prog.pkgOf(pk)
	return pp != nil && pp.Mode == modeTranslate
}

// embedForwardersNeeded reports whether the struct has embedded fields that
// are pointers (the only case needing generated forwarders).
func embedForwardersNeeded(st *types.Struct) bool {
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if f.Embedded() {
			if isRefEmbed(f.Type()) {
				return true
			}
		}
	}
	return false
}

// emitEmbedForwarders generates the forwarding methods Go promotes into
// nt's value method set through embedded pointer fields. Called while
// emitting nt's declaration; the methods are appended to the hoisted
// declarations so they land in the helpers file.
func (t *pkgT) emitEmbedForwarders(nt *types.Named) {
	t.emitShimMarkerForwarders(nt)
	st, ok := nt.Underlying().(*types.Struct)
	if !ok || nt.TypeParams().Len() > 0 || !embedForwardersNeeded(st) {
		return
	}
	vms := types.NewMethodSet(nt)
	ms := types.NewMethodSet(types.NewPointer(nt))
	for i := 0; i < ms.Len(); i++ {
		sel := ms.At(i)
		idx := sel.Index()
		if len(idx) < 2 {
			continue // declared on nt itself: no promotion involved
		}
		m, ok := sel.Obj().(*types.Func)
		if !ok {
			continue
		}
		if vms.Lookup(m.Pkg(), m.Name()) == nil {
			// pointer-only: forwarded for embedded named maps (PMap
			// methods are free functions), e.g. (*Meta).SetMeta
			if _, isPM := t.pmapMethodFunc(m); !isPM {
				continue
			}
		}
		if m.Pkg() != nil && m.Pkg() != t.pkg && !m.Exported() && !types.IsInterface(m.Type().(*types.Signature).Recv().Type()) && !t.translatedPkg(m.Pkg()) {
			continue // foreign unexported methods cannot be named (translated ones are pub in V)
		}
		if m.Pkg() != nil && !m.Exported() && !t.translatedPkg(m.Pkg()) {
			continue // unexported methods of shim/mapped interfaces (reflect.Type.uncommon)
		}
		if t.skippedPromoted(nt, m, idx) {
			continue // the base was skipped; do not forward to a missing fn
		}
		if t.shimIfaceLacks(m) {
			continue // not declared by the shim interface
		}
		// walk the embedding path; forward only when it crosses an
		// embedded pointer field (plain and interface embeds keep V's
		// native promotion, which is value-exact for them)
		crossed := false
		var cur types.Type = nt
		for d := 0; d < len(idx)-1; d++ {
			st2, ok := cur.Underlying().(*types.Struct)
			if !ok || idx[d] >= st2.NumFields() {
				crossed = false
				break
			}
			f := st2.Field(idx[d])
			if !t.translatedPkg(f.Pkg()) {
				// shim/mapped structs keep their hand-written layout: a
				// method promoted inside a shim struct (net.UnixConn.Read
				// via its unexported conn) is declared on the shim struct
				// itself, so the path stops there
				if d > 0 && crossed {
					idx = append(append([]int{}, idx[:d]...), idx[len(idx)-1])
					break
				}
				crossed = false
				break
			}
			if f.Embedded() {
				if isRefEmbed(f.Type()) {
					crossed = true
				}
			}
			cur = f.Type()
			if p, ok := cur.(*types.Pointer); ok {
				cur = p.Elem()
			}
			if _, ok := cur.(*types.Named); !ok {
				crossed = false
				break
			}
		}
		if !crossed {
			continue
		}
		clash := false
		for j := 0; j < nt.NumMethods(); j++ {
			if own := nt.Method(j); own.Name() != m.Name() && t.objName(own) == t.objName(m) {
				clash = true // Text vs text: one V name; the own method wins
			}
		}
		if clash {
			continue
		}
		t.emitOneForwarder(nt, m, idx)
	}
}

// emitOneForwarder emits one forwarding method on nt for promoted method m.
func (t *pkgT) emitOneForwarder(nt *types.Named, m *types.Func, idx []int) {
	t.emitForwarder(t.vType(nt), nt, m, idx)
}

// emitAnonForwarders gives a hoisted anonymous struct the methods promoted
// from its embedded interface and pointer fields (struct{ io.Writer }{w}
// hides w's other methods; V does not promote through those fields).
func (t *pkgT) emitAnonForwarders(vt string, st *types.Struct) {
	if !embedForwardersNeeded(st) {
		return
	}
	ms := types.NewMethodSet(types.NewPointer(st))
	for i := 0; i < ms.Len(); i++ {
		sel := ms.At(i)
		idx := sel.Index()
		m, ok := sel.Obj().(*types.Func)
		if !ok || len(idx) != 2 || !isRefEmbed(st.Field(idx[0]).Type()) {
			continue
		}
		if m.Pkg() != nil && !m.Exported() && !t.translatedPkg(m.Pkg()) {
			continue
		}
		if t.skippedStdMethod(m) || t.shimIfaceLacks(m) {
			continue
		}
		if strings.HasPrefix(t.stdMethodKey(m), "bytes.Buffer.") && fwdMappedBodies[t.stdMethodKey(m)] == "" {
			continue // no V form for this promoted std method
		}
		t.emitForwarder(vt, st, m, idx)
	}
}

func (t *pkgT) emitForwarder(vt string, nt types.Type, m *types.Func, idx []int) {
	if k := t.stdMethodKey(m); strings.HasPrefix(k, "bytes.Buffer.") && fwdMappedBodies[k] == "" {
		return // no V form for this promoted bytes.Buffer method
	}
	key := "fwd_" + vt + "_" + t.objName(m)
	if _, done := t.helpers[key]; done {
		return
	}
	t.addHelper(key, "")
	sig := m.Type().(*types.Signature)
	params, args, pre, ok := t.forwardParams(sig, fwdRecv, m)
	if !ok {
		return // method signatures referencing unmapped types
	}
	mut := t.forwardMut(m)
	// the receiver form follows the forwarded method's mutability
	recv := fmt.Sprintf("(%s %s)", fwdRecv, vt)
	if mut {
		recv = fmt.Sprintf("(mut %s %s)", fwdRecv, vt)
	}
	// the embedding path to the promoted method, re-checked defensively
	path := []string{fwdRecv}
	lastPtr := false
	var cur types.Type = nt
	for _, d := range idx[:len(idx)-1] {
		st2, ok2 := cur.Underlying().(*types.Struct)
		if !ok2 || d >= st2.NumFields() {
			return
		}
		f := st2.Field(d)
		path = append(path, t.objName(f))
		cur = f.Type()
		lastPtr = false
		if p, okp := cur.(*types.Pointer); okp {
			cur = p.Elem()
			lastPtr = true
		}
	}
	if strings.HasPrefix(t.stdMethodKey(m), "bytes.Buffer.") {
		if tpl := fwdMappedBodies[t.stdMethodKey(m)]; tpl != "" {
			val := strings.Join(path, ".")
			if lastPtr {
				val = "(*" + val + ")"
			}
			body := strings.ReplaceAll(strings.ReplaceAll(tpl, "$r", strings.Join(path, ".")), "$v", val)
			for i, a := range splitArgs(args) {
				body = strings.ReplaceAll(body, fmt.Sprintf("$%d", i), strings.TrimPrefix(a, "mut "))
			}
			pub := ""
			if m.Exported() {
				pub = "pub "
			}
			t.helpers[key] = fmt.Sprintf("%sfn (mut %s %s) %s(%s)%s {\n\t%s\n}\n", pub, fwdRecv, vt, t.objName(m), params, t.resultString(sig), body)
			return
		}
	}
	t.fwdLastPtr = lastPtr
	call := t.fwdCall(path, m, args)
	t.fwdLastPtr = false
	ret := ""
	if sig.Results().Len() > 0 {
		ret = "return "
	}
	body := ""
	for _, s := range pre {
		body += s + "\n"
	}
	body += "\t" + ret + call + "\n"
	pub := ""
	if m.Exported() || types.IsInterface(m.Type().(*types.Signature).Recv().Type()) {
		pub = "pub "
	}
	t.helpers[key] = fmt.Sprintf("%sfn %s %s %s {\n%s}\n", pub, recv, t.objName(m), "("+params+")"+t.resultString(sig), body)
	if isStringMethod(m) {
		// promoted String: mark like a declared one (see stringerOnly)
		t.helpers[key] += "pub fn (_ " + vt + ") go2v_stringer() {}\n"
	}
}

// forwardMut reports whether a forwarder for m needs a mut receiver: m has
// one, or m is a method of an interface (shim interfaces declare theirs mut).
func (t *pkgT) forwardMut(m *types.Func) bool {
	if t.mutRecvMethods[m.Origin()] {
		return true
	}
	sig := m.Type().(*types.Signature)
	if sig.Recv() != nil && types.IsInterface(sig.Recv().Type()) {
		return t.stdMethodMut(m) || t.ifaceMethodMut(m)
	}
	if _, isPM := t.pmapMethodFunc(m); isPM {
		_, isPtr := sig.Recv().Type().(*types.Pointer)
		return isPtr // writes the embedded map field
	}
	if sig.Recv() != nil && m.Pkg() != nil {
		// a hand-written shim method declared `mut` (exec.Cmd.combined_output)
		if rn, ok := derefType(sig.Recv().Type()).(*types.Named); ok && rn.Obj().Pkg() != nil {
			if vt, mapped := stdTypes[rn.Obj().Pkg().Path()+"."+rn.Obj().Name()]; mapped {
				// mapped onto a go2v type (os.File -> go2v.File)
				if mod, tn, ok := strings.Cut(strings.TrimPrefix(vt, "&"), "."); ok && mod == "go2v" && shimMutMethods("go2v")[tn+"."+t.objName(m)] {
					return true
				}
			} else if pk := t.prog.pkgOf(m.Pkg()); pk != nil && pk.Mode == modeShim {
				if shimMutMethods(pk.VMod)[t.objName(rn.Obj())+"."+t.objName(m)] {
					return true
				}
			}
		}
	}
	return false
}

// typeArgsFrom reports whether nt is a generic instance whose type
// arguments name a translated package other than opk (V modules may not
// import each other in a cycle).
func (t *pkgT) typeArgsFrom(nt *types.Named, opk *types.Package) bool {
	found := false
	var walk func(tt types.Type, depth int)
	walk = func(tt types.Type, depth int) {
		if found || depth > 8 || tt == nil {
			return
		}
		switch x := tt.(type) {
		case *types.Named:
			if p := x.Obj().Pkg(); p != nil && p != opk && t.translatedPkg(p) && !t.stdPkg(p) {
				found = true
				return
			}
			for i := 0; i < x.TypeArgs().Len(); i++ {
				walk(x.TypeArgs().At(i), depth+1)
			}
		case *types.Pointer:
			walk(x.Elem(), depth+1)
		case *types.Slice:
			walk(x.Elem(), depth+1)
		case *types.Array:
			walk(x.Elem(), depth+1)
		case *types.Map:
			walk(x.Key(), depth+1)
			walk(x.Elem(), depth+1)
		}
	}
	for i := 0; i < nt.TypeArgs().Len(); i++ {
		walk(nt.TypeArgs().At(i), 0)
	}
	return found
}

// emitShimMarkerForwarders forwards the V-only marker methods (go2v_*) of
// shim interfaces embedded directly in nt (reflect.Type's go2v_rtype), so
// nt still implements the interface in V.
func (t *pkgT) emitShimMarkerForwarders(nt *types.Named) {
	st, ok := nt.Underlying().(*types.Struct)
	if !ok {
		return
	}
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		in, ok := f.Type().(*types.Named)
		if !f.Embedded() || !ok || !types.IsInterface(in) || in.Obj().Pkg() == nil {
			continue
		}
		pk := t.prog.pkgOf(in.Obj().Pkg())
		if pk == nil || pk.Mode != modeShim {
			continue
		}
		key := pk.VMod + "." + in.Obj().Name()
		shimIfaceMethodMut(pk.VMod, in.Obj().Name(), "")
		for name, line := range shimIfaceLines[key] {
			if !strings.HasPrefix(name, "go2v_") || !strings.HasPrefix(line, name+"() ") {
				continue
			}
			res := strings.TrimSpace(strings.TrimPrefix(line, name+"()"))
			base := strings.TrimLeft(res, "&")
			if base != "" && base[0] >= 'A' && base[0] <= 'Z' && !strings.Contains(base, ".") {
				res = res[:len(res)-len(base)] + pk.VMod + "." + base
			}
			hk := "fwd_" + t.vType(nt) + "_" + name
			if _, done := t.helpers[hk]; done {
				continue
			}
			t.imports[pk.VMod] = true
			t.addHelper(hk, fmt.Sprintf("pub fn (%s %s) %s() %s {\n\treturn %s.%s.%s()\n}\n", fwdRecv, t.vType(nt), name, res, fwdRecv, t.objName(f), name))
		}
	}
}

// fwdCall renders the forwarded call of promoted method m through the
// embedding path: methods of named PMap types are free functions.
func (t *pkgT) fwdCall(path []string, m *types.Func, args string) string {
	fname, isPM := t.pmapMethodFunc(m)
	if !isPM {
		if tpl := t.stdMethodTemplate(m); tpl != "" {
			val := strings.Join(path, ".")
			if t.fwdLastPtr {
				val = "(*" + val + ")"
			}
			out := strings.ReplaceAll(strings.ReplaceAll(tpl, "$r", strings.Join(path, ".")), "$v", val)
			as := splitArgs(args)
			for i := len(as) - 1; i >= 0; i-- {
				a := as[i]
				if strings.Contains(tpl, "go_io.copy_(") && !strings.Contains(tpl, fmt.Sprintf("mut $%d", i)) {
					a = strings.TrimPrefix(strings.TrimSpace(a), "mut ") // the template decides
				}
				out = strings.ReplaceAll(out, fmt.Sprintf("$%d", i), a)
			}
			if !strings.Contains(out, "$") {
				return out
			}
		}
		return strings.Join(path, ".") + "." + t.objName(m) + "(" + args + ")"
	}
	if m.Pkg() != t.pkg {
		fname = t.modRef(m.Pkg()) + "." + fname
	}
	r := strings.Join(path, ".")
	if _, isPtr := m.Type().(*types.Signature).Recv().Type().(*types.Pointer); isPtr {
		r = "&" + r
	}
	if args != "" {
		r += ", " + args
	}
	return fname + "(" + r + ")"
}

// stdMethodTemplate returns the stdMethods template of a std method m.
func (t *pkgT) stdMethodTemplate(m *types.Func) string {
	sig, ok := m.Type().(*types.Signature)
	if !ok || sig.Recv() == nil || m.Pkg() == nil {
		return ""
	}
	n, ok := derefType(sig.Recv().Type()).(*types.Named)
	if !ok {
		return ""
	}
	return stdMethods[m.Pkg().Path()+"."+n.Obj().Name()+"."+m.Name()]
}

// splitArgs splits a rendered argument list at top-level commas.
func splitArgs(args string) []string {
	if strings.TrimSpace(args) == "" {
		return nil
	}
	var out []string
	depth, start := 0, 0
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				out = append(out, strings.TrimSpace(args[start:i]))
				start = i + 1
			}
		}
	}
	return append(out, strings.TrimSpace(args[start:]))
}

// stdMethodKey is "pkg/path.Type.Method" for a method of a named std type.
func (t *pkgT) stdMethodKey(m *types.Func) string {
	sig, ok := m.Type().(*types.Signature)
	if !ok || sig.Recv() == nil || m.Pkg() == nil {
		return ""
	}
	n, ok := derefType(sig.Recv().Type()).(*types.Named)
	if !ok {
		return ""
	}
	return m.Pkg().Path() + "." + n.Obj().Name() + "." + m.Name()
}

// fwdMappedBodies are forwarder bodies for methods promoted from embedded
// mapped std types (struct{ *bytes.Buffer }); $r is the embedded field,
// $v its value form, $N the parameters. Other promoted methods of mapped
// types get no forwarder.
var fwdMappedBodies = map[string]string{
	"bytes.Buffer.Len":         "return $r.len",
	"bytes.Buffer.Cap":         "return $r.cap",
	"bytes.Buffer.Available":   "return $r.cap - $r.len",
	"bytes.Buffer.Bytes":       "return $v[0..$v.len]",
	"bytes.Buffer.String":      "return $r.bytestr()",
	"bytes.Buffer.Reset":       "$r.clear()",
	"bytes.Buffer.ReadByte":    "return go_bytes.builder_read_byte(mut $v)",
	"bytes.Buffer.Read":        "return go_bytes.builder_read(mut $v, mut $0)",
	"bytes.Buffer.Next":        "return go_bytes.builder_next(mut $v, $0)",
	"bytes.Buffer.ReadBytes":   "return go_bytes.builder_read_bytes(mut $v, $0)",
	"bytes.Buffer.ReadString":  "return go_bytes.builder_read_string(mut $v, $0)",
	"bytes.Buffer.Write":       "return $r.write($0)",
	"bytes.Buffer.WriteString": "$r.write_string($0)\n\treturn $0.len",
	"bytes.Buffer.WriteByte":   "$r.write_u8($0)",
	"bytes.Buffer.WriteTo":     "return go_bytes.builder_write_to(mut $v, $0)",
	"bytes.Buffer.ReadFrom":    "return go_bytes.builder_read_from(mut $v, $0)",
}

// erasedTPMethod: some generic interface of the program declares a method
// of this name with a parameter mentioning its type parameters. V copies
// such parameter types of a generic interface shallowly, so every instance
// sees the first instance's types (RowIter[T].Iter(func(T) bool)); go2v
// declares those parameters voidptr and passes heap copies (go2v.dup).
func (p *Program) erasedTPMethod(name string) bool {
	if p.erasedTP == nil {
		p.erasedTP = map[string]bool{}
		for _, pk := range p.Pkgs {
			if pk.Types == nil {
				continue
			}
			sc := pk.Types.Scope()
			for _, n := range sc.Names() {
				tn, ok := sc.Lookup(n).(*types.TypeName)
				if !ok {
					continue
				}
				nt, ok := tn.Type().(*types.Named)
				if !ok || nt.TypeParams().Len() == 0 {
					continue
				}
				it, ok := nt.Underlying().(*types.Interface)
				if !ok {
					continue
				}
				for i := 0; i < it.NumMethods(); i++ {
					sig := it.Method(i).Type().(*types.Signature)
					for j := 0; j < sig.Params().Len(); j++ {
						if erasableTP(sig.Params().At(j).Type()) {
							p.erasedTP[it.Method(i).Name()] = true
						}
					}
				}
			}
		}
	}
	return p.erasedTP[name]
}

// erasedTPArg: argument i of call c goes to an erased generic interface
// parameter (see erasedTPMethod).
func (t *pkgT) erasedTPArg(c *ast.CallExpr, i int) bool {
	f := calleeFunc(t.info, c)
	if f == nil {
		return false
	}
	sig := f.Type().(*types.Signature)
	if sig.Recv() == nil || !types.IsInterface(sig.Recv().Type()) {
		return false
	}
	nt, ok := types.Unalias(derefType(sig.Recv().Type())).(*types.Named)
	if !ok || (nt.TypeArgs().Len() == 0 && nt.TypeParams().Len() == 0) {
		return false
	}
	osig := f.Origin().Type().(*types.Signature)
	if i >= osig.Params().Len() || (osig.Variadic() && i >= osig.Params().Len()-1) {
		return false
	}
	return erasableTP(osig.Params().At(i).Type())
}

// erasableTP: a fn-typed parameter mentioning type parameters (the case
// V's shallow copy breaks; other type-param parameters keep their types).
func erasableTP(tt types.Type) bool {
	_, isSig := tt.Underlying().(*types.Signature)
	return isSig && hasTypeParam(tt)
}

// typedDummy is a V expression of type tt used only for its type
// (go2v.load_as): a panicking closure for fn types, else the zero value.
func (t *pkgT) typedDummy(tt types.Type) string {
	if sig, ok := tt.Underlying().(*types.Signature); ok {
		var ps []string
		for i := 0; i < sig.Params().Len(); i++ {
			ps = append(ps, "_ "+t.paramVType(sig.Params().At(i).Type()))
		}
		gen := ""
		if tps := typeParamNames(tt); len(tps) > 0 {
			gen = "[" + strings.Join(dedupe(tps), ", ") + "] "
		}
		return "fn " + gen + "(" + strings.Join(ps, ", ") + ")" + t.resultString(sig) + " { panic('') }"
	}
	return t.zeroValue(tt)
}

// skippedPromoted is skippedStdMethod for a method promoted to nt along
// the embedding path idx. A method promoted inside a shim struct from an
// unexported part (net.UnixConn.Read via its conn) is looked up on the
// exported shim struct the path enters, which declares it itself.
func (t *pkgT) skippedPromoted(nt types.Type, m *types.Func, idx []int) bool {
	var cur types.Type = nt
	for d := 0; d < len(idx)-1; d++ {
		st, ok := cur.Underlying().(*types.Struct)
		if !ok || idx[d] >= st.NumFields() {
			break
		}
		f := st.Field(idx[d])
		if !t.translatedPkg(f.Pkg()) {
			if n, ok := types.Unalias(cur).(*types.Named); ok && d > 0 {
				if pk := t.prog.pkgOf(n.Obj().Pkg()); pk != nil && pk.Mode == modeShim {
					return !shimHasMethod(pk.VMod, stripMod(t.vType(n)), t.objName(m))
				}
			}
			break
		}
		cur = derefType(f.Type())
	}
	return t.skippedStdMethod(m)
}

func hasEmbedded(st *types.Struct) bool {
	for i := 0; i < st.NumFields(); i++ {
		if st.Field(i).Embedded() {
			return true
		}
	}
	return false
}

// regPtrBox registers pointer box `name` (declared in t's module) with
// go2v at startup: go2v.iface_id recognizes boxes by their interface type
// tag (V 0.5.3 cannot call type_name() on a comptime-loop field).
func (t *pkgT) regPtrBox(name string) {
	t.imports["go2v"] = true
	t.addHelper("pbreg_"+name, "const go2v_pbreg_"+strings.ToLower(name)+" = go2v.reg_ptrbox(go2v.iface_typ(go2v.Any("+name+"{})))\n")
}
