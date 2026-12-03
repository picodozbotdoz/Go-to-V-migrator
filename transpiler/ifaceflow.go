package transpiler

import (
	"go/ast"
	"go/token"
	"go/types"
)

// ifaceFlow is the set of concrete types (by types.TypeString) whose values
// may be converted to an interface somewhere in the translated program, or
// that instantiate a generic. Only these (and their component types) need
// reflect descriptors: registering every type overflows V's 65535 type
// indices on large programs.
func (p *Program) ifaceFlow() map[string]bool {
	if p.flow != nil {
		return p.flow
	}
	p.flow = map[string]bool{}
	// concrete types converted only to non-empty interfaces count when one
	// of those interfaces itself reaches any (directly or through others)
	// (one walker owns both maps: a V map copied into a struct field does
	// not alias the local it came from)
	w := &flowWalker{set: p.flow, toIface: map[string]map[string]bool{}, ifaceEdges: map[string]map[string]bool{}}
	for _, pk := range p.Pkgs {
		if pk.Mode != modeTranslate || pk.Info == nil {
			continue
		}
		w.info = pk.Info
		w.sigs = nil
		for _, inst := range pk.Info.Instances {
			if inst.TypeArgs == nil {
				continue
			}
			for i := 0; i < inst.TypeArgs.Len(); i++ {
				w.seed(inst.TypeArgs.At(i))
			}
		}
		for _, f := range pk.Files {
			w.walk(f)
		}
	}
	// interfaces that reach any
	reach := map[string]bool{"interface{}": true, "any": true}
	for changed := true; changed; {
		changed = false
		for src, dsts := range w.ifaceEdges {
			if reach[src] {
				continue
			}
			for d := range dsts {
				if reach[d] {
					reach[src] = true
					changed = true
					break
				}
			}
		}
	}
	for src, dsts := range w.toIface {
		if p.flow[src] {
			continue
		}
		for d := range dsts {
			if reach[d] {
				p.flow[src] = true
				break
			}
		}
	}
	return p.flow
}

// flowsToIface reports whether tt is in the program's interface-flow set.
func (p *Program) flowsToIface(tt types.Type) bool {
	return p.ifaceFlow()[types.TypeString(types.Unalias(tt), nil)]
}

type flowWalker struct {
	info *types.Info
	set  map[string]bool // concrete types reaching an empty interface
	// toIface: concrete type -> non-empty interfaces it is converted to;
	// ifaceEdges: interface -> interfaces it is converted to
	toIface    map[string]map[string]bool
	ifaceEdges map[string]map[string]bool
	sigs       []*types.Signature // enclosing function signatures
}

func (w *flowWalker) seed(tt types.Type) {
	if tt == nil {
		return
	}
	tt = types.Unalias(tt)
	if _, tp := tt.(*types.TypeParam); tp {
		return
	}
	w.set[types.TypeString(tt, nil)] = true
	if _, ptr := tt.(*types.Pointer); !ptr {
		w.set[types.TypeString(types.NewPointer(tt), nil)] = true
	}
}

// conv records a value of expression e flowing into a slot of type dst.
func (w *flowWalker) conv(e ast.Expr, dst types.Type) {
	if e == nil || dst == nil || !types.IsInterface(dst) {
		return
	}
	tv, ok := w.info.Types[e]
	if !ok || tv.Type == nil || tv.IsNil() {
		return
	}
	d := types.TypeString(types.Unalias(dst), nil)
	if it, ok := dst.Underlying().(*types.Interface); ok && it.Empty() {
		d = "interface{}"
	}
	if types.IsInterface(tv.Type) {
		src := types.TypeString(types.Unalias(tv.Type), nil)
		if src != d {
			addEdge(w.ifaceEdges, src, d)
		}
		return
	}
	if d == "interface{}" {
		w.seed(tv.Type)
		return
	}
	// a non-empty interface: decided once the interface graph is known
	tt := types.Unalias(tv.Type)
	addEdge(w.toIface, types.TypeString(tt, nil), d)
	if _, ptr := tt.(*types.Pointer); !ptr {
		addEdge(w.toIface, types.TypeString(types.NewPointer(tt), nil), d)
	}
}

func addEdge(m map[string]map[string]bool, a, b string) {
	if m[a] == nil {
		m[a] = map[string]bool{}
	}
	m[a][b] = true
}

func (w *flowWalker) typeOf(e ast.Expr) types.Type {
	if tv, ok := w.info.Types[e]; ok {
		return tv.Type
	}
	return nil
}

func (w *flowWalker) walk(n ast.Node) {
	ast.Inspect(n, func(n ast.Node) bool {
		switch x := n.(type) {
		case *ast.FuncDecl:
			if obj, ok := w.info.Defs[x.Name].(*types.Func); ok && x.Body != nil {
				w.sigs = append(w.sigs, obj.Type().(*types.Signature))
				w.walk(x.Body)
				w.sigs = w.sigs[:len(w.sigs)-1]
			}
			return false
		case *ast.FuncLit:
			if sig, ok := w.typeOf(x).(*types.Signature); ok {
				w.sigs = append(w.sigs, sig)
				w.walk(x.Body)
				w.sigs = w.sigs[:len(w.sigs)-1]
			}
			return false
		case *ast.ReturnStmt:
			if len(w.sigs) > 0 {
				res := w.sigs[len(w.sigs)-1].Results()
				if len(x.Results) == res.Len() {
					for i, r := range x.Results {
						w.conv(r, res.At(i).Type())
					}
				}
			}
		case *ast.AssignStmt:
			if x.Tok == token.ASSIGN && len(x.Lhs) == len(x.Rhs) {
				for i := range x.Lhs {
					w.conv(x.Rhs[i], w.typeOf(x.Lhs[i]))
				}
			}
		case *ast.ValueSpec:
			if x.Type != nil {
				for _, v := range x.Values {
					w.conv(v, w.typeOf(x.Type))
				}
			}
		case *ast.SendStmt:
			if ch, ok := w.typeOf(x.Chan).Underlying().(*types.Chan); ok {
				w.conv(x.Value, ch.Elem())
			}
		case *ast.IndexExpr:
			if m, ok := typeUnder(w.typeOf(x.X)).(*types.Map); ok {
				w.conv(x.Index, m.Key())
			}
		case *ast.BinaryExpr:
			if x.Op == token.EQL || x.Op == token.NEQ {
				w.conv(x.X, w.typeOf(x.Y))
				w.conv(x.Y, w.typeOf(x.X))
			}
		case *ast.CompositeLit:
			w.compositeLit(x)
		case *ast.CallExpr:
			w.call(x)
		}
		return true
	})
}

func typeUnder(tt types.Type) types.Type {
	if tt == nil {
		return nil
	}
	return tt.Underlying()
}

func (w *flowWalker) compositeLit(x *ast.CompositeLit) {
	tt := w.typeOf(x)
	if p, ok := typeUnder(tt).(*types.Pointer); ok {
		tt = p.Elem()
	}
	switch u := typeUnder(tt).(type) {
	case *types.Struct:
		for i, el := range x.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				if id, ok := kv.Key.(*ast.Ident); ok {
					for j := 0; j < u.NumFields(); j++ {
						if u.Field(j).Name() == id.Name {
							w.conv(kv.Value, u.Field(j).Type())
						}
					}
				}
			} else if i < u.NumFields() {
				w.conv(el, u.Field(i).Type())
			}
		}
	case *types.Slice, *types.Array, *types.Map:
		var key, elem types.Type
		switch v := u.(type) {
		case *types.Slice:
			elem = v.Elem()
		case *types.Array:
			elem = v.Elem()
		case *types.Map:
			key, elem = v.Key(), v.Elem()
		}
		for _, el := range x.Elts {
			if kv, ok := el.(*ast.KeyValueExpr); ok {
				if key != nil {
					w.conv(kv.Key, key)
				}
				w.conv(kv.Value, elem)
			} else {
				w.conv(el, elem)
			}
		}
	}
}

func (w *flowWalker) call(x *ast.CallExpr) {
	fun := ast.Unparen(x.Fun)
	tv := w.info.Types[fun]
	if tv.IsType() {
		if len(x.Args) == 1 {
			w.conv(x.Args[0], tv.Type) // explicit conversion I(v)
		}
		return
	}
	if tv.IsBuiltin() {
		if id, ok := fun.(*ast.Ident); ok && id.Name == "append" && len(x.Args) > 1 && x.Ellipsis == token.NoPos {
			if sl, ok := typeUnder(w.typeOf(x.Args[0])).(*types.Slice); ok {
				for _, a := range x.Args[1:] {
					w.conv(a, sl.Elem())
				}
			}
		}
		return
	}
	sig, ok := typeUnder(tv.Type).(*types.Signature)
	if !ok {
		return
	}
	ps := sig.Params()
	for i, a := range x.Args {
		var pt types.Type
		switch {
		case sig.Variadic() && i >= ps.Len()-1:
			if x.Ellipsis != token.NoPos {
				continue
			}
			if sl, ok := ps.At(ps.Len() - 1).Type().(*types.Slice); ok {
				pt = sl.Elem()
			}
		case i < ps.Len():
			pt = ps.At(i).Type()
		}
		if pt == nil {
			continue
		}
		if _, isTP := pt.(*types.TypeParam); isTP {
			w.seed(w.typeOf(a)) // generic param: may reach any inside
			continue
		}
		w.conv(a, pt)
	}
}
