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
					calls = append(calls, call{pk.Info, c, fn})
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
	for _, cl := range calls {
		sinkArgs(cl, func(_ int, a ast.Expr) {
			tv := cl.info.Types[a]
			pt, ok := tv.Type.(*types.Pointer)
			if !ok {
				return
			}
			if _, named := pt.Elem().(*types.Named); !named {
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
		for _, el := range t.prog.jsonDynTargets() {
			n := el.(*types.Named)
			if pk := n.Obj().Pkg(); pk != t.pkg && !vis[pk] {
				continue // not importable from here
			}
			if !n.Obj().Exported() && n.Obj().Pkg() != t.pkg {
				continue
			}
			ct := types.NewPointer(el)
			if !types.AssignableTo(ct, st) {
				continue
			}
			h := t.jsonUnmarshalHelper(el)
			fmt.Fprintf(&b, "\tif %s {\n\t\tmut p := %s\n", t.ifaceTest("x", st, ct), t.ifaceExtract("x", st, ct))
			arg := "mut p"
			if jsonByRef(el) {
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
