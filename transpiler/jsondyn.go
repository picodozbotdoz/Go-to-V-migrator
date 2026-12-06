package transpiler

import (
	"fmt"
	"go/ast"
	"go/types"
	"strings"
)

// Dynamic json decode targets: json.Unmarshal(data, v) with v of
// interface type cannot pick a typed decoder statically. A program-wide
// pass collects interface-typed params that reach such a call ("sinks"),
// then the pointer types callers pass for them; the call site dispatches
// over those types at run time.

func calleeFunc(info *types.Info, c *ast.CallExpr) *types.Func {
	switch f := ast.Unparen(c.Fun).(type) {
	case *ast.Ident:
		fn, _ := info.Uses[f].(*types.Func)
		return fn
	case *ast.SelectorExpr:
		fn, _ := info.Uses[f.Sel].(*types.Func)
		return fn
	case *ast.IndexExpr:
		return calleeFunc(info, &ast.CallExpr{Fun: f.X})
	}
	return nil
}

// jsonSinkArg returns the decode-target argument of a json call, if c is one.
func jsonSinkArg(info *types.Info, c *ast.CallExpr) ast.Expr {
	fn := calleeFunc(info, c)
	if fn == nil || fn.Pkg() == nil || fn.Pkg().Path() != jsonPkg {
		return nil
	}
	sig := fn.Type().(*types.Signature)
	switch {
	case sig.Recv() == nil && fn.Name() == "Unmarshal" && len(c.Args) == 2:
		return c.Args[1]
	case sig.Recv() != nil && fn.Name() == "Decode" && len(c.Args) == 1:
		return c.Args[0]
	}
	return nil
}

func (p *Program) jsonDynTargets() []types.Type {
	if p.jsonDynDone {
		return p.jsonDyn
	}
	p.jsonDynDone = true
	p.jsonDynAnon = map[string][]types.Type{}
	sinks := map[*types.Var]bool{}
	paramVar := func(info *types.Info, e ast.Expr) *types.Var {
		id, ok := ast.Unparen(e).(*ast.Ident)
		if !ok {
			return nil
		}
		v, ok := info.Uses[id].(*types.Var)
		if !ok || !types.IsInterface(v.Type()) {
			return nil
		}
		return v
	}
	var pkgs []*Package
	for _, pk := range p.Pkgs {
		if pk.Mode == modeTranslate {
			pkgs = append(pkgs, pk)
		}
	}
	type call struct {
		info *types.Info
		c    *ast.CallExpr
		fn   *types.Func
		pkg  string
	}
	var calls []call
	for _, pk := range pkgs {
		for _, f := range pk.Files {
			ast.Inspect(f, func(n ast.Node) bool {
				c, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if a := jsonSinkArg(pk.Info, c); a != nil {
					if v := paramVar(pk.Info, a); v != nil {
						sinks[v] = true
					}
					return true
				}
				if fn := calleeFunc(pk.Info, c); fn != nil {
					calls = append(calls, call{pk.Info, c, fn, pk.Path})
				}
				return true
			})
		}
	}
	sinkArgs := func(cl call, visit func(i int, a ast.Expr)) {
		sig := cl.fn.Origin().Type().(*types.Signature)
		for i, a := range cl.c.Args {
			if i < sig.Params().Len() && sinks[sig.Params().At(i)] {
				visit(i, a)
			}
		}
	}
	for changed := true; changed; {
		changed = false
		for _, cl := range calls {
			sinkArgs(cl, func(_ int, a ast.Expr) {
				if v := paramVar(cl.info, a); v != nil && !sinks[v] {
					sinks[v] = true
					changed = true
				}
			})
		}
	}
	seen := map[string]bool{}
	add := func(tt types.Type) {
		if _, named := tt.(*types.Named); !named {
			return
		}
		if k := tt.String(); !seen[k] {
			seen[k] = true
			p.jsonDyn = append(p.jsonDyn, tt)
		}
	}
	// type arguments of generic function instances, per type parameter
	tpArgs := map[*types.TypeParam][]types.Type{}
	for _, pk := range pkgs {
		for _, id := range sortedInstanceIDs(pk.Info) {
			in := pk.Info.Instances[id]
			fn, ok := pk.Info.Uses[id].(*types.Func)
			if !ok {
				continue
			}
			tps := fn.Origin().Type().(*types.Signature).TypeParams()
			for i := 0; tps != nil && i < tps.Len() && i < in.TypeArgs.Len(); i++ {
				tpArgs[tps.At(i)] = append(tpArgs[tps.At(i)], in.TypeArgs.At(i))
			}
		}
	}
	var argsOf func(tp *types.TypeParam, depth int) []types.Type
	argsOf = func(tp *types.TypeParam, depth int) []types.Type {
		var out []types.Type
		for _, a := range tpArgs[tp] {
			if atp, ok := a.(*types.TypeParam); ok {
				if depth < 4 {
					out = append(out, argsOf(atp, depth+1)...)
				}
				continue
			}
			out = append(out, a)
		}
		return out
	}
	// interface-typed local sinks: the pointers stored into them
	// (var target any = &in, with in of a type-parameter type too)
	addStored := func(tt types.Type) {
		switch x := tt.(type) {
		case *types.Pointer:
			if tp, ok := x.Elem().(*types.TypeParam); ok {
				for _, a := range argsOf(tp, 0) {
					add(a)
				}
				return
			}
			add(x.Elem())
		case *types.TypeParam:
			for _, a := range argsOf(x, 0) {
				if pt, ok := a.(*types.Pointer); ok {
					add(pt.Elem())
				}
			}
		}
	}
	for _, pk := range pkgs {
		info := pk.Info
		for _, f := range pk.Files {
			ast.Inspect(f, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.AssignStmt:
					if len(x.Lhs) != len(x.Rhs) {
						return true
					}
					for i, l := range x.Lhs {
						id, ok := l.(*ast.Ident)
						if !ok {
							continue
						}
						v, _ := info.ObjectOf(id).(*types.Var)
						if v != nil && sinks[v] && !v.IsField() {
							addStored(info.TypeOf(x.Rhs[i]))
						}
					}
				case *ast.CompositeLit:
					// prototype tables (map[string]any{"k": T{}}) feeding
					// reflect.New(reflect.TypeOf(proto)).Interface()
					if !importsReflect(pk) {
						return true
					}
					var elem types.Type
					switch u := info.TypeOf(x).Underlying().(type) {
					case *types.Map:
						elem = u.Elem()
					case *types.Slice:
						elem = u.Elem()
					}
					if elem == nil || !types.IsInterface(elem) {
						return true
					}
					for _, e := range x.Elts {
						if kv, ok := e.(*ast.KeyValueExpr); ok {
							e = kv.Value
						}
						if cl, ok := ast.Unparen(e).(*ast.CompositeLit); ok {
							if _, st := info.TypeOf(cl).Underlying().(*types.Struct); st {
								add(info.TypeOf(cl))
							}
						}
					}
				case *ast.ValueSpec:
					if len(x.Names) != len(x.Values) {
						return true
					}
					for i, id := range x.Names {
						if v, _ := info.Defs[id].(*types.Var); v != nil && sinks[v] {
							addStored(info.TypeOf(x.Values[i]))
						}
					}
				}
				return true
			})
		}
	}
	for _, cl := range calls {
		sinkArgs(cl, func(_ int, a ast.Expr) {
			tv := cl.info.Types[a]
			pt, ok := tv.Type.(*types.Pointer)
			if !ok {
				return
			}
			if _, named := pt.Elem().(*types.Named); !named {
				if st, ok := pt.Elem().(*types.Struct); ok && st.NumFields() > 0 {
					// &struct{...}{} targets (session.strictPayload(raw,
					// &body)): the hoisted AnonN is per package, so they
					// dispatch only from the calling package
					k := cl.pkg + "|" + pt.Elem().String()
					if !seen[k] {
						seen[k] = true
						p.jsonDynAnon[cl.pkg] = append(p.jsonDynAnon[cl.pkg], pt.Elem())
					}
				}
				return
			}
			if k := pt.Elem().String(); !seen[k] {
				seen[k] = true
				p.jsonDyn = append(p.jsonDyn, pt.Elem())
			}
		})
	}
	return p.jsonDyn
}

// jsonDynCall renders json.Unmarshal(data, v) / dec.Decode(v) for an
// interface-typed v. recv is the mut decoder expression for Decode.
func (t *pkgT) jsonDynCall(data string, target ast.Expr, recv string) string {
	st := t.typeOf(target)
	vis := t.visiblePkgs()
	name := "go2v_ju_dyn_" + mangle(t.vType(st))
	if recv != "" {
		name += "_s"
	}
	if _, done := t.helpers[name]; !done {
		t.addHelper(name, "")
		var b strings.Builder
		if recv != "" {
			fmt.Fprintf(&b, "fn %s(mut d %s.Decoder, x %s) ! {\n", name, jmod, t.vType(st))
		} else {
			fmt.Fprintf(&b, "fn %s(data []u8, x %s) ! {\n", name, t.vType(st))
		}
		targets := append(append([]types.Type{}, t.prog.jsonDynTargets()...), t.prog.jsonDynAnon[t.pkg.Path()]...)
		for _, el := range targets {
			if n, ok := el.(*types.Named); ok {
				if t.prog.mentionsPruned(el) {
					continue // declaration dropped as unused
				}
				if pk := n.Obj().Pkg(); pk != t.pkg && !vis[pk] {
					continue // not importable from here
				}
				if !n.Obj().Exported() && n.Obj().Pkg() != t.pkg {
					continue
				}
			}
			ct := types.NewPointer(el)
			if !types.AssignableTo(ct, st) {
				continue
			}
			h := t.jsonUnmarshalHelper(el)
			test := t.ifaceTest("x", st, ct)
			if t.ptrBoxName(ct) != "" && !strings.Contains(test, "||") {
				// pointers converted inside generic bodies keep V's
				// value index (a value target is a Go error anyway)
				test = "(" + test + " || " + t.tix("x", st) + " == typeof[" + t.vType(el) + "]().idx)"
			}
			fmt.Fprintf(&b, "\tif %s {\n\t\tmut p := %s\n", test, t.ifaceExtract("x", st, ct))
			arg := "mut p"
			if t.jsonByRefT(el) {
				arg = "p"
			}
			if recv != "" {
				fmt.Fprintf(&b, "\t\t%s_s(mut d, %s)!\n\t\treturn\n\t}\n", h, arg)
			} else {
				fmt.Fprintf(&b, "\t\t%s(data, %s)!\n\t\treturn\n\t}\n", h, arg)
			}
		}
		b.WriteString("\treturn error('json: go2v has no decoder for this dynamic target type')\n}\n")
		t.helpers[name] = b.String()
	}
	if recv != "" {
		return name + "(mut " + recv + ", " + t.expr(target) + ")"
	}
	return name + "(" + data + ", " + t.expr(target) + ")"
}

// importsReflect reports whether pk imports package reflect.
func importsReflect(pk *Package) bool {
	for _, im := range pk.Types.Imports() {
		if im.Path() == "reflect" {
			return true
		}
	}
	return false
}
