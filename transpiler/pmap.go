package transpiler

import (
	"go/ast"
	"go/types"
	"strings"
)

// Maps keyed by pointers or interfaces.
//
// V map keys must be strings, numbers or voidptr, so such Go maps (and maps
// keyed by structs) become
// &go2v.PMap[K, V], which keys entries by identity (go2v.ikey) and keeps the
// original keys for ranging. All map operations on them are method calls.

func isPMap(tt types.Type) (*types.Map, bool) {
	if tt == nil {
		return nil, false
	}
	m, ok := tt.Underlying().(*types.Map)
	if !ok {
		return nil, false
	}
	switch m.Key().Underlying().(type) {
	case *types.Pointer, *types.Interface, *types.Struct:
		return m, true
	}
	if refMaps[types.TypeString(m, nil)] {
		return m, true
	}
	return nil, false
}

// refMaps holds map types stored as elements of other maps. Go maps are
// references but V maps are values, so these become PMaps to keep aliasing.
var refMaps = map[string]bool{}

// ifaceMethods holds the names of all interface methods in the program.
// Methods that may implement them keep V parameter types unchanged (no mut).
var ifaceMethods = map[string]bool{}

func (p *Program) markRefMaps() {
	var walk func(tt types.Type)
	seen := map[types.Type]bool{}
	walk = func(tt types.Type) {
		if tt == nil || seen[tt] {
			return
		}
		seen[tt] = true
		switch x := tt.(type) {
		case *types.Map:
			if inner, ok := x.Elem().Underlying().(*types.Map); ok {
				refMaps[types.TypeString(inner, nil)] = true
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
	ifaceMethods = map[string]bool{}
	for _, pk := range p.Pkgs {
		if (pk.Mode != modeTranslate && pk.Mode != modeShim) || pk.Info == nil {
			continue
		}
		for _, o := range pk.Info.Defs {
			if tn, ok := o.(*types.TypeName); ok {
				if it, ok := tn.Type().Underlying().(*types.Interface); ok {
					for i := 0; i < it.NumMethods(); i++ {
						ifaceMethods[it.Method(i).Name()] = true
					}
				}
			}
		}
		if pk.Mode != modeTranslate {
			continue
		}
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

func (t *pkgT) pmapArgs(m *types.Map) string {
	return "[" + t.vType(m.Key()) + ", " + t.elemType(m.Elem()) + "]"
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

// pmapSpecial returns the name of a non-generic copy of go2v.PMap for maps
// whose key or value is a pointer to an interface: V generics mistake
// &Iface type arguments for Iface. It returns "" for other maps.
func (t *pkgT) pmapSpecial(m *types.Map) string {
	if !isPtrToIface(m.Key()) && !isPtrToIface(m.Elem()) {
		return ""
	}
	kt, vt := t.vType(m.Key()), t.elemType(m.Elem())
	name := "Go2vPMap" + mangleUpper(mangle(kt+"_"+vt))
	if _, ok := t.helpers[name]; ok {
		return name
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
	code = strings.ReplaceAll(code, "pub ", "")
	code = strings.ReplaceAll(code, "mut:", "pub mut:")
	code = strings.ReplaceAll(code, "mkey(", "go2v.mkey(")
	r := strings.NewReplacer(" K\n", " "+kt+"\n", " K)", " "+kt+")", "k K", "k "+kt, "]K\n", "]"+kt+"\n",
		" V\n", " "+vt+"\n", " V {", " "+vt+" {", "zero V", "zero "+vt, "v V", "v "+vt, "(V, bool)", "("+vt+", bool)",
		"]V\n", "]"+vt+"\n", "]V {", "]"+vt+" {", "]V{", "]"+vt+"{")
	code = r.Replace(code)
	code = strings.ReplaceAll(code, "return zero", "return unsafe { zero }")
	code = strings.ReplaceAll(code, "m.vals[p] = v", "unsafe { m.vals[p] = v }")
	t.addHelper(name, code)
	return name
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
	m, ok := isPMap(t.typeOf(ix.X))
	if !ok {
		return false
	}
	t.p("%s.set(%s, %s)", t.expr(ix.X), t.valueExpr(ix.Index, m.Key(), false), val)
	return true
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
	if _, ok := isPMap(named); !ok {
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
	recv := t.expr(sel.X)
	if _, isPtr := m.Type().(*types.Signature).Recv().Type().(*types.Pointer); isPtr {
		if _, xPtr := t.typeOf(sel.X).(*types.Pointer); !xPtr {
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
