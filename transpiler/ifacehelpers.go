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
	t.helpers[key] = fmt.Sprintf("fn %s %s %s {\n%s}\n", recv, t.objName(m), "("+strings.Join(ps, ", ")+")"+t.resultString(sig), body)
}
