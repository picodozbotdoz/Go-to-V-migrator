package transpiler

import (
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"os"
	"path/filepath"
	"strings"
)

// Dead-declaration pruning for third-party dependencies.
//
// Large SDKs (thousands of API types) push the V program past V's type
// table limit (65535 types, counting pointer/option/array variants), and
// most of their declarations are never reached. prune computes the
// declarations reachable from the root module and drops the rest of every
// third-party package: unreachable types, funcs, methods, vars and consts.
// A reachable type keeps all its methods (interfaces, reflection and JSON
// may call any of them); package vars whose initializer calls something,
// and init funcs, are roots because they run at startup.

// prunable reports whether pk's declarations may be pruned: translated,
// third-party (not std) and outside the root package's module.
func (p *Program) prunable(pk *Package) bool {
	if pk.Mode != modeTranslate || pk.Info == nil || pk == p.Root || isStdPath(pk.Path) || p.rootMod == "" {
		return false
	}
	return pk.Path != p.rootMod && !strings.HasPrefix(pk.Path, p.rootMod+"/")
}

// findModule returns the module path of the go.mod enclosing dir ("" if none).
func findModule(dir string) string {
	for {
		if b, err := os.ReadFile(filepath.Join(dir, "go.mod")); err == nil {
			for _, l := range strings.Split(string(b), "\n") {
				if f := strings.Fields(l); len(f) >= 2 && f[0] == "module" {
					return strings.Trim(f[1], "\"")
				}
			}
			return ""
		}
		up := filepath.Dir(dir)
		if up == dir {
			return ""
		}
		dir = up
	}
}

type pruneDecl struct {
	pk   *Package
	node ast.Node // *ast.FuncDecl, *ast.TypeSpec or *ast.ValueSpec
}

func (p *Program) prune() {
	if p.Root == nil || os.Getenv("GO2V_NO_PRUNE") != "" {
		return
	}
	p.rootMod = findModule(p.Root.Dir)
	decls := map[types.Object]pruneDecl{}
	methods := map[*types.TypeName][]types.Object{}
	var roots []types.Object
	var specRoots []pruneDecl
	anyPr := false
	for _, pk := range p.Pkgs {
		if pk.Mode != modeTranslate || pk.Info == nil {
			continue
		}
		pr := p.prunable(pk)
		anyPr = anyPr || pr
		for _, f := range pk.Files {
			for _, d := range f.Decls {
				switch d := d.(type) {
				case *ast.FuncDecl:
					obj := pk.Info.Defs[d.Name]
					if obj == nil {
						continue
					}
					decls[obj] = pruneDecl{pk, d}
					if d.Recv != nil {
						if tn := recvTypeName(obj); tn != nil {
							methods[tn] = append(methods[tn], obj)
						}
					}
					if !pr || (d.Recv == nil && d.Name.Name == "init") {
						roots = append(roots, obj)
					}
				case *ast.GenDecl:
					for _, s := range d.Specs {
						switch s := s.(type) {
						case *ast.TypeSpec:
							if obj := pk.Info.Defs[s.Name]; obj != nil {
								decls[obj] = pruneDecl{pk, s}
								if !pr {
									roots = append(roots, obj)
								}
							}
						case *ast.ValueSpec:
							named := false
							for _, id := range s.Names {
								if obj := pk.Info.Defs[id]; obj != nil && id.Name != "_" {
									decls[obj] = pruneDecl{pk, s}
									named = true
									if !pr {
										roots = append(roots, obj)
									}
								}
							}
							if !pr || (d.Tok == token.VAR && hasCall(s, pk.Info)) {
								specRoots = append(specRoots, pruneDecl{pk, s})
							} else if !named {
								// blank specs (var _ I = T{}) only check types
								p.prunedSpecs[s] = true
							}
						}
					}
				}
			}
		}
	}
	if !anyPr {
		return
	}
	live := map[types.Object]bool{}
	why := map[types.Object]types.Object{}
	var cur types.Object
	seenNode := map[ast.Node]bool{}
	var work []types.Object
	mark := func(o types.Object) {
		// instantiated generic funcs/methods resolve to their declaration
		switch x := o.(type) {
		case *types.Func:
			o = x.Origin()
		case *types.Var:
			o = x.Origin()
		}
		if o == nil || live[o] {
			return
		}
		if _, ok := decls[o]; !ok {
			return
		}
		live[o] = true
		why[o] = cur
		work = append(work, o)
	}
	// RTA-style method liveness: a live type's method is kept when it is
	// called directly or its name is a method of some live interface
	// (dynamic dispatch, boxes and forwarders may reach it).
	ifaceNames := map[string]bool{}
	for _, n := range strings.Fields("Error String GoString Format MarshalJSON UnmarshalJSON MarshalText UnmarshalText MarshalYAML UnmarshalYAML Unwrap Is As") {
		ifaceNames[n] = true
	}
	pending := map[string][]types.Object{}
	seenT := map[types.Type]bool{}
	var markType func(types.Type)
	markType = func(ty types.Type) {
		if ty == nil || seenT[ty] {
			return
		}
		seenT[ty] = true
		switch t := ty.(type) {
		case *types.Interface:
			for i := 0; i < t.NumMethods(); i++ {
				n := t.Method(i).Name()
				if !ifaceNames[n] {
					ifaceNames[n] = true
					for _, m := range pending[n] {
						mark(m)
					}
					delete(pending, n)
				}
			}
		case *types.Named:
			mark(t.Obj())
			if _, ok := t.Underlying().(*types.Interface); ok {
				markType(t.Underlying())
			}
			if ta := t.TypeArgs(); ta != nil {
				for i := 0; i < ta.Len(); i++ {
					markType(ta.At(i))
				}
			}
		case *types.Alias:
			mark(t.Obj())
			markType(types.Unalias(t))
		case *types.Pointer:
			markType(t.Elem())
		case *types.Slice:
			markType(t.Elem())
		case *types.Array:
			markType(t.Elem())
		case *types.Map:
			markType(t.Key())
			markType(t.Elem())
		case *types.Chan:
			markType(t.Elem())
		case *types.Signature:
			markType(t.Params())
			markType(t.Results())
		case *types.Tuple:
			for i := 0; i < t.Len(); i++ {
				markType(t.At(i).Type())
			}
		case *types.Struct:
			for i := 0; i < t.NumFields(); i++ {
				markType(t.Field(i).Type())
			}
		}
	}
	walk := func(d pruneDecl) {
		if seenNode[d.node] {
			return
		}
		seenNode[d.node] = true
		info := d.pk.Info
		ast.Inspect(d.node, func(n ast.Node) bool {
			switch n := n.(type) {
			case *ast.Ident:
				if o := info.Uses[n]; o != nil {
					mark(o)
					switch o.(type) {
					case *types.Var, *types.TypeName:
						markType(o.Type())
					}
				}
			case ast.Expr:
				if tv, ok := info.Types[n]; ok {
					markType(tv.Type)
				}
			}
			return true
		})
	}
	for _, o := range roots {
		mark(o)
	}
	for _, d := range specRoots {
		walk(d)
	}
	for len(work) > 0 {
		o := work[len(work)-1]
		work = work[:len(work)-1]
		cur = o
		d := decls[o]
		walk(d)
		markType(o.Type())
		if tn, ok := o.(*types.TypeName); ok {
			for _, m := range methods[tn] {
				if ifaceNames[m.Name()] {
					mark(m)
				} else {
					pending[m.Name()] = append(pending[m.Name()], m)
				}
			}
		}
		if fn, ok := o.(*types.Func); ok {
			if tn := recvTypeName(fn); tn != nil {
				mark(tn)
			}
		}
	}
	if dbg := os.Getenv("GO2V_PRUNE_DEBUG"); dbg != "" {
		tot, lv := map[string]int{}, map[string]int{}
		for o, d := range decls {
			tot[d.pk.Path]++
			if live[o] {
				lv[d.pk.Path]++
			}
			if o.Name() == dbg {
				for x := o; x != nil; x = why[x] {
					fmt.Fprintf(os.Stderr, "  <- %s.%s\n", x.Pkg().Path(), x.Name())
				}
			}
		}
		for k, n := range tot {
			fmt.Fprintf(os.Stderr, "%6d/%6d %s\n", lv[k], n, k)
		}
	}
	for o, d := range decls {
		if live[o] || !p.prunable(d.pk) {
			continue
		}
		p.pruned[o] = true
		switch n := d.node.(type) {
		case *ast.FuncDecl:
			// function-local types go with their function
			ast.Inspect(n, func(x ast.Node) bool {
				if ts, ok := x.(*ast.TypeSpec); ok {
					if lo := d.pk.Info.Defs[ts.Name]; lo != nil {
						p.pruned[lo] = true
					}
				}
				return true
			})
			key := d.pk.Path + "."
			if tn := recvTypeName(o); tn != nil {
				key += tn.Name() + "."
			}
			skipFuncs[key+n.Name.Name] = true
		case *ast.TypeSpec:
			skipFuncs[d.pk.Path+"."+n.Name.Name] = true
		}
	}
	for o, d := range decls {
		vs, ok := d.node.(*ast.ValueSpec)
		if !ok || !p.pruned[o] {
			continue
		}
		all := true
		for _, id := range vs.Names {
			if id.Name != "_" && !p.pruned[d.pk.Info.Defs[id]] {
				all = false
			}
		}
		if all && !seenNode[vs] {
			p.prunedSpecs[vs] = true
		}
	}
}

func recvTypeName(o types.Object) *types.TypeName {
	fn, ok := o.(*types.Func)
	if !ok {
		return nil
	}
	sig, ok := fn.Type().(*types.Signature)
	if !ok || sig.Recv() == nil {
		return nil
	}
	if n, ok := derefType(sig.Recv().Type()).(*types.Named); ok {
		return n.Origin().Obj()
	}
	return nil
}

// hasCall reports a function call (not a type conversion) in n.
func hasCall(n ast.Node, info *types.Info) bool {
	found := false
	ast.Inspect(n, func(n ast.Node) bool {
		if found {
			return false
		}
		if _, ok := n.(*ast.FuncLit); ok {
			return false
		}
		if c, ok := n.(*ast.CallExpr); ok {
			if tv, ok := info.Types[c.Fun]; !ok || !tv.IsType() {
				found = true
			}
		}
		return !found
	})
	return found
}

// mentionsPruned reports whether ty names a pruned declaration.
func (p *Program) mentionsPruned(ty types.Type) bool {
	if len(p.pruned) == 0 {
		return false
	}
	seen := map[types.Type]bool{}
	var rec func(types.Type) bool
	rec = func(ty types.Type) bool {
		if ty == nil || seen[ty] {
			return false
		}
		seen[ty] = true
		switch t := ty.(type) {
		case *types.Named:
			if p.pruned[t.Origin().Obj()] {
				return true
			}
			if ta := t.TypeArgs(); ta != nil {
				for i := 0; i < ta.Len(); i++ {
					if rec(ta.At(i)) {
						return true
					}
				}
			}
		case *types.Alias:
			return p.pruned[t.Obj()] || rec(types.Unalias(t))
		case *types.Pointer:
			return rec(t.Elem())
		case *types.Slice:
			return rec(t.Elem())
		case *types.Array:
			return rec(t.Elem())
		case *types.Map:
			return rec(t.Key()) || rec(t.Elem())
		case *types.Chan:
			return rec(t.Elem())
		case *types.Struct:
			// anonymous structs (json targets of pruned code)
			for i := 0; i < t.NumFields(); i++ {
				if rec(t.Field(i).Type()) {
					return true
				}
			}
		}
		return false
	}
	return rec(ty)
}
