package transpiler

import (
	"fmt"
	"go/ast"
	"go/types"
	"io/fs"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode"
)

// vKeywords are words that cannot be used as V identifiers.
var vKeywords = map[string]bool{
	"as": true, "asm": true, "assert": true, "atomic": true, "break": true, "const": true,
	"continue": true, "defer": true, "else": true, "enum": true, "false": true, "fn": true,
	"for": true, "go": true, "goto": true, "if": true, "import": true, "in": true,
	"interface": true, "is": true, "isreftype": true, "lock": true, "match": true,
	"module": true, "mut": true, "none": true, "or": true, "pub": true, "return": true,
	"rlock": true, "select": true, "shared": true, "sizeof": true, "spawn": true,
	"static": true, "struct": true, "true": true, "type": true, "typeof": true,
	"sql":   true,
	"union": true, "unsafe": true, "volatile": true, "__global": true, "nil": true,
	"implements": true, "dump": true, "likely": true, "unlikely": true, "chan": true,
	"string": true, "it": true, "err": true, "main": false, "voidptr": true, "byte": true,
	"int": true, "uint": true, "bool": true, "rune": true, "map": true, "array": true, "char": true,
	"i8": true, "i16": true, "i32": true, "i64": true, "u8": true, "u16": true, "u32": true,
	"u64": true, "f32": true, "f64": true, "usize": true, "isize": true, "any": true,
	"thread": true,
}

// vReservedFuncs are V builtins / module names a Go identifier must not shadow.
var vReservedFuncs = map[string]bool{
	"println": true, "print": true, "eprintln": true, "eprint": true, "panic": true,
	"exit": true, "error": true, "copy": true, "free": true, "malloc": true,
	"os": true, "strings": true, "math": true, "strconv": true, "time": true,
	"json": true, "http": true, "io": true, "sync": true, "rand": true, "arrays": true,
	"maps": true, "gort": true, "C": true, "JS": true, "flag": true, "log": true,
	"sort": true, "bits": true, "utf8": true, "errors": true, "fmt": true, "init": true,
}

// vReservedTypes are V builtin type names that user types must not take.
var vReservedTypes = map[string]bool{
	"Error": true, "IError": true, "Option": true, "Result": true, "Array": true,
	"Map": true, "String": true, "None": true, "MessageError": true, "Any": true,
	"Builder": true, "Duration": true, "Time": true,
	"Channel": true, // V 0.5.3 names its chan C struct Channel
}

func snake(s string) string {
	rs := []rune(s)
	var b strings.Builder
	for i, r := range rs {
		if unicode.IsUpper(r) {
			if i > 0 && rs[i-1] != '_' {
				prev := rs[i-1]
				nextLower := i+1 < len(rs) && unicode.IsLower(rs[i+1])
				if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
					b.WriteByte('_')
				}
			}
			b.WriteRune(unicode.ToLower(r))
		} else if r < 128 {
			b.WriteRune(r)
		} else {
			fmt.Fprintf(&b, "u%x", r)
		}
	}
	out := b.String()
	if strings.Trim(out, "_") == "" {
		return "x_"
	}
	for strings.HasPrefix(out, "_") {
		out = out[1:] + "_"
	}
	for strings.Contains(out, "__") {
		out = strings.ReplaceAll(out, "__", "_")
	}
	if out == "" {
		out = "x_"
	}
	return out
}

func pascal(s string) string {
	s = strings.TrimLeft(s, "_")
	if s == "" {
		return "X_"
	}
	rs := []rune(s)
	rs[0] = unicode.ToUpper(rs[0])
	out := strings.ReplaceAll(string(rs), "_", "")
	if len(out) == 1 || vReservedTypes[out] {
		out += "_"
	}
	return out
}

// cReservedGlobal are C names V's own generated code declares as locals
// (a `static bool once` in init functions shadows a global named once).
var cReservedGlobal = map[string]bool{"once": true, "res": true, "indents": true}

// vSpecialMethod are method names V gives fixed meanings (str() string for
// printing, msg()/code() for IError): other Go methods mapping to them get
// a trailing underscore.
var vSpecialMethod = map[string]bool{"str": true, "msg": true, "code": true}

func safeIdent(s string) string {
	if vKeywords[s] || vReservedFuncs[s] {
		return s + "_"
	}
	return s
}

// namer assigns V names to Go objects.
type namer struct {
	names   map[types.Object]string
	pkgUsed map[string]bool // V names used at package level (values)
}

func newNamer() *namer {
	return &namer{names: map[types.Object]string{}, pkgUsed: map[string]bool{}}
}

// assignPackage names package-level objects.
func (t *pkgT) assignPackage() {
	n := t.nm
	scope := t.pkg.Scope()
	typeUsed := map[string]bool{}
	for _, nm := range scope.Names() {
		obj := scope.Lookup(nm)
		switch o := obj.(type) {
		case *types.TypeName:
			v := pascal(nm)
			isGen := false
			if n, ok := o.Type().(*types.Named); ok {
				isGen = n.TypeParams().Len() > 0
			}
			// (a non-generic type named like a generic one elsewhere: V
			// 0.5.3 took constant.List for a generic List[T])
			if d := t.prog.dupTypeNames[v]; d > 1 && (hasStringMethod(o) || !isGen && t.prog.genericTypeNames[v]) || d > 2 && go2vTypeNames()[v] {
				orig := v
				v += "_S"
				for scope.Lookup(v) != nil {
					v += "_"
				}
				typeRenames.Store(o, v)
				// hand-written shims name it by its plain name (go_bufio.Reader)
				if shimTypeRefs()[t.vpkg.VMod+"."+orig] && !isGen {
					t.addHelper("shimalias:"+orig, "pub type "+orig+" = "+v+"\n")
				}
			}
			for typeUsed[v] {
				v += "_"
			}
			typeUsed[v] = true
			n.names[obj] = v
			if named, ok := o.Type().(*types.Named); ok {
				if st, ok := named.Underlying().(*types.Struct); ok {
					plain := map[string]bool{}
					for i := 0; i < st.NumFields(); i++ {
						if f := st.Field(i); !f.Embedded() {
							plain[t.fieldVName(f)] = true
						}
					}
					for i := 0; i < st.NumFields(); i++ {
						f := st.Field(i)
						if _, done := n.names[f]; !done {
							fn := t.fieldVName(f)
							if f.Embedded() && isRefEmbed(f.Type()) && plain[fn] {
								// embedded Span vs field span: one V name
								fn += "_embed"
							}
							n.names[f] = fn
						}
					}
				}
				t.nameMethods(named)
			}
		default:
			v := safeIdent(snake(nm))
			if nm == "main" || nm == "init" {
				v = nm
			}
			if strings.HasPrefix(v, "go2v_g_") {
				// reserved for cross-module global accessor pairs
				v += "_"
			}
			if _, isFn := obj.(*types.Func); !isFn && helperLocals[v] {
				// generated helpers use these as locals; V rejects a local
				// that shadows a module const (`const x = u8(2)`)
				v += "_"
			}
			_, isVar := obj.(*types.Var)
			if isVar {
				// V forbids any param/receiver/local named like a __global
				// anywhere in the program (`d` in edwards25519 vs a `d`
				// receiver in sha3; V 0.5.3 also checks main globals against go2v
				// module locals): give package vars their own namespace
				v = "g_" + v
			}
			// package vars may become V __globals, whose C names are not
			// module-qualified: keep them unique program-wide
			for n.pkgUsed[v] || (isVar && (t.prog.globalVarNames[v] || cReservedGlobal[v])) {
				v += "_"
			}
			n.pkgUsed[v] = true
			if isVar {
				if t.prog.globalVarNames == nil {
					t.prog.globalVarNames = map[string]bool{}
				}
				t.prog.globalVarNames[v] = true
			}
			n.names[obj] = v
		}
	}
	// embedded fields are named after their type's V name (which may have
	// been renamed to avoid a clash)
	for _, nm := range scope.Names() {
		tn, ok := scope.Lookup(nm).(*types.TypeName)
		if !ok {
			continue
		}
		st, ok := tn.Type().Underlying().(*types.Struct)
		if !ok {
			continue
		}
		for i := 0; i < st.NumFields(); i++ {
			f := st.Field(i)
			if !f.Embedded() {
				continue
			}
			et := f.Type()
			if isRefEmbed(et) {
				// embedded pointer (and interface) fields are plain reference fields named
				// like regular fields (see fieldName)
				if _, done := n.names[f]; !done {
					fnm := t.fieldVName(f)
					// V forbids a field and a method of the same name
					// (struct{ DefaultReader } promotes defaultReader())
					ms := types.NewMethodSet(types.NewPointer(tn.Type()))
					for k := 0; k < ms.Len(); k++ {
						if safeIdent(snake(ms.At(k).Obj().Name())) == fnm {
							fnm += "_f"
							break
						}
					}
					n.names[f] = fnm
				}
				continue
			}
			if nt, ok := et.(*types.Named); ok {
				if v, ok := n.names[nt.Obj()]; ok {
					n.names[f] = v
				}
			}
		}
	}
	// anonymous struct fields / fields of local types get named lazily via fieldName.
}

func fieldName(f *types.Var) string {
	if f.Embedded() {
		// Embedded pointer fields are emitted as plain reference fields
		// (V embeds always hold values), and V field names must be
		// snake_case, so they take the regular field name.
		if isRefEmbed(f.Type()) {
			return safeIdent(snake(f.Name()))
		}
		// V embeds by type name.
		t := types.Unalias(f.Type())
		if nt, ok := t.(*types.Named); ok {
			if v, ok := typeRenames.Load(nt.Obj()); ok {
				return v.(string)
			}
			return pascal(nt.Obj().Name())
		}
	}
	return safeIdent(snake(f.Name()))
}

func (t *pkgT) nameMethods(named *types.Named) {
	if _, done := t.nm.names[named.Obj()]; done && named.NumMethods() > 0 {
		if _, m := t.nm.names[named.Method(0)]; m {
			return
		}
	}
	implErr := types.Implements(named, errorIface) || types.Implements(types.NewPointer(named), errorIface)
	used := map[string]bool{}
	// exported methods first so they keep the plain name
	var ms []*types.Func
	for i := 0; i < named.NumMethods(); i++ {
		ms = append(ms, named.Method(i))
	}
	// on a V-name collision (ExtraFields vs extraFields) the method some
	// interface declares keeps the plain name, so implementers match it;
	// otherwise exported first
	inIface := func(m *types.Func) bool { return t.prog.ifaceMethods[m.Name()] }
	sort.SliceStable(ms, func(i, j int) bool {
		if a, b := inIface(ms[i]), inIface(ms[j]); a != b {
			return a
		}
		return ms[i].Exported() && !ms[j].Exported()
	})
	// promoted methods (sftp.Client gets Close from an embedded conn) keep
	// their V name: an unexported method snaking to it (close) moves aside
	promoted := map[string]bool{}
	if _, isStruct := named.Underlying().(*types.Struct); isStruct {
		declared := map[string]bool{}
		for _, m := range ms {
			declared[m.Name()] = true
		}
		mset := types.NewMethodSet(types.NewPointer(named))
		for i := 0; i < mset.Len(); i++ {
			if sel := mset.At(i); len(sel.Index()) > 1 && !declared[sel.Obj().Name()] {
				promoted[safeIdent(snake(sel.Obj().Name()))] = true
			}
		}
	}
	for _, m := range ms {
		nm := safeIdent(snake(m.Name()))
		if !m.Exported() && promoted[nm] {
			nm += "_"
		}
		if m.Name() == "Error" && implErr {
			nm = "msg"
		} else if m.Name() == "String" && isStringMethod(m) {
			nm = "str"
		} else if m.Name() == "String" {
			nm = "string_" // V's str() must be `() string`
		} else if vSpecialMethod[nm] {
			nm += "_" // Go Str(x)/Msg(x)/Code(): V reserves these signatures
		} else if (nm == "keys" || nm == "values") && isMap(named) {
			nm += "_" // V resolves h.values() to the builtin map method
		} else if nm == "clone" && isMapOrSlice(named) {
			nm += "_" // V's cgen calls the builtin map/array clone instead
		}
		for used[nm] {
			nm += "_"
		}
		if !m.Exported() && !t.isTranslated(m.Pkg().Path()) {
			// unexported methods of shim types do not exist in V: they
			// must not push fields aside (http.Client.transport)
			t.nm.names[m] = nm
			continue
		}
		used[nm] = true
		t.nm.names[m] = nm
	}
	// fields may not share a name with a method in V
	if st, ok := named.Underlying().(*types.Struct); ok {
		for i := 0; i < st.NumFields(); i++ {
			f := st.Field(i)
			fn := t.fieldVName(f)
			if prev, ok := t.nm.names[f]; ok && strings.HasSuffix(prev, "_embed") {
				fn = prev
			}
			for used[fn] {
				fn += "_"
			}
			t.nm.names[f] = fn
		}
	}
}

// assignLocals names all locals within a function declaration, uniquely.
func (t *pkgT) assignLocals(fn ast.Node) {
	// Locals only; package-level names are checked through pkgUsed instead
	// of being copied into every function's set (quadratic on big packages).
	used := map[string]bool{}
	t.localUsed = used
	pkgUsed := t.nm.pkgUsed
	ast.Inspect(fn, func(nd ast.Node) bool {
		// blank named results still need a V variable
		var ft *ast.FuncType
		switch f := nd.(type) {
		case *ast.FuncDecl:
			ft = f.Type
		case *ast.FuncLit:
			ft = f.Type
		}
		if ft != nil && ft.Results != nil {
			for _, fld := range ft.Results.List {
				for _, nm := range fld.Names {
					if o := t.info.Defs[nm]; o != nil && nm.Name == "_" {
						if _, done := t.nm.names[o]; !done {
							v := "ret_"
							for i := 2; used[v] || pkgUsed[v]; i++ {
								v = fmt.Sprintf("ret%d_", i)
							}
							used[v] = true
							t.nm.names[o] = v
						}
					}
				}
			}
		}
		if ts, ok := nd.(*ast.TypeSwitchStmt); ok {
			// the per-clause implicit objects of `switch x := v.(type)` share one name
			if as, ok := ts.Assign.(*ast.AssignStmt); ok && !t.switchNamed(ts) {
				id := as.Lhs[0].(*ast.Ident)
				base := safeIdent(snake(id.Name))
				v := base
				for i := 2; used[v] || pkgUsed[v]; i++ {
					v = fmt.Sprintf("%s_%d", base, i)
				}
				used[v] = true
				for _, c := range ts.Body.List {
					if obj := t.info.Implicits[c]; obj != nil {
						t.nm.names[obj] = v
					}
				}
			}
			return true
		}
		id, ok := nd.(*ast.Ident)
		if !ok {
			return true
		}
		obj := t.info.Defs[id]
		if obj == nil {
			if o := t.info.Implicits[id]; o != nil {
				obj = o
			} else {
				return true
			}
		}
		if n, done := t.nm.names[obj]; done {
			if v, ok := obj.(*types.Var); ok && !v.IsField() {
				used[n] = true
			}
			return true
		}
		switch o := obj.(type) {
		case *types.Var:
			if o.IsField() {
				t.nm.names[obj] = t.fieldVName(o)
				return true
			}
		case *types.TypeName:
			// local types are hoisted to package level
			base := pascal(id.Name)
			v := base
			// (nor like a type of another package: V 0.5.3 mixes up a
			// hoisted generic local type with a same-named type elsewhere)
			for i := 2; t.localTypeUsed[v] || t.pkg.Scope().Lookup(v) != nil || t.pkgTypeVName(v) || t.prog.dupTypeNames[v] > 0; i++ {
				v = fmt.Sprintf("%s%d", base, i)
			}
			t.localTypeUsed[v] = true
			t.nm.names[obj] = v
			if named, ok := o.Type().(*types.Named); ok {
				t.nameMethods(named)

			}
			return true
		case *types.Label:
			t.nm.names[obj] = labelName(id.Name)
			return true
		case *types.Func:
			return true // methods of local interface types keep method naming
		}
		if id.Name == "_" {
			t.nm.names[obj] = "_"
			return true
		}
		base := safeIdent(snake(id.Name))
		if t.importedVMods()[base] {
			base += "_" // a local named like an imported module would hide it
		}
		if _, isFn := obj.Type().Underlying().(*types.Signature); isFn && t.calledMethodNames()[base] {
			// V resolves `x.stop()` to a local fn variable `stop` declared
			// anywhere in the function ("unknown function: stop")
			base += "_fn"
		}
		v := base
		for i := 2; used[v] || pkgUsed[v]; i++ {
			v = fmt.Sprintf("%s_%d", strings.TrimSuffix(base, "_"), i) // `media__2` is a module prefix in V
		}
		used[v] = true
		t.nm.names[obj] = v
		return true
	})
	t.fnUsed = used
}

// tmp returns a fresh local name in the current function.
func (t *pkgT) tmp(base string) string {
	if t.fnUsed == nil {
		t.fnUsed = map[string]bool{}
	}
	for i := 1; ; i++ {
		v := fmt.Sprintf("%s%d_", base, i)
		if !t.fnUsed[v] {
			t.fnUsed[v] = true
			return v
		}
	}
}

func (t *pkgT) objName(obj types.Object) string {
	if n, ok := t.nm.names[obj]; ok {
		return n
	}
	if f, ok := obj.(*types.Func); ok && f.Pkg() == nil && f.Name() == "Error" {
		return "msg" // error.Error() -> IError.msg()
	}
	if v, ok := obj.(*types.Var); ok && v.IsField() && v.Origin() != v {
		// fields of generic instances: named like the declared field
		return t.objName(v.Origin())
	}
	switch o := obj.(type) {
	case *types.Label:
		// V emits labels into C verbatim: keep them off C keywords
		// (Go `Switch:` would become `switch:`)
		n := labelName(o.Name())
		t.nm.names[obj] = n
		return n
	case *types.TypeName:
		return pascal(o.Name())
	case *types.Var:
		if o.IsField() {
			n := t.fieldVName(o)
			t.nm.names[obj] = n
			return n
		}
		if o.Pkg() == t.pkg && o.Parent() != nil && o.Parent() != t.pkg.Scope() {
			// a local named like an imported module (media) would hide it
			if n := safeIdent(snake(o.Name())); t.importedVMods()[n] {
				t.nm.names[obj] = n + "_"
				return n + "_"
			}
		}
	case *types.Func:
		if sig, ok := o.Type().(*types.Signature); ok && sig.Recv() != nil && types.IsInterface(sig.Recv().Type()) {
			if sig.Params().Len() == 0 && sig.Results().Len() == 1 && types.Identical(sig.Results().At(0).Type(), types.Typ[types.String]) {
				switch o.Name() {
				case "Error":
					return "msg"
				case "String":
					return "str"
				}
			}
			if nm := safeIdent(snake(o.Name())); vSpecialMethod[nm] {
				return nm + "_"
			}
			if o.Name() == "String" && !isStringMethod(o) {
				return "string_"
			}
			if named, ok := sig.Recv().Type().(*types.Named); ok && named.Obj().Pkg() != nil {
				if pk := t.prog.pkgOf(named.Obj().Pkg()); pk != nil && pk.Mode == modeShim {
					// the shim's V declaration decides (reflect.Type.bits)
					shimIfaceMethodMut(pk.VMod, named.Obj().Name(), "")
					if _, has := shimIfaceMut[pk.VMod+"."+named.Obj().Name()][snake(o.Name())]; has {
						return snake(o.Name())
					}
				}
			}
		}
		if sig, ok := o.Type().(*types.Signature); ok && sig.Recv() != nil {
			rt := sig.Recv().Type()
			if p, ok := rt.(*types.Pointer); ok {
				rt = p.Elem()
			}
			if named, ok := rt.(*types.Named); ok {
				t.nameMethods(named.Origin())
				if n, ok := t.nm.names[o.Origin()]; ok {
					return n
				}
			}
		}
	}
	return safeIdent(snake(obj.Name()))
}

func (t *pkgT) switchNamed(ts *ast.TypeSwitchStmt) bool {
	for _, c := range ts.Body.List {
		if obj := t.info.Implicits[c]; obj != nil {
			_, done := t.nm.names[obj]
			return done
		}
	}
	return false
}

// copyName names the local copy of parameter name (V params are immutable).
func (t *pkgT) copyName(name string) string {
	v := name + "_"
	for t.localUsed[v] || t.nm.pkgUsed[v] {
		v += "_"
	}
	if t.localUsed != nil {
		t.localUsed[v] = true
	}
	return v
}

// labelName keeps V labels off C keywords, since V emits them into C
// verbatim (Go `Switch:` would become `switch:`).
func labelName(name string) string {
	n := safeIdent(snake(name))
	switch n {
	case "switch", "case", "default", "for", "while", "do", "if", "else", "goto", "break",
		"continue", "return", "int", "char", "long", "short", "float", "double", "void",
		"struct", "union", "enum", "static", "const", "volatile", "register", "extern",
		"signed", "unsigned", "auto", "sizeof", "typedef", "inline", "restrict":
		n += "_"
	}
	if n != "" && n[0] >= '0' && n[0] <= '9' {
		n = "l" + n // ccgo labels like _4 snake to 4_
	}
	return n
}

// isRefEmbed reports whether an embedded field of type et becomes a plain
// named V field: pointers and interfaces (V embeds hold struct values
// only), and named non-struct types (V embeds structs only).
func isRefEmbed(et types.Type) bool {
	et = types.Unalias(et)
	if _, isPtr := et.(*types.Pointer); isPtr || types.IsInterface(et) {
		return true
	}
	_, isSt := et.Underlying().(*types.Struct)
	if n, ok := et.(*types.Named); ok && isSt && n.Obj().Pkg() != nil && nonStructStd[n.Obj().Pkg().Path()+"."+n.Obj().Name()] {
		return true // V alias of an array: V cannot embed it
	}
	return !isSt
}

// nonStructStd: Go struct types mapped to V types that are not structs.
var nonStructStd = map[string]bool{"bytes.Buffer": true, "strings.Builder": true}

// isIfaceMethod reports whether m is declared by an interface (possibly
// promoted into a struct through an embedded interface field).
func isIfaceMethod(m *types.Func) bool {
	r := m.Type().(*types.Signature).Recv()
	return r != nil && types.IsInterface(r.Type())
}

// fieldVName is fieldName with value embeds named by their emitted V type
// (renamed local types such as Alias2, mapped types such as
// strings.Builder for bytes.Buffer).
func (t *pkgT) fieldVName(o *types.Var) string {
	if t.prog.fieldClash == nil {
		t.prog.fieldClash = t.prog.collectFieldClashes()
	}
	if n, ok := t.prog.fieldClash[o]; ok {
		return n
	}
	n := fieldName(o)
	if nt, ok := types.Unalias(o.Type()).(*types.Named); ok && o.Embedded() && !isRefEmbed(o.Type()) && nt.Obj().Pkg() != nil && (nt.Obj().Parent() != nt.Obj().Pkg().Scope() || !t.isTranslated(nt.Obj().Pkg().Path())) {
		var vn string
		if m, ok := stdTypes[nt.Obj().Pkg().Path()+"."+nt.Obj().Name()]; ok {
			vn = m
		} else if t.isTranslated(nt.Obj().Pkg().Path()) {
			vn = t.objName(nt.Obj())
		} else {
			return n // shim types keep their Go name
		}
		if i := strings.Index(vn, "["); i >= 0 {
			vn = vn[:i]
		}
		if i := strings.LastIndex(vn, "."); i >= 0 {
			vn = vn[i+1:]
		}
		n = vn
	}
	return n
}

// pkgTypeVName reports whether a package-level type is spelled v in V
// (e.g. Go Result becomes Result_, which a hoisted local `result` would
// also become).
func (t *pkgT) pkgTypeVName(v string) bool {
	base := strings.TrimRight(v, "_")
	if base == v {
		return false
	}
	tn, ok := t.pkg.Scope().Lookup(base).(*types.TypeName)
	return ok && t.objName(tn) == v
}

// collectFieldClashes renames unexported struct fields whose V name equals
// an exported sibling's (Go Args/args both become `args`).
func (p *Program) collectFieldClashes() map[*types.Var]string {
	out := map[*types.Var]string{}
	seen := map[*types.Struct]bool{}
	visit := func(st *types.Struct) {
		if seen[st] {
			return
		}
		seen[st] = true
		used := map[string]bool{}
		for i := 0; i < st.NumFields(); i++ {
			if f := st.Field(i); f.Exported() || f.Embedded() {
				used[fieldName(f)] = true
			}
		}
		for i := 0; i < st.NumFields(); i++ {
			f := st.Field(i)
			if f.Exported() || f.Embedded() {
				continue
			}
			n := fieldName(f)
			if !used[n] {
				used[n] = true
				continue
			}
			for used[n] {
				n += "_"
			}
			used[n] = true
			out[f] = n
		}
	}
	for _, pk := range p.Pkgs {
		if pk.Info == nil {
			continue
		}
		for _, obj := range pk.Info.Defs {
			if tn, ok := obj.(*types.TypeName); ok {
				if st, ok := tn.Type().Underlying().(*types.Struct); ok {
					visit(st)
				}
			}
		}
	}
	return out
}

// importedVMods are the V module names of the package's imports.
func (t *pkgT) importedVMods() map[string]bool {
	if t.impVMods == nil {
		t.impVMods = map[string]bool{}
		// transitive: V files import modules for types reached through deps too
		seen := map[*types.Package]bool{}
		var walk func(p *types.Package)
		walk = func(p *types.Package) {
			for _, ip := range p.Imports() {
				if seen[ip] {
					continue
				}
				seen[ip] = true
				if pk := t.prog.pkgOf(ip); pk != nil {
					t.impVMods[pk.VMod] = true
				}
				walk(ip)
			}
		}
		walk(t.pkg)
	}
	return t.impVMods
}

// calledMethodNames are the V names of methods the package calls.
func (t *pkgT) calledMethodNames() map[string]bool {
	if t.callMNames == nil {
		t.callMNames = map[string]bool{}
		for _, sel := range t.info.Selections {
			if sel.Kind() == types.MethodVal {
				t.callMNames[safeIdent(snake(sel.Obj().Name()))] = true
			}
		}
	}
	return t.callMNames
}

func isMap(n *types.Named) bool {
	_, ok := n.Underlying().(*types.Map)
	return ok
}

func isMapOrSlice(n *types.Named) bool {
	switch n.Underlying().(type) {
	case *types.Map, *types.Slice:
		return true
	}
	return false
}

// helperLocals are local names in generated helper bodies (go2v_fmt_*,
// mkey, forwarders); package-level consts and vars avoid them.
var helperLocals = map[string]bool{
	"x": true, "k": true, "v": true, "a": true, "b": true, "i": true, "s": true,
	"m": true, "p": true, "e": true, "n": true, "parts": true, "pk": true, "xs": true,
}

// typeRenames holds package types given a program-unique V name (see
// dupTypeNames); embedded fields take the V type name.
var typeRenames sync.Map

func hasStringMethod(o *types.TypeName) bool {
	if _, isIface := o.Type().Underlying().(*types.Interface); isIface {
		return false
	}
	ms := types.NewMethodSet(types.NewPointer(o.Type()))
	for i := 0; i < ms.Len(); i++ {
		f := ms.At(i).Obj().(*types.Func)
		if f.Name() == "String" && f.Type().(*types.Signature).Params().Len() == 0 {
			return true
		}
	}
	return false
}

var go2vTypeNamesOnce = sync.OnceValue(func() map[string]bool {
	m := map[string]bool{}
	b, err := fs.ReadFile(vlib, "vlib/go2v/go2v.v")
	if err != nil {
		return m
	}
	for _, ln := range strings.Split(string(b), "\n") {
		f := strings.Fields(ln)
		if len(f) >= 3 && f[0] == "pub" && (f[1] == "struct" || f[1] == "interface" || f[1] == "type") {
			n := f[2]
			if i := strings.IndexAny(n, "[ "); i >= 0 {
				n = n[:i]
			}
			m[n] = true
		}
	}
	return m
})

// go2vTypeNames are the exported type names of the go2v shim module.
func go2vTypeNames() map[string]bool { return go2vTypeNamesOnce() }

var shimTypeRefsOnce = sync.OnceValue(func() map[string]bool {
	m := map[string]bool{}
	re := regexp.MustCompile(`\b(go_[a-z0-9_]+)\.([A-Z][A-Za-z0-9_]*)`)
	_ = fs.WalkDir(vlib, "vlib", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".v") {
			return nil
		}
		b, _ := fs.ReadFile(vlib, p)
		for _, sm := range re.FindAllStringSubmatch(string(b), -1) {
			m[sm[1]+"."+sm[2]] = true
		}
		return nil
	})
	return m
})

// shimTypeRefs are the translated-module types (`go_net_url.URL`) that the
// hand-written shims name: they keep their V name.
func shimTypeRefs() map[string]bool { return shimTypeRefsOnce() }
