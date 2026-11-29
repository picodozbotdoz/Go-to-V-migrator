package transpiler

import (
	"fmt"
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
	for d := 0; d < len(idx)-1; d++ {
		st, ok := cur.Underlying().(*types.Struct)
		if !ok || idx[d] >= st.NumFields() {
			return nil
		}
		f := st.Field(idx[d])
		if !t.translatedPkg(f.Pkg()) {
			return nil
		}
		segs = append(segs, t.objName(f))
		cur = f.Type()
		if p, ok := cur.(*types.Pointer); ok {
			cur = p.Elem()
		}
	}
	if f, ok := sel.Obj().(*types.Var); ok && !t.translatedPkg(f.Pkg()) {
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
			if _, ok := f.Type().(*types.Pointer); ok {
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
	st, ok := nt.Underlying().(*types.Struct)
	if !ok || nt.TypeParams().Len() > 0 || !embedForwardersNeeded(st) {
		return
	}
	ms := types.NewMethodSet(nt)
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
		if m.Pkg() != nil && m.Pkg() != t.pkg && !m.Exported() {
			continue // foreign unexported methods cannot be named
		}
		if t.skippedStdMethod(m) {
			continue // the base was skipped; do not forward to a missing fn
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
				// shim/mapped structs keep their hand-written layout
				crossed = false
				break
			}
			if f.Embedded() {
				if _, isPtr := f.Type().(*types.Pointer); isPtr {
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
		t.emitOneForwarder(nt, m, idx)
	}
}

// emitOneForwarder emits one forwarding method on nt for promoted method m.
func (t *pkgT) emitOneForwarder(nt *types.Named, m *types.Func, idx []int) {
	key := "fwd_" + t.vType(nt) + "_" + t.objName(m)
	if _, done := t.helpers[key]; done {
		return
	}
	t.addHelper(key, "")
	sig := m.Type().(*types.Signature)
	mut := t.mutRecvMethods[m.Origin()]
	// the receiver form follows the forwarded method's mutability
	recv := fmt.Sprintf("(%s %s)", fwdRecv, t.vType(nt))
	if mut {
		recv = fmt.Sprintf("(mut %s %s)", fwdRecv, t.vType(nt))
	}
	// parameters, mirroring sigString2 naming; shadowed params renamed
	var ps, as []string
	for i := 0; i < sig.Params().Len(); i++ {
		v := sig.Params().At(i)
		ty := t.vType(v.Type())
		if sig.Variadic() && i == sig.Params().Len()-1 {
			ty = "..." + t.vType(v.Type().(*types.Slice).Elem())
		}
		nm := ""
		if v.Name() != "" && v.Name() != "_" {
			nm = safeIdent(snake(v.Name()))
		}
		if nm == "" || nm == fwdRecv {
			nm = fmt.Sprintf("p%d_", i)
		}
		pmut := t.mutParam[v] || t.shimIfaceMutParam(m, i)
		if pmut {
			nm = "mut " + nm
		}
		if sig.Variadic() && i == sig.Params().Len()-1 {
			as = append(as, "..."+nm)
		} else {
			as = append(as, nm)
		}
		ps = append(ps, nm+" "+ty)
	}
	// the embedding path to the promoted method
	path := []string{fwdRecv}
	var cur types.Type = nt
	for _, d := range idx[:len(idx)-1] {
		st2 := cur.Underlying().(*types.Struct)
		f := st2.Field(d)
		path = append(path, t.objName(f))
		cur = f.Type()
		if p, ok := cur.(*types.Pointer); ok {
			cur = p.Elem()
		}
	}
	call := strings.Join(path, ".") + "." + t.objName(m) + "(" + strings.Join(as, ", ") + ")"
	ret := ""
	if sig.Results().Len() > 0 {
		ret = "return "
	}
	body := "\t" + ret + call + "\n"
	pub := ""
	if m.Exported() {
		pub = "pub "
	}
	t.helpers[key] = fmt.Sprintf("%sfn %s %s %s {\n%s}\n", pub, recv, t.objName(m), "("+strings.Join(ps, ", ")+")"+t.resultString(sig), body)
}
