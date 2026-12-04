package transpiler

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
)

// boxedTypes finds the named types whose values (bit 1) or pointers (bit 2)
// are converted to an interface somewhere in the translated program, plus
// every type argument of a generic instance (generic bodies may box T).
// The any-dispatchers (fmt, %T, ==, json) list only these: listing every
// type of every visible package made the full picoclaw build ~30 MB of
// dispatch code that V's parser could not hold in memory.
func (p *Program) boxedTypes() map[*types.TypeName]uint8 {
	if p.boxed != nil {
		return p.boxed
	}
	p.boxed = map[*types.TypeName]uint8{}
	var markT func(src types.Type)
	markT = func(src types.Type) {
		src = types.Unalias(src)
		bit := uint8(1)
		if pt, ok := src.(*types.Pointer); ok {
			src, bit = types.Unalias(pt.Elem()), 2
		}
		if n, ok := src.(*types.Named); ok {
			p.boxed[n.Origin().Obj()] |= bit
			if ta := n.TypeArgs(); ta != nil {
				for i := 0; i < ta.Len(); i++ {
					markT(ta.At(i))
				}
			}
		}
	}
	for _, pk := range p.Pkgs {
		if pk.Mode != modeTranslate || pk.Info == nil {
			continue
		}
		info := pk.Info
		typeOf := func(e ast.Expr) types.Type {
			if tv, ok := info.Types[e]; ok {
				return tv.Type
			}
			if id, ok := e.(*ast.Ident); ok {
				if o := info.ObjectOf(id); o != nil {
					return o.Type()
				}
			}
			return nil
		}
		conv := func(e ast.Expr, dst types.Type) {
			if dst == nil || e == nil {
				return
			}
			if _, ok := dst.Underlying().(*types.Interface); !ok {
				return
			}
			st := typeOf(e)
			if st == nil || types.IsInterface(st) {
				return
			}
			markT(st)
		}
		for _, inst := range info.Instances {
			for i := 0; i < inst.TypeArgs.Len(); i++ {
				markT(inst.TypeArgs.At(i))
			}
		}
		for _, f := range pk.Files {
			var sigs []*types.Signature
			ast.Inspect(f, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.FuncDecl:
					if o, ok := info.Defs[x.Name].(*types.Func); ok && x.Body != nil {
						sigs = append(sigs, o.Type().(*types.Signature))
						ast.Inspect(x.Body, func(m ast.Node) bool {
							if r, ok := m.(*ast.ReturnStmt); ok {
								sg := sigs[len(sigs)-1]
								if len(r.Results) == sg.Results().Len() {
									for i, e := range r.Results {
										conv(e, sg.Results().At(i).Type())
									}
								}
							}
							if fl, ok := m.(*ast.FuncLit); ok {
								if sg, ok := typeOf(fl).(*types.Signature); ok {
									sigs = append(sigs, sg)
									ast.Inspect(fl.Body, func(k ast.Node) bool {
										if r, ok := k.(*ast.ReturnStmt); ok && len(r.Results) == sg.Results().Len() {
											for i, e := range r.Results {
												conv(e, sg.Results().At(i).Type())
											}
										}
										_, nested := k.(*ast.FuncLit)
										return !nested || k == fl
									})
									sigs = sigs[:len(sigs)-1]
								}
							}
							return true
						})
						sigs = sigs[:len(sigs)-1]
					}
				case *ast.CallExpr:
					ft := typeOf(x.Fun)
					if tv, ok := info.Types[x.Fun]; ok && tv.IsType() {
						if len(x.Args) == 1 {
							conv(x.Args[0], tv.Type)
						}
						return true
					}
					sg, ok := ft.(*types.Signature)
					if !ok {
						return true
					}
					np := sg.Params().Len()
					for i, a := range x.Args {
						var pt types.Type
						switch {
						case sg.Variadic() && i >= np-1 && !x.Ellipsis.IsValid():
							if sl, ok := sg.Params().At(np - 1).Type().(*types.Slice); ok {
								pt = sl.Elem()
							}
						case i < np:
							pt = sg.Params().At(i).Type()
						}
						conv(a, pt)
					}
				case *ast.AssignStmt:
					if len(x.Lhs) == len(x.Rhs) {
						for i := range x.Lhs {
							conv(x.Rhs[i], typeOf(x.Lhs[i]))
						}
					}
				case *ast.ValueSpec:
					if x.Type != nil && len(x.Values) == len(x.Names) {
						for i := range x.Names {
							conv(x.Values[i], typeOf(x.Type))
						}
					}
				case *ast.SendStmt:
					if ch, ok := typeOf(x.Chan).Underlying().(*types.Chan); ok {
						conv(x.Value, ch.Elem())
					}
				case *ast.BinaryExpr:
					if x.Op == token.EQL || x.Op == token.NEQ {
						conv(x.X, typeOf(x.Y))
						conv(x.Y, typeOf(x.X))
					}
				case *ast.CompositeLit:
					lt := typeOf(x)
					if lt == nil {
						return true
					}
					switch u := lt.Underlying().(type) {
					case *types.Struct:
						for i, e := range x.Elts {
							if kv, ok := e.(*ast.KeyValueExpr); ok {
								if id, ok := kv.Key.(*ast.Ident); ok {
									if fv, ok := info.Uses[id].(*types.Var); ok {
										conv(kv.Value, fv.Type())
									}
								}
							} else if i < u.NumFields() {
								conv(e, u.Field(i).Type())
							}
						}
					case *types.Slice, *types.Array, *types.Map:
						var et, kt types.Type
						switch v := u.(type) {
						case *types.Slice:
							et = v.Elem()
						case *types.Array:
							et = v.Elem()
						case *types.Map:
							et, kt = v.Elem(), v.Key()
						}
						for _, e := range x.Elts {
							if kv, ok := e.(*ast.KeyValueExpr); ok {
								conv(kv.Key, kt)
								conv(kv.Value, et)
							} else {
								conv(e, et)
							}
						}
					}
				}
				return true
			})
		}
	}
	return p.boxed
}

// methodByNameNames returns the method names that translated code passes to
// reflect.Value.MethodByName, the only users of the per-type call0 method
// stubs; all is true when some use has a computed name or goes through
// Method(i). call0 stubs only cover these names: on the full picoclaw build
// stubs for every zero-argument method were most of the reflect code.
func (p *Program) methodByNameNames() (map[string]bool, bool) {
	if p.mbnNames != nil {
		return p.mbnNames, p.mbnAll
	}
	p.mbnNames = map[string]bool{}
	for _, pk := range p.Pkgs {
		if pk.Mode != modeTranslate || pk.Info == nil {
			continue
		}
		info := pk.Info
		fullName := func(id *ast.Ident) string {
			if fn, ok := info.Uses[id].(*types.Func); ok {
				return fn.FullName()
			}
			return ""
		}
		for _, f := range pk.Files {
			constSel := map[*ast.SelectorExpr]bool{}
			ast.Inspect(f, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok || len(call.Args) != 1 {
					return true
				}
				sel, ok := call.Fun.(*ast.SelectorExpr)
				if !ok || fullName(sel.Sel) != "(reflect.Value).MethodByName" {
					return true
				}
				if tv, ok := info.Types[call.Args[0]]; ok && tv.Value != nil && tv.Value.Kind() == constant.String {
					p.mbnNames[constant.StringVal(tv.Value)] = true
					constSel[sel] = true
				}
				return true
			})
			ast.Inspect(f, func(n ast.Node) bool {
				if sel, ok := n.(*ast.SelectorExpr); ok {
					switch fullName(sel.Sel) {
					case "(reflect.Value).Method", "(reflect.Type).Method", "(reflect.Type).MethodByName":
						p.mbnAll = true
					case "(reflect.Value).MethodByName":
						if !constSel[sel] {
							p.mbnAll = true
						}
					}
				}
				return true
			})
		}
	}
	return p.mbnNames, p.mbnAll
}
