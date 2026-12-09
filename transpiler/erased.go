package transpiler

import (
	"go/ast"
	"go/types"
	"regexp"
	"strings"
)

// Erased fields: V's generic instantiation recurses forever when a generic
// struct S has a field whose type instantiates another generic type with S
// itself as a type argument (go-ordered-map: Pair[K,V].element is
// *list.Element[*Pair[K,V]]). Such fields are stored as voidptr and cast
// back with go2v.ptr_from on read.

func (p *Program) erasedField(f *types.Var) bool {
	if p.erasedFields == nil {
		p.erasedFields = map[*types.Var]bool{}
		p.errBoxFields = map[*types.Var]bool{}
		errT := types.Universe.Lookup("error").Type()
		for _, pk := range p.Pkgs {
			if pk.Mode != modeTranslate || pk.Types == nil {
				continue
			}
			sc := pk.Types.Scope()
			for _, n := range sc.Names() {
				tn, ok := sc.Lookup(n).(*types.TypeName)
				if !ok || tn.IsAlias() {
					continue
				}
				nt, ok := tn.Type().(*types.Named)
				if !ok || nt.TypeParams().Len() == 0 {
					continue
				}
				st, ok := nt.Underlying().(*types.Struct)
				if !ok {
					continue
				}
				for i := 0; i < st.NumFields(); i++ {
					fv := st.Field(i)
					if types.Identical(fv.Type(), errT) {
						p.errBoxFields[fv] = true
					}
					if _, isPtr := fv.Type().(*types.Pointer); isPtr && cyclicInst(fv.Type(), nt.Origin(), false, map[types.Type]bool{}) {
						p.erasedFields[fv] = true
					}
				}
			}
		}
	}
	return p.erasedFields[f.Origin()]
}

// errBoxField: an `error` field of a generic struct. V mis-generates its
// `= none` default when the struct is instantiated from another module
// (InvalidType in C), so it is stored as go2v.ErrBox and accessed via `.e`.
func (p *Program) errBoxField(f *types.Var) bool {
	p.erasedField(f)
	return p.errBoxFields[f.Origin()]
}

// cyclicInst reports whether tt holds an instance of another generic type
// whose type arguments mention owner.
func cyclicInst(tt types.Type, owner *types.Named, inArgs bool, seen map[types.Type]bool) bool {
	if seen[tt] {
		return false
	}
	seen[tt] = true
	switch u := tt.(type) {
	case *types.Named:
		if u.Origin() == owner {
			return inArgs
		}
		args := u.TypeArgs()
		for i := 0; i < args.Len(); i++ {
			if cyclicInst(args.At(i), owner, true, seen) {
				return true
			}
		}
	case *types.Pointer:
		return cyclicInst(u.Elem(), owner, inArgs, seen)
	case *types.Slice:
		return cyclicInst(u.Elem(), owner, inArgs, seen)
	case *types.Map:
		return cyclicInst(u.Key(), owner, inArgs, seen) || cyclicInst(u.Elem(), owner, inArgs, seen)
	}
	return false
}

// anyTix rewrites v.type_idx() on immutable go2v.Any params of generated
// helpers into go2v.any_tix(v). V's unused-code walker visits every type
// implementing the receiver interface for each interface method call and
// allocates on each miss; go2v.Any has thousands of implementers and the
// fmt/json dispatchers call type_idx() tens of thousands of times, which
// exhausts memory (pkg/tools). The plain function is walked once.
func anyTix(src string) string {
	if true || !strings.Contains(src, ".type_idx()") { // disabled for V 0.5.3, see pkgT.tix
		return src
	}
	lines := strings.SplitAfter(src, "\n")
	var out strings.Builder
	for i := 0; i < len(lines); {
		j := i + 1
		if anyParamRe.MatchString(lines[i]) {
			for j < len(lines) && !strings.HasPrefix(lines[j], "fn ") && !strings.HasPrefix(lines[j], "pub fn ") {
				j++
			}
			out.WriteString(anyTixFn(lines[i:j]))
		} else {
			out.WriteString(lines[i])
		}
		i = j
	}
	return out.String()
}

var anyParamRe = regexp.MustCompile(`^(pub )?fn [^(]*\((.*)\)`)
var anyParamNameRe = regexp.MustCompile(`(?:^|, )(\w+) go2v\.Any(?:,|$)`)

func anyTixFn(fn []string) string {
	src := strings.Join(fn, "")
	m := anyParamRe.FindStringSubmatch(fn[0])
	if m == nil || !strings.Contains(src, ".type_idx()") {
		return src
	}
	body := strings.Join(fn[1:], "")
	for _, pm := range anyParamNameRe.FindAllStringSubmatch(m[2], -1) {
		n := pm[1]
		if n == "mut" || regexp.MustCompile(`(?:^|\s)`+n+`(?:\s*:=|\s*=[^=]|,[^\n]*:=)|for (?:\w+, )?`+n+` in|[(,|]\s*`+n+`\s+[\w&\[]`).MatchString(body) {
			continue
		}
		body = strings.ReplaceAll(body, n+".type_idx()", "go2v.any_tix("+n+")")
	}
	return fn[0] + body
}

var shimIOMethods = map[string]string{
	"Read":  "read(mut p []u8) !int",
	"Write": "write(p []u8) !int",
	"Close": "close() !",
}

// repeatedEmbedMethod renders one method of a pure-embedding interface as
// an own method line (see the interface case of emitTypeDecl).
func (t *pkgT) repeatedEmbedMethod(u *types.Interface) (string, bool, bool) {
	for i := 0; i < u.NumMethods(); i++ {
		m := u.Method(i)
		if m.Pkg() == nil {
			continue
		}
		if m.Pkg().Path() == "io" {
			if l, ok := shimIOMethods[m.Name()]; ok {
				return l, true, true
			}
			continue
		}
		if !t.isTranslated(m.Pkg().Path()) || t.stdPkg(m.Pkg()) && t.prog.pkgOf(m.Pkg()) == nil {
			continue
		}
		t.sigMut0 = t.shimIfaceMutParam(m, 0)
		t.ifaceSig = true
		line := t.objName(m) + t.sigString(m.Type().(*types.Signature), false)
		t.ifaceSig = false
		t.sigMut0 = false
		return line, t.ifaceMethodMut(m), true
	}
	return "", false, false
}

func hasDoublePtrField(st *types.Struct) bool {
	for i := 0; i < st.NumFields(); i++ {
		if p, ok := st.Field(i).Type().(*types.Pointer); ok {
			if _, ok := p.Elem().Underlying().(*types.Pointer); ok {
				return true
			}
		}
	}
	return false
}

// hasVStrMethod: a Go method that becomes V's str (Str).
func hasVStrMethod(n *types.Named) bool {
	ms := types.NewMethodSet(types.NewPointer(n))
	for i := 0; i < ms.Len(); i++ {
		if ms.At(i).Obj().Name() == "Str" {
			return true
		}
	}
	return false
}

// nestedFixedArrLit: a fixed-array literal nested in another composite
// literal. V emits `.f = (Array_fixed_T_n){...}` in the const initializer,
// which C rejects ("array initialized from non-constant array expression"):
// such package vars are set in the module init instead (unicode.TurkishCase).
func (t *pkgT) nestedFixedArrLit(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		cl, ok := n.(*ast.CompositeLit)
		if !ok || found {
			return !found
		}
		for _, el := range cl.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				el = kv.Value
			}
			if inner, ok := ast.Unparen(el).(*ast.CompositeLit); ok {
				if at, ok := t.typeOf(inner).Underlying().(*types.Array); ok && !t.loweredArray(at) {
					found = true
					return false
				}
			}
		}
		return true
	})
	return found
}

var nilIfaceDefRe = regexp.MustCompile(`^[\w.]+\(((?:[\w]+\.)?Go2vNil\w*\{\})\)$`)

// namedPtrDeref reports whether a value of named pointer type nt is
// dereferenced or selected through in this package.
func (t *pkgT) namedPtrDeref(nt types.Type) bool {
	found := false
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			if found {
				return false
			}
			var x ast.Expr
			switch e := n.(type) {
			case *ast.StarExpr:
				x = e.X
			case *ast.SelectorExpr:
				x = e.X
			default:
				return true
			}
			if tv, ok := t.info.Types[x]; ok && !tv.IsType() && types.Identical(tv.Type, nt) {
				found = true
			}
			return true
		})
	}
	return found
}
