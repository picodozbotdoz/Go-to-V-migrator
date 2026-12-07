package transpiler

import (
	"go/ast"
	"go/token"
	"go/types"
	"io/fs"
	"strings"
)

// stdMutCalls lists stdlib functions that mutate their first argument.
var stdMutCalls = map[string]bool{
	"encoding/json.Indent": true, "encoding/json.Compact": true, "encoding/json.HTMLEscape": true,
	"sort.Ints": true, "sort.Strings": true, "maps.Copy": true, "sort.Float64s": true, "sort.Slice": true,
	"sort.SliceStable": true, "sort.Sort": true, "sort.Stable": true, "slices.Sort": true,
	"slices.SortFunc": true, "slices.Reverse": true, "slices.SortStableFunc": true,
	"container/heap.Init": true, "container/heap.Push": true, "container/heap.Pop": true,
	"container/heap.Fix": true, "container/heap.Remove": true,
	"io.Reader.Read":             true, // shim interface: read(mut p []u8)
	"io.ReaderAt.ReadAt":         true, // shim interface: read_at(mut p []u8, off i64)
	"os.File.Read":               true,
	"os.File.ReadAt":             true,
	"io/fs.File.Read":            true,
	"net.Conn.Read":              true,
	"net/http.Handler.ServeHTTP": true, // shim interface: serve_http(mut w ResponseWriter, r &Request)
	"net.TCPConn.Read":           true,
	"io.ReadCloser.Read":         true,
	"io.ReadWriter.Read":         true,
	"io.ReadWriteCloser.Read":    true,
	"fmt.Fprintf":                true, // the writer's Write
	"fmt.Fprintln":               true,
	"fmt.Fprint":                 true,
	"slices.Grow":                true, // shim: extends the slice with zero elements
	"io.WriterTo.WriteTo":        true, // shim interface: write_to(mut w Writer) !i64
	"io.ReaderFrom.ReadFrom":     true, // shim interface: read_from(mut r Reader) !i64
}

// stdMutMethods lists stdlib methods with mutable receivers.
var stdMutMethods = map[string]bool{
	"strings.Builder.WriteString": true, "strings.Builder.WriteByte": true,
	"strings.Builder.WriteRune": true, "strings.Builder.Write": true, "strings.Builder.Reset": true,
	"strings.Builder.Grow": true, "strings.Builder.String": true,
	"bytes.Buffer.WriteString": true, "bytes.Buffer.WriteByte": true, "bytes.Buffer.WriteRune": true,
	"bytes.Buffer.Write": true, "bytes.Buffer.Reset": true, "bytes.Buffer.String": true,
	"os.File.Close": true, "os.File.Sync": true, "os.File.Chmod": true, "os.File.Write": true,
	"os.File.WriteString": true, "os.File.Read": true, "os.File.Seek": true,
	"os.File.ReadAt": true, "os.File.WriteAt": true, "os.File.Truncate": true,
	"runtime.Frames.Next": true,
	"io/fs.File.Read":     true, "io/fs.File.Close": true, "os.Root.Close": true,
}

type paramInfo struct {
	fn    *types.Func // nil for closures
	recv  bool
	isPtr bool
	vari  bool // variadic parameter (V forbids `mut ...T`)
	value bool // the function is used as a value: its V type must not change
}

func (t *pkgT) analyzeMut() {
	t.mut = map[types.Object]bool{}
	t.mutParam = map[types.Object]bool{}
	t.copyParm = t.prog.copyParm
	t.globals = map[types.Object]bool{}
	for o := range t.prog.extAssigned {
		if o.Pkg() == t.pkg {
			t.globals[o] = true // assigned from another package
		}
	}
	t.mutRecvMethods = t.prog.mutRecv
	t.funcValues = map[*types.Func]bool{}
	t.mutParam = t.prog.mutParam
	// V consts cannot hold fn literals: such package vars (often hooks other
	// packages reassign, like zerolog.LevelFieldMarshalFunc) stay globals
	for _, f := range t.files {
		for _, d := range f.Decls {
			gd, ok := d.(*ast.GenDecl)
			if !ok || gd.Tok != token.VAR {
				continue
			}
			for _, sp := range gd.Specs {
				vs := sp.(*ast.ValueSpec)
				for i, v := range vs.Values {
					if _, isLit := ast.Unparen(v).(*ast.FuncLit); isLit && i < len(vs.Names) {
						if obj := t.info.Defs[vs.Names[i]]; obj != nil {
							t.globals[obj] = true
						}
					}
					if u, isAddr := ast.Unparen(v).(*ast.UnaryExpr); isAddr && u.Op == token.AND && i < len(vs.Names) && vs.Names[i].IsExported() {
						// an exported pointer (websocket.DefaultDialer): other
						// packages may write through it, which a V const forbids
						if obj := t.info.Defs[vs.Names[i]]; obj != nil {
							t.globals[obj] = true
						}
					}
					arrOfSliced := false
					if i < len(vs.Names) {
						if obj := t.info.Defs[vs.Names[i]]; obj != nil {
							if at, ok := obj.Type().Underlying().(*types.Array); ok && !t.loweredArray(at) {
								if et, ok := at.Elem().Underlying().(*types.Array); ok && t.loweredArray(et) {
									// V emits a fixed array of dynamic arrays as a
									// static C initializer, which C rejects
									arrOfSliced = true
								}
							}
						}
					}
					if t.callsFunc(v) || t.refsPkgVar(v) || arrOfSliced || t.nestedFixedArrLit(v) {
						// V orders consts by direct references only; a
						// function-call initializer may read other package
						// vars (edwards25519's identity needs feOne), so it
						// runs in the module init in Go's InitOrder
						names := vs.Names
						if len(vs.Values) == len(vs.Names) {
							names = vs.Names[i : i+1]
						}
						for _, nm := range names {
							if obj := t.info.Defs[nm]; obj != nil {
								t.globals[obj] = true
							}
						}
					}
				}
			}
		}
	}
	params := map[types.Object]paramInfo{}
	var bodies []ast.Node
	for _, f := range t.files {
		for _, d := range f.Decls {
			fd, ok := d.(*ast.FuncDecl)
			if !ok || fd.Body == nil {
				continue
			}
			fobj := t.info.Defs[fd.Name].(*types.Func)
			sig := fobj.Type().(*types.Signature)
			if r := sig.Recv(); r != nil {
				_, isPtr := r.Type().(*types.Pointer)
				params[r] = paramInfo{fn: fobj, recv: true, isPtr: isPtr}
			}
			for i := 0; i < sig.Params().Len(); i++ {
				params[sig.Params().At(i)] = paramInfo{fn: fobj, vari: sig.Variadic() && i == sig.Params().Len()-1, value: t.funcValues[fobj] || t.prog.foreignFuncValues[fobj] || (sig.Recv() != nil && t.prog.ifaceMethods[fobj.Name()])}
			}
			bodies = append(bodies, fd)
		}
		// functions used as values (not called)
		called := map[*ast.Ident]bool{}
		ast.Inspect(f, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				switch fn := ast.Unparen(c.Fun).(type) {
				case *ast.Ident:
					called[fn] = true
				case *ast.SelectorExpr:
					called[fn.Sel] = true
				case *ast.IndexExpr:
					if id, ok := fn.X.(*ast.Ident); ok {
						called[id] = true
					}
				}
			}
			return true
		})
		ast.Inspect(f, func(n ast.Node) bool {
			id, ok := n.(*ast.Ident)
			if !ok || called[id] {
				return true
			}
			if fo, ok := t.info.Uses[id].(*types.Func); ok && fo.Pkg() == t.pkg {
				// functions and method values (mux.HandleFunc("/", s.handler))
				// keep their V type: no mut params
				t.funcValues[fo] = true
			}
			return true
		})
		// package var initialisers may contain closures
		bodies = append(bodies, f)
	}
	// closure params
	for _, b := range bodies {
		ast.Inspect(b, func(n ast.Node) bool {
			if fl, ok := n.(*ast.FuncLit); ok {
				sig := t.info.Types[fl].Type.(*types.Signature)
				for i := 0; i < sig.Params().Len(); i++ {
					params[sig.Params().At(i)] = paramInfo{vari: sig.Variadic() && i == sig.Params().Len()-1, value: true}
				}
			}
			return true
		})
	}

	t.paramSet = map[types.Object]bool{}
	for p := range params {
		t.paramSet[p] = true
	}
	defer t.analyzeBoxes()
	// params captured by closures are copied: a `mut` param is a pointer to
	// the caller's variable, which a closure run later would outlive
	captured := map[types.Object]bool{}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			fl, ok := n.(*ast.FuncLit)
			if !ok {
				return true
			}
			ast.Inspect(fl.Body, func(m ast.Node) bool {
				if id, ok := m.(*ast.Ident); ok {
					if obj := t.info.Uses[id]; obj != nil && t.paramSet[obj] && (obj.Pos() < fl.Pos() || obj.Pos() >= fl.End()) {
						captured[obj] = true
					}
				}
				return true
			})
			return true
		})
	}
	changed := true
	t.assigned = map[types.Object]bool{}
	markAssigned := func(obj types.Object) {
		if obj == nil {
			return
		}
		t.assigned[obj] = true
		if _, ok := params[obj]; ok {
			if !t.copyParm[obj] {
				t.copyParm[obj] = true
			}
			t.mut[obj] = true
			return
		}
		if obj.Parent() == t.pkg.Scope() {
			t.globals[obj] = true
			return
		}
		if t.markForeignGlobal(obj) {
			return
		}
		t.mut[obj] = true
	}
	// markContent marks the root of e as having its contents mutated.
	var markContent func(e ast.Expr)
	markContent = func(e ast.Expr) {
		root, viaRef := t.rootIdent(e)
		if root == nil {
			return
		}
		obj := t.info.Uses[root]
		if obj == nil {
			obj = t.info.Defs[root]
		}
		if obj == nil {
			return
		}
		if _, isVar := obj.(*types.Var); !isVar {
			return
		}
		if pi, ok := params[obj]; ok {
			t.mut[obj] = true
			if pi.recv {
				if pi.isPtr {
					if !t.mutRecvMethods[pi.fn] {
						t.mutRecvMethods[pi.fn] = true
						changed = true
					}
				} else if _, isMap := obj.Type().Underlying().(*types.Map); isMap {
					// a value-receiver method writing its map must reach the
					// caller's map (a V copy may not): make the receiver mut
					if !t.mutRecvMethods[pi.fn] {
						t.mutRecvMethods[pi.fn] = true
						changed = true
					}
				} else if !t.copyParm[obj] {
					t.copyParm[obj] = true
				}
				return
			}
			if pt, ok := obj.Type().Underlying().(*types.Pointer); ok {
				if _, isStruct := pt.Elem().Underlying().(*types.Struct); !isStruct {
					// writes go through unsafe deref; a mutable copy of the
					// pointer lets mut methods be called on it
					if !pi.recv {
						t.copyParm[obj] = true
					}
					return
				}
			}
			if pi.vari || pi.value || (pi.fn != nil && t.funcValues[pi.fn]) {
				t.copyParm[obj] = true
				return
			}
			if captured[obj] {
				t.copyParm[obj] = true
				return
			}
			if pi.fn != nil && t.shimIfaceImpl(pi.fn) && !(t.shimIfaceMutParam(pi.fn, 0) && firstParam(pi.fn, obj)) {
				// implements a shim interface method (http.RoundTripper):
				// its V parameter types are fixed by the shim
				t.copyParm[obj] = true
				return
			}
			if _, isTP := obj.Type().(*types.TypeParam); isTP && !pi.recv {
				// `mut p T` with T = &X makes V expect &&X: copy instead
				// (Go passes the value anyway)
				t.copyParm[obj] = true
				return
			}
			switch obj.Type().Underlying().(type) {
			case *types.Pointer, *types.Slice, *types.Map, *types.Interface:
				if !t.mutParam[obj] && !t.copyParm[obj] {
					t.mutParam[obj] = true
					changed = true
				}
			default:
				if viaRef {
					if !t.mutParam[obj] {
						t.mutParam[obj] = true
						changed = true
					}
				} else {
					t.copyParm[obj] = true
				}
			}
			return
		}
		if obj.Parent() == t.pkg.Scope() {
			t.globals[obj] = true
			return
		}
		t.mut[obj] = true
	}
	rangeMut := map[*ast.RangeStmt]bool{}
	for changed {
		changed = false
		for _, b := range bodies {
			ast.Inspect(b, func(n ast.Node) bool {
				switch s := n.(type) {
				case *ast.AssignStmt:
					for _, l := range s.Lhs {
						if id, ok := l.(*ast.Ident); ok {
							if s.Tok == token.DEFINE {
								if _, isDef := t.info.Defs[id]; isDef {
									continue
								}
							}
							markAssigned(t.info.Uses[id])
						} else if sel, ok := l.(*ast.SelectorExpr); ok && t.isPkgQualified(sel) {
							markAssigned(t.info.Uses[sel.Sel]) // pkg.Var = ...
						} else {
							markContent(l)
						}
					}
				case *ast.IncDecStmt:
					if id, ok := ast.Unparen(s.X).(*ast.Ident); ok {
						markAssigned(t.info.Uses[id])
					} else {
						markContent(s.X)
					}
				case *ast.RangeStmt:
					if id, ok := s.Value.(*ast.Ident); ok && s.Tok == token.DEFINE {
						if obj := t.info.Defs[id]; obj != nil && t.mut[obj] && !t.assigned[obj] && !rangeMut[s] {
							if _, isPtr := obj.Type().Underlying().(*types.Pointer); isPtr {
								rangeMut[s] = true
								changed = true
								markContent(s.X)
							}
						}
					}
					if s.Tok == token.ASSIGN {
						for _, e := range []ast.Expr{s.Key, s.Value} {
							if id, ok := e.(*ast.Ident); ok {
								markAssigned(t.info.Uses[id])
							} else if e != nil {
								markContent(e)
							}
						}
					}
				case *ast.UnaryExpr:
					if s.Op == token.AND {
						sliceElem := false
						if ix, ok := ast.Unparen(s.X).(*ast.IndexExpr); ok {
							// &x[i] of a slice: emitted as unsafe { &x[i] },
							// which needs no mut slice (it shares storage)
							// (params only: locals may still be written as x[i] by
							// helpers such as errors.As targets)
							if _, isSl := t.typeOf(ix.X).Underlying().(*types.Slice); isSl {
								if root, _ := t.rootIdent(ix.X); root != nil {
									_, sliceElem = params[t.info.Uses[root]]
								}
							}
						}
						if _, isLit := s.X.(*ast.CompositeLit); !isLit && !sliceElem {
							markContent(s.X)
							if id, ok := ast.Unparen(s.X).(*ast.Ident); ok {
								if obj := t.info.Uses[id]; obj != nil && obj.Parent() != t.pkg.Scope() {
									t.mut[obj] = true
								}
							}
						}
					}
				case *ast.CallExpr:
					t.markCallMut(s, markContent, params)
				}
				return true
			})
		}
	}
}

// analyzeBoxes finds locals shared with closures that are mutated; Go
// closures capture by reference, V by value, so these live in a heap box.
func (t *pkgT) analyzeBoxes() {
	// method values bound to a receiver require the type to live on the heap in V
	t.heapTypes = t.prog.heapTypes
	called := map[ast.Expr]bool{}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			if c, ok := n.(*ast.CallExpr); ok {
				called[ast.Unparen(c.Fun)] = true
			}
			return true
		})
	}
	for sel, s := range t.info.Selections {
		if s.Kind() != types.MethodVal || called[sel] {
			continue
		}
		if named, ok := derefType(s.Recv()).(*types.Named); ok {
			t.heapTypes[named.Obj()] = true
		}
	}
	// struct types whose pointers are stored in fields, slices or maps: V's
	// escape checks reject storing such pointers unless the type is @[heap]
	markStored := func(tt types.Type) {
		if p, ok := tt.(*types.Pointer); ok {
			if named, ok := p.Elem().(*types.Named); ok && named.Obj().Pkg() != nil {
				if _, isStruct := named.Underlying().(*types.Struct); isStruct {
					t.heapTypes[named.Obj()] = true
				}
			}
		}
	}
	for _, tv := range t.info.Types {
		if !tv.IsType() {
			continue
		}
		switch u := tv.Type.Underlying().(type) {
		case *types.Struct:
			for i := 0; i < u.NumFields(); i++ {
				markStored(u.Field(i).Type())
			}
		case *types.Slice:
			markStored(u.Elem())
		case *types.Map:
			markStored(u.Elem())
		}
	}
	t.boxed = map[types.Object]bool{}
	t.boxDeclared = map[types.Object]bool{}
	loopVars := map[types.Object]bool{}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			switch s := n.(type) {
			case *ast.ForStmt:
				if as, ok := s.Init.(*ast.AssignStmt); ok {
					for _, l := range as.Lhs {
						if id, ok := l.(*ast.Ident); ok && t.info.Defs[id] != nil {
							loopVars[t.info.Defs[id]] = true
						}
					}
				}
			case *ast.RangeStmt:
				for _, e := range []ast.Expr{s.Key, s.Value} {
					if id, ok := e.(*ast.Ident); ok && t.info.Defs[id] != nil {
						loopVars[t.info.Defs[id]] = true
					}
				}
			}
			return true
		})
	}
	// V keeps an interface-typed local on the stack even when its address
	// escapes (&x), so such locals live in a heap box.
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			u, ok := n.(*ast.UnaryExpr)
			if !ok || u.Op != token.AND {
				return true
			}
			id, ok := ast.Unparen(u.X).(*ast.Ident)
			if !ok {
				return true
			}
			obj, ok := t.info.Uses[id].(*types.Var)
			if !ok || obj.IsField() || obj.Parent() == t.pkg.Scope() || obj.Pkg() != t.pkg || loopVars[obj] {
				return true
			}
			if _, isParam := t.paramSet[obj]; isParam {
				return true
			}
			if types.IsInterface(obj.Type()) && !isErrorType(obj.Type()) {
				t.boxed[obj] = true
			}
			return true
		})
	}
	namedRes := map[types.Object]bool{}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			var ft *ast.FuncType
			switch d := n.(type) {
			case *ast.FuncDecl:
				ft = d.Type
			case *ast.FuncLit:
				ft = d.Type
			}
			if ft != nil && ft.Results != nil {
				for _, fld := range ft.Results.List {
					for _, nm := range fld.Names {
						if o := t.info.Defs[nm]; o != nil {
							namedRes[o] = true
						}
					}
				}
			}
			return true
		})
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			fl, ok := n.(*ast.FuncLit)
			if !ok {
				return true
			}
			ast.Inspect(fl.Body, func(m ast.Node) bool {
				id, ok := m.(*ast.Ident)
				if !ok {
					return true
				}
				obj, ok := t.info.Uses[id].(*types.Var)
				if !ok || obj.IsField() || obj.Parent() == t.pkg.Scope() || obj.Pkg() != t.pkg {
					return true
				}
				if obj.Pos() >= fl.Pos() && obj.Pos() < fl.End() {
					return true
				}
				if namedRes[obj] {
					t.boxed[obj] = true
					return true
				}
				if (t.mut[obj] || t.mutParam[obj]) && !loopVars[obj] && !t.copyParm[obj] {
					if _, isParam := t.paramSet[obj]; !isParam {
						t.boxed[obj] = true
					}
				}
				return true
			})
			return true
		})
	}
}

func (t *pkgT) markCallMut(c *ast.CallExpr, markContent func(ast.Expr), params map[types.Object]paramInfo) {
	fun := ast.Unparen(c.Fun)
	if t.isPrintCall(fun) {
		// fmt calls String/Error implicitly
		for _, a := range c.Args {
			if t.fmtMethodMut(t.typeOf(a)) {
				markContent(a)
			}
		}
	}
	// builtins
	if id, ok := fun.(*ast.Ident); ok {
		if b, ok := t.info.Uses[id].(*types.Builtin); ok {
			switch b.Name() {
			case "delete", "copy", "clear":
				if len(c.Args) > 0 {
					markContent(c.Args[0])
				}
			}
			return
		}
	}
	if sel, ok := fun.(*ast.SelectorExpr); ok {
		if s := t.info.Selections[sel]; s != nil && s.Kind() == types.MethodVal {
			m := s.Obj().(*types.Func)
			_, tpRecv := s.Recv().(*types.TypeParam)
			if t.mutRecvMethods[m.Origin()] || t.stdMethodMut(m) || ((types.IsInterface(s.Recv()) || isIfaceMethod(m)) && t.ifaceMethodMut(m)) || tpRecv {
				// (a type parameter's instantiation may take a mut receiver)
				markContent(sel.X)
			}
		} else if id, ok := sel.X.(*ast.Ident); ok {
			if pn, ok := t.info.Uses[id].(*types.PkgName); ok {
				if stdMutCalls[pn.Imported().Path()+"."+sel.Sel.Name] && len(c.Args) > 0 {
					markContent(c.Args[0])
				}
				if pn.Imported().Path() == jsonPkg && sel.Sel.Name == "Unmarshal" && len(c.Args) == 2 && !types.IsInterface(t.typeOf(c.Args[1])) {
					markContent(c.Args[1]) // decodes through the pointer
				}
			}
		}
	}
	if sel, ok := fun.(*ast.SelectorExpr); ok && len(c.Args) > 0 {
		// e.g. r.WriteTo(w) where WriteTo implements io.WriterTo, whose
		// V signature takes `mut w`: the argument is passed as mut
		if fn, ok := t.info.Uses[sel.Sel].(*types.Func); ok && fn.Type().(*types.Signature).Recv() != nil && t.shimIfaceMutParam(fn.Origin(), 0) {
			markContent(c.Args[0])
		}
	}
	if len(c.Args) > 0 && t.shimMutCall(c) {
		markContent(c.Args[0]) // e.g. conn.Read(buf) on a shim interface
	}
	// arguments passed to mut params
	sig, ok := t.info.Types[c.Fun].Type.(*types.Signature)
	if !ok {
		return
	}
	for i, a := range c.Args {
		if i >= sig.Params().Len() {
			break
		}
		p := sig.Params().At(i)
		// calls to generic functions record the instantiated signature:
		// its parameter objects differ from the declaration's, which mut
		// inference is keyed on. Origin bridges back.
		if o := p.Origin(); o != nil {
			p = o
		}
		if t.mutParam[p] {
			markContent(a)
			if u, ok := ast.Unparen(a).(*ast.UnaryExpr); ok && u.Op == token.AND {
				if ix, ok := ast.Unparen(u.X).(*ast.IndexExpr); ok {
					// f(&s[i]) with f's param mut: rendered `mut s[i]`
					markContent(ix.X)
				}
			}
		}
	}
}

func (t *pkgT) stdMethodMut(m *types.Func) bool {
	sig := m.Type().(*types.Signature)
	if sig.Recv() == nil {
		return false
	}
	rt := derefType(sig.Recv().Type())
	named, ok := rt.(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return false
	}
	if types.IsInterface(named) {
		// shim interfaces: as declared in the shim's V source
		pk := t.prog.pkgOf(named.Obj().Pkg())
		if pk == nil || pk.Mode != modeShim {
			return stdMutMethods[named.Obj().Pkg().Path()+"."+named.Obj().Name()+"."+m.Name()] // mapped (io/fs.File)
		}
		iname := named.Obj().Name()
		shimIfaceMethodMut(pk.VMod, iname, "")
		if len(shimIfaceMut[pk.VMod+"."+iname]) == 0 {
			iname = t.objName(named.Obj()) // net.Error is go_net.Error_
		}
		return shimIfaceMethodMut(pk.VMod, iname, t.objName(m))
	}
	if pk := t.prog.pkgOf(named.Obj().Pkg()); pk != nil && pk.Mode == modeShim {
		_, isPtr := sig.Recv().Type().(*types.Pointer)
		return isPtr
	}
	return stdMutMethods[named.Obj().Pkg().Path()+"."+named.Obj().Name()+"."+m.Name()]
}

// rootIdent finds the variable at the root of a selector/index chain.
// viaRef reports whether the chain dereferences a pointer, slice or map.
func (t *pkgT) rootIdent(e ast.Expr) (*ast.Ident, bool) {
	viaRef := false
	for {
		switch x := e.(type) {
		case *ast.Ident:
			return x, viaRef
		case *ast.ParenExpr:
			e = x.X
		case *ast.SelectorExpr:
			if id, ok := x.X.(*ast.Ident); ok {
				if _, isPkg := t.info.Uses[id].(*types.PkgName); isPkg {
					return nil, false
				}
			}
			if tv, ok := t.info.Types[x.X]; ok {
				if _, isPtr := tv.Type.Underlying().(*types.Pointer); isPtr {
					viaRef = true
				}
			}
			e = x.X
		case *ast.IndexExpr:
			if tv, ok := t.info.Types[x.X]; ok {
				switch tv.Type.Underlying().(type) {
				case *types.Slice, *types.Map, *types.Pointer:
					viaRef = true
				}
			}
			e = x.X
		case *ast.StarExpr:
			viaRef = true
			e = x.X
		case *ast.SliceExpr:
			viaRef = true
			e = x.X
		default:
			return nil, false
		}
	}
}

// isPrintCall reports whether fun is a fmt print function or the panic,
// print or println builtin.
func (t *pkgT) isPrintCall(fun ast.Expr) bool {
	switch f := fun.(type) {
	case *ast.Ident:
		if b, ok := t.info.Uses[f].(*types.Builtin); ok {
			switch b.Name() {
			case "panic", "print", "println":
				return true
			}
		}
	case *ast.SelectorExpr:
		if id, ok := f.X.(*ast.Ident); ok {
			if pn, ok := t.info.Uses[id].(*types.PkgName); ok && pn.Imported().Path() == "fmt" {
				return true
			}
		}
	}
	return false
}

// fmtMethodMut reports whether formatting a value of type tt calls a
// mutating String or Error method.
func (t *pkgT) fmtMethodMut(tt types.Type) bool {
	if tt == nil {
		return false
	}
	for _, name := range []string{"String", "Error"} {
		obj, _, _ := types.LookupFieldOrMethod(tt, true, nil, name)
		m, ok := obj.(*types.Func)
		if !ok {
			continue
		}
		if types.IsInterface(tt) {
			if t.ifaceMethodMut(m) {
				return true
			}
		} else if t.mutRecvMethods[m.Origin()] {
			return true
		}
	}
	return false
}

// markForeignGlobal records an assignment to another package's variable:
// its owner must keep it a V global (not a const).
func (t *pkgT) markForeignGlobal(obj types.Object) bool {
	v, ok := obj.(*types.Var)
	if !ok || v.Pkg() == nil || v.Pkg() == t.pkg || v.Parent() != v.Pkg().Scope() {
		return false
	}
	if t.prog.extAssigned == nil {
		t.prog.extAssigned = map[types.Object]bool{}
	}
	t.prog.extAssigned[obj] = true
	if ot := t.prog.tOf[v.Pkg()]; ot != nil && ot.globals != nil {
		ot.globals[obj] = true
	}
	return true
}

// isPkgQualified reports whether sel is a package-qualified identifier.
func (t *pkgT) isPkgQualified(sel *ast.SelectorExpr) bool {
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	_, isPkg := t.info.Uses[id].(*types.PkgName)
	return isPkg
}

var shimIfaceMut = map[string]map[string]bool{}

// shimIfaceLines: the declaration line of each shim interface method.
var shimIfaceLines = map[string]map[string]string{}

// shimIfaceMethodMut reports whether shim interface iface in module vmod
// declares method under its `mut:` section. Unknown methods count as mut.
func shimIfaceMethodMut(vmod, iface, method string) bool {
	key := vmod + "." + iface
	ms, ok := shimIfaceMut[key]
	if !ok {
		ms = map[string]bool{}
		shimIfaceMut[key] = ms // (cycle guard; filled below)
		ents, _ := fs.ReadDir(vlib, "vlib/"+vmod)
		for _, e := range ents {
			b, err := fs.ReadFile(vlib, "vlib/"+vmod+"/"+e.Name())
			if err != nil {
				continue
			}
			lines := strings.Split(string(b), "\n")
			for i, l := range lines {
				if strings.TrimSpace(l) != "pub interface "+iface+" {" {
					continue
				}
				inMut := false
				for _, ml := range lines[i+1:] {
					tl := strings.TrimSpace(ml)
					if tl == "}" {
						break
					}
					if tl == "mut:" {
						inMut = true
						continue
					}
					if c := strings.Index(tl, "//"); c >= 0 {
						tl = strings.TrimSpace(tl[:c])
					}
					if tl != "" && !strings.ContainsAny(tl, "( ") {
						// an embedded interface: its methods are ours too
						emod, ename := vmod, tl
						if d := strings.LastIndexByte(tl, '.'); d > 0 {
							emod, ename = tl[:d], tl[d+1:]
						}
						shimIfaceMethodMut(emod, ename, "")
						ekey := emod + "." + ename
						for k, v := range shimIfaceMut[ekey] {
							if _, have := ms[k]; !have {
								ms[k] = v
								if shimIfaceLines[key] == nil {
									shimIfaceLines[key] = map[string]string{}
								}
								shimIfaceLines[key][k] = shimIfaceLines[ekey][k]
							}
						}
						continue
					}
					if j := strings.Index(tl, "("); j > 0 {
						ms[tl[:j]] = inMut
						if shimIfaceLines[key] == nil {
							shimIfaceLines[key] = map[string]string{}
						}
						shimIfaceLines[key][tl[:j]] = tl
					}
				}
			}
		}
		shimIfaceMut[key] = ms
	}
	isMut, found := ms[method]
	return isMut || !found
}

// shimIfaceLacks reports whether m is a method of a shim interface whose
// hand-written V declaration omits it (reflect.Type.NumIn etc.), so a
// forwarder to it cannot be emitted.
func (t *pkgT) shimIfaceLacks(m *types.Func) bool {
	sig := m.Type().(*types.Signature)
	if sig.Recv() == nil {
		return false
	}
	named, ok := derefType(sig.Recv().Type()).(*types.Named)
	if !ok || named.Obj().Pkg() == nil || !types.IsInterface(named) {
		return false
	}
	pk := t.prog.pkgOf(named.Obj().Pkg())
	if pk == nil || pk.Mode != modeShim {
		return false
	}
	shimIfaceMethodMut(pk.VMod, named.Obj().Name(), "")
	ms := shimIfaceMut[pk.VMod+"."+named.Obj().Name()]
	if len(ms) == 0 {
		return false // interface not found in the shim: keep old behavior
	}
	_, found := ms[t.objName(m)]
	return !found
}

// callsFunc reports whether e calls a declared function or method (not a
// conversion or builtin), so evaluating it may read package state.
func (t *pkgT) callsFunc(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if found {
			return false
		}
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		c, ok := n.(*ast.CallExpr)
		if !ok {
			return true
		}
		if tv, ok := t.info.Types[c.Fun]; ok && tv.IsType() {
			return true
		}
		var id *ast.Ident
		switch f := ast.Unparen(c.Fun).(type) {
		case *ast.Ident:
			id = f
		case *ast.SelectorExpr:
			id = f.Sel
		case *ast.IndexExpr:
			if x, ok := f.X.(*ast.Ident); ok {
				id = x
			}
		}
		if id != nil {
			if _, isB := t.info.Uses[id].(*types.Builtin); isB {
				return true
			}
			if fn, isF := t.info.Uses[id].(*types.Func); isF && fn.Pkg() != nil && fn.Pkg() != t.pkg && !t.isTranslated(fn.Pkg().Path()) && fn.Pkg().Path() != "reflect" {
				return true // mapped/shim std calls read no Go package vars (reflect reads the registry filled by module inits)
			}
		}
		found = true
		return false
	})
	return found
}

// refsPkgVar reports whether e reads a package-level variable of this
// package. V's const sort ignores references inside unsafe blocks (which
// go2v uses for aliasing), so such initializers run in the module init in
// Go's InitOrder instead.
func (t *pkgT) refsPkgVar(e ast.Expr) bool {
	found := false
	ast.Inspect(e, func(n ast.Node) bool {
		if found {
			return false
		}
		if _, isLit := n.(*ast.FuncLit); isLit {
			return false
		}
		if id, ok := n.(*ast.Ident); ok {
			if v, ok := t.info.Uses[id].(*types.Var); ok && v.Pkg() == t.pkg && v.Parent() == t.pkg.Scope() {
				found = true
			}
		}
		return true
	})
	return found
}

func firstParam(fn *types.Func, obj types.Object) bool {
	sig := fn.Type().(*types.Signature)
	return sig.Params().Len() > 0 && sig.Params().At(0) == obj
}
