package transpiler

import (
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
// instance, selected with $if T is X.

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
		for id, inst := range pk.Info.Instances {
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
	// V treats a closure capturing a value of a type-parameter type as
	// generic whatever its signature: keep those generic
	genCap := false
	ast.Inspect(fl.Body, func(n ast.Node) bool {
		id, ok := n.(*ast.Ident)
		if !ok {
			return true
		}
		v, ok := t.info.Uses[id].(*types.Var)
		if !ok || v.Pos() >= fl.Pos() && v.Pos() < fl.End() || v.Parent() == t.pkg.Scope() {
			return true
		}
		tps := map[*types.TypeParam]bool{}
		tparamsIn(v.Type(), tps)
		if len(tps) > 0 {
			genCap = true
		}
		return true
	})
	if genCap {
		return ""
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
			conds = append(conds, n+" is "+in[idx[n]])
		}
		k := strings.Join(conds, " && ")
		if seen[k] {
			continue
		}
		seen[k] = true
		if first {
			b.WriteString(ind + "$if " + k + " {\n")
			first = false
		} else {
			b.WriteString(ind + "} $else $if " + k + " {\n")
		}
		b.WriteString(ind + "\t" + name + " = fn " + capList(caps) + "(" + replaceLetters(params, rep) + ")" + replaceLetters(res, rep) + " {\n" + replaceLetters(body, rep) + ind + "\t}\n")
	}
	b.WriteString(ind + "}")
	t.pre = append(t.pre, b.String())
	return name
}
