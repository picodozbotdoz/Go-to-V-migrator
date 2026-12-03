package transpiler

import (
	"fmt"
	"go/ast"
	"go/types"
	"sort"
	"strings"
)

// Monomorphized generic closures. V checks a generic closure (and the
// generic functions only it calls) for the first instance of the enclosing
// function alone: later instances miss struct declarations, $if branches
// and interface casts. A generic closure whose enclosing declaration has a
// known, small set of instances is emitted as one concrete closure per
// instance, selected at run time by typeof[T]().idx. The concrete closures
// still list the type parameters: V drops the enclosing function's generic
// context after checking a non-generic closure in it ($if T is X does the
// same), so they stay generic in form with fully concrete bodies.

// monoIndex maps generic declarations (origin *types.Func or generic
// *types.TypeName) to the type-argument lists they are instantiated with,
// and type parameters to the declaration that owns them.
type monoIndex struct {
	insts map[types.Object][][]types.Type
	owner map[*types.TypeParam]types.Object
}

func (p *Program) monoIdx() *monoIndex {
	if p.mono != nil {
		return p.mono
	}
	m := &monoIndex{insts: map[types.Object][][]types.Type{}, owner: map[*types.TypeParam]types.Object{}}
	p.mono = m
	var paths []string
	for path := range p.byPath {
		paths = append(paths, path)
	}
	sort.Strings(paths)
	for _, path := range paths {
		pk := p.byPath[path]
		if pk.Info == nil {
			continue
		}
		for _, id := range sortedInstanceIDs(pk.Info) {
			inst := pk.Info.Instances[id]
			obj := pk.Info.Uses[id]
			if obj == nil {
				obj = pk.Info.Defs[id]
			}
			if f, ok := obj.(*types.Func); ok {
				obj = f.Origin()
			}
			if obj == nil || inst.TypeArgs == nil {
				continue
			}
			var args []types.Type
			for i := 0; i < inst.TypeArgs.Len(); i++ {
				args = append(args, inst.TypeArgs.At(i))
			}
			m.insts[obj] = append(m.insts[obj], args)
		}
		for _, obj := range pk.Info.Defs {
			switch o := obj.(type) {
			case *types.Func:
				sig := o.Type().(*types.Signature)
				for i := 0; i < sig.TypeParams().Len(); i++ {
					m.owner[sig.TypeParams().At(i)] = o
				}
				if r := sig.Recv(); r != nil {
					if nt, ok := derefType(r.Type()).(*types.Named); ok {
						for i := 0; i < sig.RecvTypeParams().Len(); i++ {
							m.owner[sig.RecvTypeParams().At(i)] = nt.Origin().Obj()
						}
					}
				}
			case *types.TypeName:
				if nt, ok := o.Type().(*types.Named); ok {
					for i := 0; i < nt.TypeParams().Len(); i++ {
						m.owner[nt.TypeParams().At(i)] = o
					}
				}
			}
		}
	}
	return m
}

// tparamsIn lists the type parameters inside tt.
func tparamsIn(tt types.Type, out map[*types.TypeParam]bool) {
	switch x := tt.(type) {
	case *types.TypeParam:
		out[x] = true
	case *types.Pointer:
		tparamsIn(x.Elem(), out)
	case *types.Slice:
		tparamsIn(x.Elem(), out)
	case *types.Array:
		tparamsIn(x.Elem(), out)
	case *types.Map:
		tparamsIn(x.Key(), out)
		tparamsIn(x.Elem(), out)
	case *types.Chan:
		tparamsIn(x.Elem(), out)
	case *types.Named:
		for i := 0; i < x.TypeArgs().Len(); i++ {
			tparamsIn(x.TypeArgs().At(i), out)
		}
		if x.TypeArgs().Len() == 0 {
			for _, tp := range localTParams(x.Obj()) {
				out[tp] = true
			}
		}
	case *types.Signature:
		for i := 0; i < x.Params().Len(); i++ {
			tparamsIn(x.Params().At(i).Type(), out)
		}
		for i := 0; i < x.Results().Len(); i++ {
			tparamsIn(x.Results().At(i).Type(), out)
		}
	}
}

// concreteInsts returns owner's instances as V type texts (one list per
// instance, in type-parameter order), expanding instances made inside other
// generic code through that code's own instances. ok is false when some
// instance cannot be made concrete.
func (t *pkgT) concreteInsts(owner types.Object, depth int, visiting map[types.Object]bool) (out [][]string, ok bool) {
	if depth > 6 || visiting[owner] {
		return nil, false
	}
	visiting[owner] = true
	defer delete(visiting, owner)
	m := t.prog.monoIdx()
	seen := map[string]bool{}
	add := func(l []string) {
		k := strings.Join(l, "\x1f")
		if !seen[k] {
			seen[k] = true
			out = append(out, l)
		}
	}
	for _, args := range m.insts[owner] {
		tps := map[*types.TypeParam]bool{}
		for _, a := range args {
			tparamsIn(a, tps)
		}
		for _, a := range args {
			if !t.typeVisible(a) {
				return nil, false // naming it here would import a dependent package
			}
		}
		var vts []string
		for _, a := range args {
			vts = append(vts, t.vType(a))
		}
		if len(tps) == 0 {
			add(vts)
			continue
		}
		var outer types.Object
		for tp := range tps {
			o := m.owner[tp]
			if o == nil || outer != nil && o != outer {
				return nil, false
			}
			outer = o
		}
		if outer == owner {
			continue // the declaration's own (receiver) instantiation
		}
		sub, ok := t.concreteInsts(outer, depth+1, visiting)
		if !ok {
			return nil, false
		}
		for _, s := range sub {
			rep := map[string]string{}
			for tp := range tps {
				if tp.Index() >= len(s) {
					return nil, false
				}
				rep[tpName(tp)] = s[tp.Index()]
			}
			var l []string
			for _, v := range vts {
				l = append(l, replaceLetters(v, rep))
			}
			add(l)
		}
	}
	// Info.Instances is a map: sort so output is deterministic.
	sort.Slice(out, func(i, j int) bool {
		return strings.Join(out[i], "\x1f") < strings.Join(out[j], "\x1f")
	})
	return out, true
}

// replaceLetters replaces whole single-capital-letter identifiers (V type
// parameters) in V source s, outside string literals.
func replaceLetters(s string, rep map[string]string) string {
	var b strings.Builder
	isID := func(c byte) bool {
		return c == '_' || c == '.' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\'' || c == '"' || c == '`' {
			j := i + 1
			for ; j < len(s) && s[j] != c; j++ {
				if s[j] == '\\' {
					j++
				}
			}
			if j >= len(s) {
				j = len(s) - 1
			}
			b.WriteString(s[i : j+1])
			i = j
			continue
		}
		if c == '/' && i+1 < len(s) && s[i+1] == '/' {
			j := strings.IndexByte(s[i:], '\n')
			if j < 0 {
				j = len(s) - i
			}
			b.WriteString(s[i : i+j])
			i += j - 1
			continue
		}
		if c >= 'A' && c <= 'Z' && (i == 0 || !isID(s[i-1])) && (i+1 >= len(s) || !isID(s[i+1])) {
			if r, ok := rep[string(c)]; ok {
				b.WriteString(r)
				continue
			}
		}
		b.WriteByte(c)
	}
	return b.String()
}

// enclosingGenericDecl returns the generic declaration whose type
// parameters a function literal at pos uses: the enclosing function, or the
// generic receiver type of the enclosing method.
func (t *pkgT) enclosingGenericDecl(pos ast.Node) (types.Object, []*types.TypeParam) {
	for _, f := range t.files {
		if pos.Pos() < f.Pos() || pos.Pos() > f.End() {
			continue
		}
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || pos.Pos() < fd.Pos() || pos.Pos() > fd.End() {
				continue
			}
			fo, _ := t.info.Defs[fd.Name].(*types.Func)
			if fo == nil {
				return nil, nil
			}
			sig := fo.Type().(*types.Signature)
			if sig.TypeParams().Len() > 0 {
				var l []*types.TypeParam
				for i := 0; i < sig.TypeParams().Len(); i++ {
					l = append(l, sig.TypeParams().At(i))
				}
				return fo, l
			}
			if sig.RecvTypeParams().Len() > 0 {
				if nt, ok := derefType(sig.Recv().Type()).(*types.Named); ok {
					var l []*types.TypeParam
					for i := 0; i < sig.RecvTypeParams().Len(); i++ {
						l = append(l, sig.RecvTypeParams().At(i))
					}
					return nt.Origin().Obj(), l
				}
			}
			return nil, nil
		}
	}
	return nil, nil
}

// monoClosure emits lit (a generic closure using type parameters tps) as
// one concrete closure per instance of its enclosing declaration, bound to
// a fresh local; "" when the instances are unknown.
func (t *pkgT) monoClosure(fl *ast.FuncLit, caps []string, tps []string, params, res, body string) string {
	if len(t.duckLetters) > 0 {
		return ""
	}
	// captured values of type-parameter types are re-typed per instance
	// (V insists a closure capturing them is generic)
	var genCaps []*types.Var
	seenCap := map[*types.Var]bool{}
	ast.Inspect(fl.Body, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		v, ok := t.info.Uses[id].(*types.Var)
		if !ok || v.IsField() || seenCap[v] || v.Pos() >= fl.Pos() && v.Pos() < fl.End() || v.Parent() == t.pkg.Scope() || v.Pkg() != t.pkg {
			return true
		}
		tps := map[*types.TypeParam]bool{}
		tparamsIn(v.Type(), tps)
		if len(tps) > 0 {
			seenCap[v] = true
			genCaps = append(genCaps, v)
		}
		return true
	})
	// they are passed as a heap copy behind a voidptr and re-read with the
	// concrete type inside each instance's closure (V mis-checks the
	// enclosing function when such values are named inside $if T is)
	ptrOf := map[string]string{}
	for _, v := range genCaps {
		if t.boxed[v] || t.fn != nil && t.fn.errRename[v] != "" {
			return ""
		}
		vn := t.objName(v)
		for _, c := range caps {
			if c == "mut "+vn {
				return "" // writes must persist across calls
			}
		}
		ptrOf[vn] = ""
	}
	owner, tpl := t.enclosingGenericDecl(fl)
	if owner == nil {
		return ""
	}
	insts, ok := t.concreteInsts(owner, 0, map[types.Object]bool{})
	if !ok || len(insts) == 0 || len(insts) > 32 {
		return ""
	}
	idx := map[string]int{}
	for i, tp := range tpl {
		idx[tpName(tp)] = i
	}
	for _, n := range tps {
		if _, ok := idx[n]; !ok {
			return ""
		}
	}
	name := t.tmp("gfn")
	ind := strings.Repeat("\t", t.ind)
	var b strings.Builder
	bcaps := append([]string(nil), caps...)
	for _, v := range genCaps {
		vn := t.objName(v)
		pn := t.tmp(vn + "_p")
		ptrOf[vn] = pn
		// V sizes a generic-typed local by the last instance: size by type
		targ := t.vType(v.Type())
		if strings.HasPrefix(targ, "&") {
			targ = ""
		} else {
			targ = "[" + targ + "]"
		}
		if _, isFn := v.Type().Underlying().(*types.Signature); isFn {
			// fn values are one pointer (V rejects fn types as type args here)
			b.WriteString("mut " + pn + "v := unsafe { " + vn + " }\n" + ind + pn + " := unsafe { memdup(voidptr(&" + pn + "v), int(sizeof(voidptr))) }\n" + ind)
		} else {
			b.WriteString(pn + " := go2v.dup" + targ + "(" + vn + ")\n" + ind)
		}
		for i, c := range bcaps {
			if c == vn {
				bcaps[i] = pn
			}
		}
	}
	if len(genCaps) > 0 {
		t.imports["go2v"] = true
	}
	caps = bcaps
	b.WriteString("mut " + name + " := fn " + capList(caps) + "[" + strings.Join(tps, ", ") + "] (" + params + ")" + res + " {\n" + ind + "\tpanic('go2v: no instance of this generic closure')\n" + ind + "}\n")
	seen := map[string]bool{}
	first := true
	for _, in := range insts {
		rep := map[string]string{}
		var conds []string
		for _, n := range tps {
			if idx[n] >= len(in) {
				return ""
			}
			rep[n] = in[idx[n]]
			conds = append(conds, "typeof["+n+"]().idx == typeof["+in[idx[n]]+"]().idx")
		}
		k := strings.Join(conds, " && ")
		if seen[k] {
			continue
		}
		seen[k] = true
		if first {
			b.WriteString(ind + "if " + k + " {\n")
			first = false
		} else {
			b.WriteString(ind + "} else if " + k + " {\n")
		}
		bbody := replaceLetters(body, rep)
		for _, v := range genCaps {
			vn := t.objName(v)
			nn := vn + "_m"
			load := nn + " := go2v.reint[" + replaceLetters(t.vType(v.Type()), rep) + "](" + ptrOf[vn] + ")"
			if fs, ok := v.Type().Underlying().(*types.Signature); ok {
				// V mangles fn types with ! results into invalid C names
				// when they are generic arguments: copy into a typed local
				var ps []string
				for i := 0; i < fs.Params().Len(); i++ {
					pt := t.vType(fs.Params().At(i).Type())
					if fs.Variadic() && i == fs.Params().Len()-1 {
						pt = "..." + strings.TrimPrefix(pt, "[]")
					}
					ps = append(ps, fmt.Sprintf("_ %s", pt))
				}
				load = "mut " + nn + " := fn (" + strings.Join(ps, ", ") + ")" + t.resultString(fs) + " {\n" + ind + "\t\t\tpanic('go2v: unset')\n" + ind + "\t\t}\n" + ind + "\t\tunsafe { vmemcpy(voidptr(&" + nn + "), " + ptrOf[vn] + ", int(sizeof(voidptr))) }"
				load = replaceLetters(load, rep)
			}
			bbody = ind + "\t\t" + load + "\n" + renameIdent(bbody, vn, nn)
		}
		b.WriteString(ind + "\t" + name + " = fn " + capList(caps) + "[" + strings.Join(tps, ", ") + "] (" + replaceLetters(params, rep) + ")" + replaceLetters(res, rep) + " {\n" + bbody + ind + "\t}\n")
	}
	b.WriteString(ind + "}")
	t.pre = append(t.pre, b.String())
	return name
}

// renameIdent renames the V identifier old to nw in s: whole words not
// after '.', not struct-init keys (`old: `), outside string literals.
func renameIdent(s, old, nw string) string {
	var b strings.Builder
	isID := func(c byte) bool {
		return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9'
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == '\'' || c == '"' || c == '`' {
			j := i + 1
			for ; j < len(s) && s[j] != c; j++ {
				if s[j] == '\\' {
					j++
				}
			}
			if j >= len(s) {
				j = len(s) - 1
			}
			lit := s[i : j+1]
			// rename inside ${...} interpolations
			for k := 0; k < len(lit); k++ {
				if strings.HasPrefix(lit[k:], "${") {
					if e := matchClose(lit, k+1, '{', '}'); e > 0 {
						b.WriteString("${" + renameIdent(lit[k+2:e], old, nw) + "}")
						k = e
						continue
					}
				}
				b.WriteByte(lit[k])
			}
			i = j
			continue
		}
		if strings.HasPrefix(s[i:], old) && (i == 0 || !isID(s[i-1]) && s[i-1] != '.') {
			e := i + len(old)
			if (e >= len(s) || !isID(s[e])) && !(e+1 < len(s) && s[e] == ':' && s[e+1] == ' ') {
				b.WriteString(nw)
				i = e - 1
				continue
			}
		}
		b.WriteByte(c)
	}
	return b.String()
}

// typeVisible reports whether every named type inside tt belongs to this
// package or one it (transitively) imports.
func (t *pkgT) typeVisible(tt types.Type) bool {
	if t.deps == nil {
		t.deps = map[*types.Package]bool{}
		var walk func(p *types.Package)
		walk = func(p *types.Package) {
			if t.deps[p] {
				return
			}
			t.deps[p] = true
			for _, q := range p.Imports() {
				walk(q)
			}
		}
		walk(t.pkg)
	}
	ok := true
	var visit func(types.Type)
	visit = func(x types.Type) {
		switch y := x.(type) {
		case *types.Named:
			if pk := y.Obj().Pkg(); pk != nil && !t.deps[pk] {
				ok = false
			}
			for i := 0; i < y.TypeArgs().Len(); i++ {
				visit(y.TypeArgs().At(i))
			}
		case *types.Pointer:
			visit(y.Elem())
		case *types.Slice:
			visit(y.Elem())
		case *types.Array:
			visit(y.Elem())
		case *types.Map:
			visit(y.Key())
			visit(y.Elem())
		case *types.Chan:
			visit(y.Elem())
		case *types.Signature:
			for i := 0; i < y.Params().Len(); i++ {
				visit(y.Params().At(i).Type())
			}
			for i := 0; i < y.Results().Len(); i++ {
				visit(y.Results().At(i).Type())
			}
		case *types.Struct:
			for i := 0; i < y.NumFields(); i++ {
				visit(y.Field(i).Type())
			}
		}
	}
	visit(tt)
	return ok
}

// sortedInstanceIDs returns the identifiers of info.Instances in source
// order, so instance-driven output does not depend on map iteration.
func sortedInstanceIDs(info *types.Info) []*ast.Ident {
	ids := make([]*ast.Ident, 0, len(info.Instances))
	for id := range info.Instances {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i].Pos() < ids[j].Pos() })
	return ids
}
