package transpiler

// encoding/json support. go2v knows every static type, so JSON encoding and
// decoding are generated per type instead of using reflection:
//
//   - each named type of a translated package that JSON reaches gets the
//     methods go2v_jenc (encode into a strings.Builder) and go2v_jdec
//     (decode from a parsed go_encoding_json.JVal), emitted into its own
//     module; the methods also make values held in `any` encodable, since
//     the shim's enc_any dispatches on the Go2vJson interface;
//   - unnamed types (slices, maps, pointers, anonymous structs) are encoded
//     and decoded inline by the code that reaches them;
//   - every json.Marshal / MarshalIndent / Unmarshal / Encoder.Encode /
//     Decoder.Decode call site becomes a call of a small helper generated
//     for the static type of its argument.
//
// The runtime half (parser with Go's syntax errors, string and float
// encodings, Indent, Encoder/Decoder, error types) is the go_encoding_json
// shim in vlib/. Named struct types with json tags get their methods even
// when no call site names them, so they still encode from inside `any`.

import (
	"fmt"
	"go/ast"
	"go/types"
	"sort"
	"strconv"
	"strings"
)

const jsonPkg = "encoding/json"
const jmod = "go_encoding_json"

// jw accumulates generated V lines.
type jw struct {
	b   strings.Builder
	ind int
	t   *pkgT
}

func (w *jw) p(format string, a ...any) {
	w.b.WriteString(strings.Repeat("\t", w.ind))
	fmt.Fprintf(&w.b, format, a...)
	w.b.WriteString("\n")
}

func (w *jw) tmp(base string) string {
	w.t.jsonTmp++
	return fmt.Sprintf("j%s%d", base, w.t.jsonTmp)
}

// jsonCall rewrites encoding/json package functions whose behavior depends
// on the static type of an argument.
func (t *pkgT) jsonCall(name string, c *ast.CallExpr) (string, bool) {
	switch name {
	case "Marshal":
		at := t.jsonArgType(c.Args[0])
		return t.jsonMarshalHelper(at) + "(" + t.jsonArg(c.Args[0], at) + ", true)", true
	case "MarshalIndent":
		at := t.jsonArgType(c.Args[0])
		h := t.jsonMarshalHelper(at)
		name := "go2v_jmi_" + strings.TrimPrefix(h, "go2v_jm_")
		t.addHelper(name, fmt.Sprintf("fn %s(v %s, prefix string, indent string) ![]u8 {\n\treturn %s.indent_bytes(%s(v, true)!, prefix, indent)\n}\n", name, t.vType(at), jmod, h))
		return name + "(" + t.jsonArg(c.Args[0], at) + ", " + t.expr(c.Args[1]) + ", " + t.expr(c.Args[2]) + ")", true
	case "Unmarshal":
		if types.IsInterface(t.typeOf(c.Args[1])) {
			return t.jsonDynCall(t.expr(c.Args[0]), c.Args[1], ""), true
		}
		if pt, ok := t.typeOf(c.Args[1]).Underlying().(*types.Pointer); ok && hasTypeParam(pt.Elem()) {
			t.warn(c, "json: decoding into a type parameter is not supported")
			t.imports["go2v"] = true
			return "go2v.json_type_param_unsupported()", true
		}
		h, arg, ok := t.jsonDecodeTarget(c.Args[1])
		if !ok {
			return "", false
		}
		return h + "(" + t.expr(c.Args[0]) + ", " + arg + ")", true
	}
	return "", false
}

// jsonMethodCall rewrites (*Encoder).Encode and (*Decoder).Decode.
func (t *pkgT) jsonMethodCall(named *types.Named, m *types.Func, sel *ast.SelectorExpr, c *ast.CallExpr) (string, bool) {
	switch named.Obj().Name() + "." + m.Name() {
	case "Encoder.Encode":
		at := t.typeOf(c.Args[0])
		h := t.jsonMarshalHelper(at)
		name := "go2v_je_" + strings.TrimPrefix(h, "go2v_jm_")
		// the encoder is a reference: no mut argument, so a call result
		// (json.NewEncoder(w).Encode(v)) can be passed directly
		t.addHelper(name, fmt.Sprintf("fn %s(e_ &%s.Encoder, v %s) ! {\n\tmut e := unsafe { e_ }\n\te.write_value(%s(v, e.html())!)!\n}\n", name, jmod, t.vType(at), h))
		return name + "(" + t.expr(sel.X) + ", " + t.jsonArg(c.Args[0], at) + ")", true
	case "Decoder.Decode":
		recv := t.expr(sel.X)
		if !vLvalue(recv) {
			tmp := t.tmp("jd")
			t.pre = append(t.pre, "mut "+tmp+" := "+recv)
			recv = tmp
		}
		if types.IsInterface(t.typeOf(c.Args[0])) {
			return t.jsonDynCall("", c.Args[0], recv), true
		}
		if pt, ok := t.typeOf(c.Args[0]).Underlying().(*types.Pointer); ok && hasTypeParam(pt.Elem()) {
			t.warn(c, "json: decoding into a type parameter is not supported")
			t.imports["go2v"] = true
			return "go2v.json_type_param_unsupported()", true
		}
		h, arg, ok := t.jsonDecodeTarget(c.Args[0])
		if !ok {
			return "", false
		}
		return h + "_s(mut " + recv + ", " + arg + ")", true
	}
	return "", false
}

// jsonArg renders a Marshal argument at its own static type.
// jsonArgType is the static type a Marshal argument is encoded as: a
// type-parameter value goes through any (dynamic encoding).
func (t *pkgT) jsonArgType(e ast.Expr) types.Type {
	at := t.typeOf(e)
	if hasTypeParam(at) {
		return types.NewInterfaceType(nil, nil)
	}
	return at
}

func (t *pkgT) jsonArg(e ast.Expr, at types.Type) string {
	return t.valueExpr(e, at, false)
}

// jsonDecodeTarget handles the pointer argument of Unmarshal/Decode: it
// returns the decode helper for the pointee and the V argument.
func (t *pkgT) jsonDecodeTarget(e ast.Expr) (string, string, bool) {
	pt, ok := t.typeOf(e).Underlying().(*types.Pointer)
	if !ok {
		t.warn(e, "json: decode target is not a pointer")
		return "", "", false
	}
	elem := pt.Elem()
	h := t.jsonUnmarshalHelper(elem)
	var arg string
	if u, ok := ast.Unparen(e).(*ast.UnaryExpr); ok && u.Op.String() == "&" {
		if t.jsonByRefT(elem) {
			arg = "&" + t.lvalueExpr(u.X)
		} else if _, lit := ast.Unparen(u.X).(*ast.CompositeLit); lit {
			// &T{}: decode into a throwaway variable
			tmp := t.tmp("jv")
			t.pre = append(t.pre, "mut "+tmp+" := "+t.expr(u.X))
			arg = "mut " + tmp
		} else {
			arg = "mut " + t.lvalueExpr(u.X)
		}
	} else if t.jsonByRefT(elem) {
		arg = t.expr(e)
	} else {
		// a pointer value: the helper takes the pointee by reference
		if _, isNamed := elem.(*types.Named); !isNamed {
			_, isSt := elem.Underlying().(*types.Struct)
			_, isPtr := elem.Underlying().(*types.Pointer)
			if !isSt && !isPtr {
				t.warn(e, "json: decoding through a pointer to a non-named type is not supported")
				return "", "", false
			}
		}
		x := t.expr(e)
		if strings.HasPrefix(x, "unsafe {") {
			// V rejects `mut unsafe {...}`: bind the converted pointer first
			tmp := t.tmp("jt")
			t.pre = append(t.pre, "mut "+tmp+" := "+x)
			x = tmp
		}
		arg = "mut " + x
	}
	return h, arg, true
}

func (t *pkgT) jsonKey(tt types.Type) string {
	return mangle(t.vType(tt))
}

// jsonMarshalHelper returns the top-level encode helper for tt.
func (t *pkgT) jsonMarshalHelper(tt types.Type) string {
	name := "go2v_jm_" + t.jsonKey(tt)
	if _, ok := t.helpers[name]; ok {
		return name
	}
	t.addHelper(name, "")
	w := &jw{t: t, ind: 1}
	t.jEnc(w, "v", tt)
	body := w.b.String()
	tail := "\treturn b\n"
	if ls := strings.Split(strings.TrimRight(body, "\n"), "\n"); len(ls) > 0 && strings.HasPrefix(ls[len(ls)-1], "\treturn ") {
		tail = "" // the encoding always fails (V rejects unreachable code)
	}
	t.helpers[name] = fmt.Sprintf("fn %s(v %s, esc_html bool) ![]u8 {\n\tmut b := strings.new_builder(64)\n\tmut st := %s.EncState{\n\t\thtml: esc_html\n\t}\n%s%s}\n", name, t.vType(tt), jmod, body, tail)
	return name
}

// jsonUnmarshalHelper returns the top-level decode helper for tt (data
// form) and, with suffix _s, its Decoder form.
func (t *pkgT) jsonUnmarshalHelper(tt types.Type) string {
	name := "go2v_ju_" + t.jsonKey(tt)
	if _, ok := t.helpers[name]; ok {
		return name
	}
	t.addHelper(name, "")
	w := &jw{t: t, ind: 1}
	vt := t.vType(tt)
	param := "mut v " + vt
	if t.jsonByRefT(tt) {
		// V allows mut parameters only for aggregates: basics go by pointer
		param = "v &" + vt
		w.p("mut tv := *v")
		t.jDec(w, "tv", tt, "j")
		w.p("unsafe { *v = tv }")
	} else {
		t.jDec(w, "v", tt, "j")
	}
	body := w.b.String()
	t.helpers[name] = fmt.Sprintf("fn %s(data []u8, %s) ! {\n\tj := %s.parse(data)!\n\tmut st := %s.DecState{}\n%s\tst.finish()!\n}\n\n"+
		"fn %s_s(mut d %s.Decoder, %s) ! {\n\tj := d.next_value()!\n\tmut st := %s.DecState{\n\t\tuse_num: d.use_numbers()\n\t\tdisallow: d.disallows()\n\t}\n%s\tst.finish()!\n}\n",
		name, param, jmod, jmod, body, name, jmod, param, jmod, body)
	return name
}

// ---- type classification ----

func jsonTypeName(tt types.Type) string {
	return types.TypeString(tt, func(p *types.Package) string { return p.Name() })
}

func isNamedFrom(tt types.Type, path, name string) bool {
	n, ok := tt.(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == path && n.Obj().Name() == name
}

// jsonMethod finds a method of T or *T by name with the given arity.
func jsonMethod(tt types.Type, name string, params, results int) (*types.Func, bool) {
	for _, recv := range []types.Type{tt, types.NewPointer(tt)} {
		if _, isPtr := tt.(*types.Pointer); isPtr && recv != tt {
			continue
		}
		ms := types.NewMethodSet(recv)
		for i := 0; i < ms.Len(); i++ {
			f, ok := ms.At(i).Obj().(*types.Func)
			if !ok || f.Name() != name {
				continue
			}
			sig := f.Type().(*types.Signature)
			if sig.Params().Len() == params && sig.Results().Len() == results {
				return f, true
			}
		}
	}
	return nil, false
}

// jsonOwnMethods reports whether tt is a named type that carries
// generated go2v_jenc/go2v_jdec methods.
func (t *pkgT) jsonOwnMethods(tt types.Type) (*types.Named, bool) {
	n, ok := tt.(*types.Named)
	if !ok || n.Obj().Pkg() == nil || n.TypeParams().Len() > 0 || n.TypeArgs().Len() > 0 {
		return nil, false
	}
	if n.Obj().Parent() != n.Obj().Pkg().Scope() {
		return nil, false // function-local type
	}
	owner := t.prog.pkgTOf(n.Obj().Pkg())
	if owner == nil {
		return nil, false
	}
	if _, isIface := n.Underlying().(*types.Interface); isIface {
		return nil, false
	}
	if vt := owner.vType(n); strings.ContainsAny(vt, ".&[") {
		return nil, false // rendered as an alias of a non-local type (PMap): no methods
	}
	return n, true
}

// ensureJSONMethods emits go2v_jenc / go2v_jdec for n into its owning
// package (once).
func (t *pkgT) ensureJSONMethods(n *types.Named) {
	owner := t.prog.pkgTOf(n.Obj().Pkg())
	if t.prog.pruned[n.Origin().Obj()] {
		return
	}
	key := "jsonm_" + n.Obj().Name()
	if _, ok := owner.helpers[key]; ok {
		return
	}
	owner.addHelper(key, "")
	vt := owner.vType(n)
	enc := &jw{t: owner, ind: 1}
	owner.jEncUnder(enc, "v", n)
	dec := &jw{t: owner, ind: 1}
	owner.jDecUnder(dec, "v", n, "j")
	owner.helpers[key] = fmt.Sprintf("pub fn (v %s) go2v_jenc(mut b strings.Builder, mut st %s.EncState) ! {\n%s}\n\n"+
		"pub fn (mut v %s) go2v_jdec(j %s.JVal, mut st %s.DecState) {\n%s}\n",
		vt, jmod, enc.b.String(), vt, jmod, jmod, dec.b.String())
}

// emitTaggedJSONTypes gives every package-level named struct type with a
// json tag its methods, so values of it encode from inside `any`.
func (t *pkgT) emitTaggedJSONTypes() {
	if !t.prog.usesJSON() {
		return
	}
	scope := t.pkg.Scope()
	for _, nm := range scope.Names() {
		tn, ok := scope.Lookup(nm).(*types.TypeName)
		if !ok || tn.IsAlias() {
			continue
		}
		n, ok := tn.Type().(*types.Named)
		if !ok || n.TypeParams().Len() > 0 {
			continue
		}
		st, ok := n.Underlying().(*types.Struct)
		if !ok {
			continue
		}
		for i := 0; i < st.NumFields(); i++ {
			if _, has := structTagLookup(st.Tag(i), "json"); has {
				t.ensureJSONMethods(n)
				break
			}
		}
	}
}

// usesJSON reports whether any package of the program imports encoding/json.
func (p *Program) usesJSON() bool {
	_, ok := p.byPath[jsonPkg]
	return ok
}

// ---- struct fields (Go's typeFields) ----

type jseg struct {
	name   string     // V field name (or embedded type name)
	ptr    bool       // embedded pointer: may be nil
	elem   types.Type // pointee type of an embedded pointer
	goName string     // Go field name, for error paths
}

type jfield struct {
	name      string
	tagged    bool
	path      []jseg
	v         *types.Var
	index     []int
	omitEmpty bool
	omitZero  bool
	asString  bool
}

func (t *pkgT) jsonFields(st *types.Struct) []jfield {
	type item struct {
		st    *types.Struct
		path  []jseg
		index []int
	}
	var out []jfield
	cur := []item{{st: st}}
	visited := map[*types.Struct]bool{}
	for len(cur) > 0 {
		var next []item
		var level []jfield
		for _, it := range cur {
			if visited[it.st] {
				continue
			}
			visited[it.st] = true
			for i := 0; i < it.st.NumFields(); i++ {
				f := it.st.Field(i)
				tag := structTagGet(it.st.Tag(i), "json")
				if tag == "-" {
					continue
				}
				name, opts, _ := strings.Cut(tag, ",")
				ft := f.Type()
				if f.Embedded() {
					et := derefType(ft)
					if !f.Exported() {
						if _, isSt := et.Underlying().(*types.Struct); !isSt {
							continue
						}
					}
				} else if !f.Exported() {
					continue
				}
				index := append(append([]int{}, it.index...), i)
				if f.Embedded() && name == "" {
					et := derefType(ft)
					if est, ok := et.Underlying().(*types.Struct); ok && !t.jsonSpecial(et) {
						_, isPtr := ft.(*types.Pointer)
						seg := jseg{name: t.embedFieldName(f), ptr: isPtr, elem: et, goName: f.Name()}
						next = append(next, item{st: est, path: append(append([]jseg{}, it.path...), seg), index: index})
						continue
					}
				}
				tagged := name != ""
				if name == "" {
					name = f.Name()
				}
				jf := jfield{name: name, tagged: tagged, v: f, index: index,
					path: append(append([]jseg{}, it.path...), jseg{name: t.objName(f), goName: f.Name()})}
				for _, o := range strings.Split(opts, ",") {
					switch o {
					case "omitempty":
						jf.omitEmpty = true
					case "omitzero":
						jf.omitZero = true
					case "string":
						switch u := ft.Underlying().(type) {
						case *types.Basic:
							_ = u
							jf.asString = true
						}
					}
				}
				level = append(level, jf)
			}
		}
		out = append(out, level...)
		cur = next
	}
	// dominance: per name keep the shallowest field; at equal depth a single
	// tagged field wins, otherwise all are dropped
	byName := map[string][]jfield{}
	var names []string
	for _, f := range out {
		if _, seen := byName[f.name]; !seen {
			names = append(names, f.name)
		}
		byName[f.name] = append(byName[f.name], f)
	}
	var res []jfield
	for _, nm := range names {
		fs := byName[nm]
		minDepth := len(fs[0].index)
		for _, f := range fs {
			if len(f.index) < minDepth {
				minDepth = len(f.index)
			}
		}
		var cands []jfield
		for _, f := range fs {
			if len(f.index) == minDepth {
				cands = append(cands, f)
			}
		}
		if len(cands) == 1 {
			res = append(res, cands[0])
			continue
		}
		var tagged []jfield
		for _, f := range cands {
			if f.tagged {
				tagged = append(tagged, f)
			}
		}
		if len(tagged) == 1 {
			res = append(res, tagged[0])
		}
	}
	sort.SliceStable(res, func(i, j int) bool {
		a, b := res[i].index, res[j].index
		for k := 0; k < len(a) && k < len(b); k++ {
			if a[k] != b[k] {
				return a[k] < b[k]
			}
		}
		return len(a) < len(b)
	})
	return res
}

// embedFieldName is the V name of an embedded field: value embeds are
// named after their type, pointer embeds are plain fields.
func (t *pkgT) embedFieldName(f *types.Var) string {
	if _, isPtr := f.Type().(*types.Pointer); isPtr {
		return t.objName(f)
	}
	if _, isSt := f.Type().Underlying().(*types.Struct); !isSt {
		return t.objName(f) // only structs embed in V (any -> any_)
	}
	s := t.vType(f.Type())
	if i := strings.LastIndex(s, "."); i >= 0 {
		s = s[i+1:]
	}
	if i := strings.Index(s, "["); i >= 0 {
		s = s[:i]
	}
	return s
}

// jsonSpecial reports types encoded by dedicated rules rather than as
// structs (time.Time, RawMessage, Number, marshaler implementations).
func (t *pkgT) jsonSpecial(tt types.Type) bool {
	if isNamedFrom(tt, "time", "Time") || isNamedFrom(tt, jsonPkg, "RawMessage") || isNamedFrom(tt, jsonPkg, "Number") {
		return true
	}
	if _, ok := jsonMethod(tt, "MarshalJSON", 0, 2); ok {
		return true
	}
	return false
}

// jsonQuoteKey is s as Go's encoder writes a field name (HTML-escaped).
func jsonQuoteKey(s string) string {
	var b strings.Builder
	b.WriteByte('"')
	for _, r := range s {
		switch {
		case r == '"' || r == '\\':
			b.WriteByte('\\')
			b.WriteRune(r)
		case r < 0x20 || r == '<' || r == '>' || r == '&' || r == 0x2028 || r == 0x2029:
			fmt.Fprintf(&b, "\\u%04x", r)
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('"')
	return vStrLit(b.String())
}

// structTagGet / structTagLookup mirror reflect.StructTag (go2v avoids
// reflect so it can translate itself).
func structTagGet(tag, key string) string {
	v, _ := structTagLookup(tag, key)
	return v
}

func structTagLookup(tag, key string) (string, bool) {
	for tag != "" {
		i := 0
		for i < len(tag) && tag[i] == ' ' {
			i++
		}
		tag = tag[i:]
		if tag == "" {
			break
		}
		i = 0
		for i < len(tag) && tag[i] > ' ' && tag[i] != ':' && tag[i] != '"' && tag[i] != 0x7f {
			i++
		}
		if i == 0 || i+1 >= len(tag) || tag[i] != ':' || tag[i+1] != '"' {
			break
		}
		name := tag[:i]
		tag = tag[i+1:]
		i = 1
		for i < len(tag) && tag[i] != '"' {
			if tag[i] == '\\' {
				i++
			}
			i++
		}
		if i >= len(tag) {
			break
		}
		qvalue := tag[:i+1]
		tag = tag[i+1:]
		if key == name {
			value, err := strconv.Unquote(qvalue)
			if err != nil {
				break
			}
			return value, true
		}
	}
	return "", false
}

// vStrLit renders s as a V single-quoted string literal.
func vStrLit(s string) string {
	var b strings.Builder
	b.WriteByte('\'')
	for _, r := range s {
		switch r {
		case '\'':
			b.WriteString("\\'")
		case '\\':
			b.WriteString("\\\\")
		case '$':
			b.WriteString("\\$")
		case '\n':
			b.WriteString("\\n")
		default:
			b.WriteRune(r)
		}
	}
	b.WriteByte('\'')
	return b.String()
}

// ---- encoding ----

// jEnc writes code encoding the V expression x of Go type tt into b.
func (t *pkgT) jEnc(w *jw, x string, tt types.Type) {
	if n, ok := t.jsonOwnMethods(tt); ok {
		t.ensureJSONMethods(n)
		w.p("%s.go2v_jenc(mut b, mut st)!", x)
		return
	}
	if t.jsonOpaque(tt) {
		w.p("return error(%s)", vQuote("json: unsupported type: "+tt.String()))
		return
	}
	if fn, ok := t.jsonHelper("jenc", tt); ok {
		w.p("%s(%s, mut b, mut st)!", fn, x)
		return
	}
	t.jEncUnder(w, x, tt)
}

// jsonOpaque reports a struct type of a hand-written (shim or mapped)
// package whose Go fields go2v cannot see (http.Request): Go's encoder
// rejects most of them anyway (func and chan fields).
func (t *pkgT) jsonOpaque(tt types.Type) bool {
	n, ok := tt.(*types.Named)
	if !ok || n.Obj().Pkg() == nil || t.isTranslated(n.Obj().Pkg().Path()) {
		return false
	}
	if _, isSt := n.Underlying().(*types.Struct); !isSt {
		return false
	}
	return !isNamedFrom(tt, "time", "Time") && n.Obj().Pkg().Path() != jsonPkg
}

// jsonHelper memoizes the encoder (kind "jenc") or decoder ("jdec") of a
// named type without own methods (std, generic or function-local) or of an
// anonymous struct as a free function in t. Inlining those at every use
// blows up on deep std graphs (an http.Request field drags in tls/x509
// types at every reference) and never terminates on recursive types.
func (t *pkgT) jsonHelper(kind string, tt types.Type) (string, bool) {
	switch tt.(type) {
	case *types.Named:
		switch tt.Underlying().(type) {
		case *types.Interface, *types.Basic, *types.Pointer:
			return "", false
		}
	case *types.Struct:
	default:
		return "", false
	}
	if isNamedFrom(tt, "time", "Time") || isNamedFrom(tt, jsonPkg, "RawMessage") || isNamedFrom(tt, jsonPkg, "Number") {
		return "", false // tiny special cases, kept inline
	}
	key := kind + ":" + types.TypeString(tt, nil) + "|" + t.vType(tt) // (local types print alike)
	if t.jsonHelpers == nil {
		t.jsonHelpers = map[string]string{}
	}
	if fn, ok := t.jsonHelpers[key]; ok {
		return fn, true
	}
	fn := fmt.Sprintf("go2v_%s_h%d", kind, len(t.jsonHelpers))
	t.jsonHelpers[key] = fn
	t.addHelper(key, "")
	vt := t.vType(tt)
	if _, anon := tt.(*types.Struct); anon {
		// an anonymous struct is hoisted per package (core.Anon1 and
		// v1.Anon1 are one Go type): take any of them
		fn0 := fn
		fn = fn0 + "[T]"
		defer func() { t.jsonHelpers[key] = fn0 }()
		vt = "T"
	}
	body := &jw{t: t, ind: 1}
	if kind == "jenc" {
		t.jEncUnder(body, "v", tt)
		t.helpers[key] = fmt.Sprintf("fn %s(v %s, mut b strings.Builder, mut st %s.EncState) ! {\n%s}\n", fn, vt, jmod, body.b.String())
	} else {
		t.jDecUnder(body, "v", tt, "j")
		t.helpers[key] = fmt.Sprintf("fn %s(mut v %s, j %s.JVal, mut st %s.DecState) {\n%s}\n", fn, vt, jmod, jmod, body.b.String())
	}
	return strings.TrimSuffix(fn, "[T]"), true
}

// jEncUnder encodes x by the rules of tt itself (marshalers, special
// types, then the underlying type), never through tt's own method.
func (t *pkgT) jEncUnder(w *jw, x string, tt types.Type) {
	switch {
	case isNamedFrom(tt, jsonPkg, "RawMessage"):
		w.p("if %s.len == 0 { b.write_string('null') } else { %s.compact(mut b, %s)! }", x, jmod, x)
		return
	case isNamedFrom(tt, jsonPkg, "Number"):
		w.p("if string(%s) == '' { b.write_u8(`0`) } else { b.write_string(string(%s)) }", x, x)
		return
	case isNamedFrom(tt, "time", "Time"):
		w.p("b.write_u8(`\"`)")
		w.p("b.write_string(%s.format(go_time.rfc3339_nano))", x)
		w.p("b.write_u8(`\"`)")
		return
	}
	if _, isPtr := tt.Underlying().(*types.Pointer); !isPtr {
		if m, ok := jsonMethod(tt, "MarshalJSON", 0, 2); ok && t.isTranslatedObj(m) {
			tmp := w.tmp("raw")
			if _, ptrRecv := m.Type().(*types.Signature).Recv().Type().(*types.Pointer); ptrRecv || t.mutRecvMethods[m] {
				// a value receiver V declares mut (it writes its copy)
				mc := w.tmp("mrecv")
				w.p("mut %s := %s", mc, x)
				x = mc
			}
			w.p("%s := %s.%s() or { return IError(&%s.MarshalerError{ type_name: %s, err_: err }) }", tmp, x, t.objName(m), jmod, vStrLit(jsonTypeName(tt)))
			w.p("%s.compact(mut b, %s) or { return IError(&%s.MarshalerError{ type_name: %s, err_: err }) }", jmod, tmp, jmod, vStrLit(jsonTypeName(tt)))
			return
		}
		if m, ok := jsonMethod(tt, "MarshalText", 0, 2); ok && t.isTranslatedObj(m) {
			tmp := w.tmp("txt")
			w.p("%s := %s.%s() or { return IError(&%s.MarshalerError{ type_name: %s, err_: err, source: 'MarshalText' }) }", tmp, x, t.objName(m), jmod, vStrLit(jsonTypeName(tt)))
			w.p("%s.write_str(mut b, %s.bytestr(), st.html)", jmod, tmp)
			return
		}
	}
	switch u := tt.Underlying().(type) {
	case *types.Basic:
		t.jEncBasic(w, x, u, false)
	case *types.Pointer:
		w.p("if isnil(%s) {", x)
		w.p("\tb.write_string('null')")
		w.p("} else {")
		w.ind++
		t.jEnc(w, "(*"+x+")", u.Elem())
		w.ind--
		w.p("}")
	case *types.Slice:
		if isByteElem(u.Elem()) {
			w.p("if isnil(%s.data) { b.write_string('null') } else { %s.write_bytes(mut b, %s) }", x, jmod, x)
			return
		}
		w.p("if isnil(%s.data) {", x)
		w.p("\tb.write_string('null')")
		w.p("} else {")
		w.ind++
		t.jEncList(w, x, u.Elem())
		w.ind--
		w.p("}")
	case *types.Array:
		t.jEncList(w, x, u.Elem())
	case *types.Map:
		t.jEncMap(w, x, u)
	case *types.Struct:
		t.jEncStruct(w, x, u)
	case *types.Interface:
		if isErrorType(tt) {
			w.p("if %s is none { b.write_string('null') } else { b.write_string('{}') }", x)
			return
		}
		if u.Empty() {
			w.p("%s.enc_any(mut b, %s, mut st)!", jmod, x)
			return
		}
		w.p("%s.enc_any(mut b, (%s as go2v.Any), mut st)!", jmod, x) // V 0.5.3 rejects Iface(otherIface)
	default:
		w.p("return IError(&%s.UnsupportedTypeError{ type_: %s })", jmod, vStrLit(jsonTypeName(tt)))
	}
}

func isByteElem(tt types.Type) bool {
	b, ok := tt.Underlying().(*types.Basic)
	if !ok || b.Kind() != types.Uint8 {
		return false
	}
	if _, ok := jsonMethod(tt, "MarshalJSON", 0, 2); ok {
		return false
	}
	_, ok = jsonMethod(tt, "MarshalText", 0, 2)
	return !ok
}

func (t *pkgT) isTranslatedObj(o types.Object) bool {
	return o.Pkg() != nil && t.prog.pkgTOf(o.Pkg()) != nil
}

func (t *pkgT) jEncBasic(w *jw, x string, b *types.Basic, quoted bool) {
	q := func(code string) {
		if quoted {
			w.p("b.write_u8(`\"`)")
		}
		w.p("%s", code)
		if quoted {
			w.p("b.write_u8(`\"`)")
		}
	}
	info := b.Info()
	switch {
	case info&types.IsBoolean != 0:
		q(fmt.Sprintf("b.write_string(if %s { 'true' } else { 'false' })", x))
	case info&types.IsInteger != 0 && info&types.IsUnsigned != 0:
		q(fmt.Sprintf("b.write_string(u64(%s).str())", x))
	case info&types.IsInteger != 0:
		q(fmt.Sprintf("b.write_string(i64(%s).str())", x))
	case info&types.IsFloat != 0:
		bits := 64
		if b.Kind() == types.Float32 {
			bits = 32
		}
		q(fmt.Sprintf("%s.write_float(mut b, f64(%s), %d)!", jmod, x, bits))
	case info&types.IsString != 0:
		if quoted {
			tmp := w.tmp("q")
			w.p("mut %s := strings.new_builder(16)", tmp)
			w.p("%s.write_str(mut %s, string(%s), st.html)", jmod, tmp, x)
			w.p("%s.write_str(mut b, %s.str(), st.html)", jmod, tmp)
			return
		}
		w.p("%s.write_str(mut b, string(%s), st.html)", jmod, x)
	default:
		w.p("return IError(&%s.UnsupportedTypeError{ type_: %s })", jmod, vStrLit(b.Name()))
	}
}

func (t *pkgT) jEncList(w *jw, x string, elem types.Type) {
	i, e := w.tmp("i"), w.tmp("e")
	w.p("b.write_u8(`[`)")
	w.p("for %s, %s in %s {", i, e, x)
	w.ind++
	w.p("if %s > 0 { b.write_u8(`,`) }", i)
	t.jEnc(w, e, elem)
	w.ind--
	w.p("}")
	w.p("b.write_u8(`]`)")
}

func (t *pkgT) jEncMap(w *jw, x string, m *types.Map) {
	kb, ok := m.Key().Underlying().(*types.Basic)
	if !ok || (kb.Info()&(types.IsString|types.IsInteger)) == 0 {
		w.p("return IError(&%s.UnsupportedTypeError{ type_: %s })", jmod, vStrLit(jsonTypeName(m)))
		return
	}
	keys, k, i := w.tmp("keys"), w.tmp("k"), w.tmp("i")
	w.p("b.write_u8(`{`)")
	if _, pm := t.isPMap(m); pm && kb.Info()&types.IsString != 0 {
		// a map stored inside another map: synthesized PMap
		w.p("mut %s := %s.key_list()", keys, x)
		w.p("%s.sort(a < b)", keys)
		w.p("for %s, %s in %s {", i, k, keys)
		w.ind++
		w.p("if %s > 0 { b.write_u8(`,`) }", i)
		w.p("%s.write_str(mut b, string(%s), st.html)", jmod, k)
		w.p("b.write_u8(`:`)")
		ev := w.tmp("v")
		w.p("%s := %s.get(%s, %s)", ev, x, k, t.zeroValue(m.Elem()))
		t.jEnc(w, ev, m.Elem())
	} else if kb.Info()&types.IsString != 0 {
		w.p("mut %s := %s.keys()", keys, x)
		w.p("%s.sort(a < b)", keys)
		w.p("for %s, %s in %s {", i, k, keys)
		w.ind++
		w.p("if %s > 0 { b.write_u8(`,`) }", i)
		w.p("%s.write_str(mut b, string(%s), st.html)", jmod, k)
		w.p("b.write_u8(`:`)")
		ev := w.tmp("v")
		w.p("%s := %s[%s]", ev, x, k)
		t.jEnc(w, ev, m.Elem())
	} else {
		// integer keys sort by their decimal text, like Go
		w.p("mut %s := %s.keys()", keys, x)
		w.p("%s.sort_with_compare(fn (a &%s, b &%s) int { return compare_strings(i64(*a).str(), i64(*b).str()) })", keys, t.vType(m.Key()), t.vType(m.Key()))
		w.p("for %s, %s in %s {", i, k, keys)
		w.ind++
		w.p("if %s > 0 { b.write_u8(`,`) }", i)
		w.p("b.write_u8(`\"`)")
		if kb.Info()&types.IsUnsigned != 0 {
			w.p("b.write_string(u64(%s).str())", k)
		} else {
			w.p("b.write_string(i64(%s).str())", k)
		}
		w.p("b.write_string('\":')")
		ev := w.tmp("v")
		w.p("%s := %s[%s]", ev, x, k)
		t.jEnc(w, ev, m.Elem())
	}
	w.ind--
	w.p("}")
	w.p("b.write_u8(`}`)")
}

// jEmptyCond is Go's isEmptyValue for omitempty.
func (t *pkgT) jEmptyCond(x string, tt types.Type) string {
	switch u := tt.Underlying().(type) {
	case *types.Basic:
		switch {
		case u.Info()&types.IsBoolean != 0:
			return "!" + x
		case u.Info()&types.IsString != 0:
			return x + ".len == 0"
		case u.Info()&types.IsNumeric != 0:
			return x + " == 0"
		}
	case *types.Slice, *types.Map:
		if _, pm := t.isPMap(tt); pm {
			return x + ".len() == 0"
		}
		return x + ".len == 0"
	case *types.Array:
		if u.Len() == 0 {
			return "true"
		}
		return "false"
	case *types.Pointer:
		return "isnil(" + x + ")"
	case *types.Interface:
		if isErrorType(tt) {
			return x + " is none"
		}
		if u.Empty() {
			return x + " is go2v.Nil"
		}
	}
	return "false"
}

// jZeroCond is Go 1.24's omitzero test: IsZero() if the type has one,
// otherwise the zero value.
func (t *pkgT) jZeroCond(x string, tt types.Type) string {
	if m, ok := jsonMethod(tt, "IsZero", 0, 1); ok {
		if isNamedFrom(tt, "time", "Time") {
			return x + ".is_zero()"
		}
		if t.isTranslatedObj(m) {
			return x + "." + t.objName(m) + "()"
		}
	}
	switch u := tt.Underlying().(type) {
	case *types.Struct:
		var conds []string
		for i := 0; i < u.NumFields(); i++ {
			f := u.Field(i)
			name := t.objName(f)
			if f.Embedded() {
				if _, isPtr := f.Type().(*types.Pointer); !isPtr {
					name = t.embedFieldName(f)
				}
			}
			conds = append(conds, "("+t.jZeroCond(x+"."+name, f.Type())+")")
		}
		if len(conds) == 0 {
			return "true"
		}
		return strings.Join(conds, " && ")
	case *types.Array:
		return "false"
	}
	return t.jEmptyCond(x, tt)
}

func (t *pkgT) jEncStruct(w *jw, x string, st *types.Struct) {
	fields := t.jsonFields(st)
	w.p("b.write_u8(`{`)")
	dynamic := false
	for _, f := range fields {
		if f.omitEmpty || f.omitZero || jsonHasPtrSeg(f) {
			dynamic = true
		}
	}
	first := ""
	if dynamic {
		first = w.tmp("first")
		w.p("mut %s := true", first)
	}
	for n, f := range fields {
		var conds []string
		access := x
		for k, seg := range f.path {
			access += "." + seg.name
			if seg.ptr && k < len(f.path)-1 {
				conds = append(conds, "!isnil("+access+")")
			}
		}
		if f.omitEmpty {
			conds = append(conds, "!("+t.jEmptyCond(access, f.v.Type())+")")
		}
		if f.omitZero {
			conds = append(conds, "!("+t.jZeroCond(access, f.v.Type())+")")
		}
		if len(conds) > 0 {
			w.p("if %s {", strings.Join(conds, " && "))
			w.ind++
		}
		if dynamic {
			w.p("if !%s { b.write_u8(`,`) }", first)
			w.p("%s = false", first)
		} else if n > 0 {
			w.p("b.write_u8(`,`)")
		}
		w.p("b.write_string(%s)", jsonQuoteKey(f.name)[:len(jsonQuoteKey(f.name))-1]+":'")
		if f.asString {
			if b, ok := f.v.Type().Underlying().(*types.Basic); ok {
				t.jEncBasic(w, access, b, true)
			}
		} else {
			t.jEnc(w, access, f.v.Type())
		}
		if len(conds) > 0 {
			w.ind--
			w.p("}")
		}
	}
	if dynamic {
		w.p("_ = %s", first)
	}
	w.p("b.write_u8(`}`)")
}

func jsonHasPtrSeg(f jfield) bool {
	for k, s := range f.path {
		if s.ptr && k < len(f.path)-1 {
			return true
		}
	}
	return false
}

// ---- decoding ----

// jDec writes code decoding the JVal expression j into the V lvalue lv of
// Go type tt. Type errors are recorded in st and decoding continues.
func (t *pkgT) jDec(w *jw, lv string, tt types.Type, j string) {
	if n, ok := t.jsonOwnMethods(tt); ok {
		t.ensureJSONMethods(n)
		w.p("%s.go2v_jdec(%s, mut st)", lv, j)
		return
	}
	if t.jsonOpaque(tt) {
		w.p("st.type_err(%s, %s)", j, vQuote(tt.String()))
		return
	}
	if fn, ok := t.jsonHelper("jdec", tt); ok {
		w.p("%s(mut %s, %s, mut st)", fn, lv, j)
		return
	}
	t.jDecUnder(w, lv, tt, j)
}

func (t *pkgT) jDecUnder(w *jw, lv string, tt types.Type, j string) {
	tn := vStrLit(jsonTypeName(tt))
	switch {
	case isNamedFrom(tt, jsonPkg, "RawMessage"):
		w.p("%s = %s.RawMessage(%s.raw().bytes())", lv, jmod, j)
		return
	case isNamedFrom(tt, jsonPkg, "Number"):
		w.p("if %s.kind == .number { %s = %s.Number(%s.s) } else if %s.kind == .string_ { %s = %s.Number(%s.s) } else if %s.kind != .null { st.type_err(%s, %s) }", j, lv, jmod, j, j, lv, jmod, j, j, j, tn)
		return
	case isNamedFrom(tt, "time", "Time"):
		w.p("if %s.kind == .string_ {", j)
		w.p("\tif tpv_ := go_time.parse(go_time.rfc3339, %s.s) {\n\t\t%s = tpv_\n\t} else {\n\t\tst.set_err(err)\n\t}", j, lv)
		w.p("} else if %s.kind != .null { st.type_err(%s, %s) }", j, j, tn)
		return
	}
	if _, isPtr := tt.Underlying().(*types.Pointer); !isPtr {
		// call renders lv.m(arg), or the free function standing in for a
		// method of a named map type kept as a PMap
		call := func(m *types.Func, arg string) string {
			if fname, ok := t.pmapMethodFunc(m); ok {
				if m.Pkg() != t.pkg {
					fname = t.modRef(m.Pkg()) + "." + fname
				}
				r := lv
				if _, isPtr := m.Type().(*types.Signature).Recv().Type().(*types.Pointer); isPtr {
					r = "&" + lv
				}
				return fname + "(" + r + ", " + arg + ")"
			}
			return lv + "." + t.objName(m) + "(" + arg + ")"
		}
		if m, ok := jsonMethod(tt, "UnmarshalJSON", 1, 1); ok && t.isTranslatedObj(m) {
			w.p("%s or { st.set_err(err) }", call(m, j+".raw().bytes()"))
			return
		}
		if m, ok := jsonMethod(tt, "UnmarshalText", 1, 1); ok && t.isTranslatedObj(m) {
			w.p("if %s.kind == .string_ { %s or { st.set_err(err) } } else if %s.kind != .null { st.type_err(%s, %s) }", j, call(m, j+".s.bytes()"), j, j, tn)
			return
		}
	}
	vt := t.vType(tt)
	switch u := tt.Underlying().(type) {
	case *types.Basic:
		t.jDecBasic(w, lv, vt, u, j, tn)
	case *types.Pointer:
		w.p("if %s.kind == .null {", j)
		w.p("\t%s = unsafe { nil }", lv)
		w.p("} else {")
		w.ind++
		elem := u.Elem()
		if _, ok := t.jsonOwnMethods(elem); ok && !isNamedFrom(elem, "time", "Time") {
			w.p("if isnil(%s) { %s = &%s{} }", lv, lv, t.vType(elem))
			t.jDec(w, lv, elem, j)
		} else if _, isSt := elem.Underlying().(*types.Struct); isSt && !isNamedFrom(elem, "time", "Time") {
			w.p("if isnil(%s) { %s = &%s{} }", lv, lv, t.vType(elem))
			t.jDec(w, lv, elem, j)
		} else {
			tmp := w.tmp("pv")
			if _, isNamed := elem.(*types.Named); isNamed {
				w.p("mut %s := %s", tmp, t.zeroValue(elem))
			} else {
				w.p("mut %s := %s", tmp, t.zeroValue(elem))
			}
			w.p("if !isnil(%s) { %s = *%s }", lv, tmp, lv)
			t.jDec(w, tmp, elem, j)
			t.imports["go2v"] = true
			w.p("%s = go2v.new_val[%s](%s)", lv, t.vType(elem), tmp) // (&i64(x) would cast the number)
		}
		w.ind--
		w.p("}")
	case *types.Slice:
		t.imports["go2v"] = true
		w.p("if %s.kind == .null {", j)
		w.p("\tgo2v.json_nil(mut %s)", lv)
		if isByteElem(u.Elem()) {
			w.p("} else if %s.kind == .string_ {", j)
			w.p("\t%s = %s.bytes_of(%s.s) or { st.set_err(error('illegal base64 data')); []u8{} }", lv, jmod, j)
		}
		w.p("} else if %s.kind == .array {", j)
		w.ind++
		tmp, ji := w.tmp("arr"), w.tmp("x")
		_ = tmp
		tmp = lv
		w.p("%s.clear()", lv) // V miscompiles assigning a fresh array to a mut array parameter
		w.p("go2v.json_non_nil(mut %s)", lv)
		w.p("for %s in %s.arr {", ji, j)
		w.ind++
		e := w.tmp("e")
		w.p("mut %s := %s", e, t.zeroValue(u.Elem()))
		t.jDec(w, e, u.Elem(), ji)
		w.p("%s << %s", tmp, e)
		w.ind--
		w.p("}")
		w.ind--
		w.p("} else {")
		w.p("\tst.type_err(%s, %s)", j, tn)
		w.p("}")
	case *types.Array:
		w.p("if %s.kind == .array {", j)
		w.ind++
		ii := w.tmp("i")
		w.p("for %s in 0 .. %d {", ii, u.Len())
		w.ind++
		w.p("if %s < %s.arr.len {", ii, j)
		w.ind++
		t.jDec(w, lv+"["+ii+"]", u.Elem(), j+".arr["+ii+"]")
		w.ind--
		w.p("} else {")
		w.p("\t%s[%s] = %s", lv, ii, t.zeroValue(u.Elem()))
		w.p("}")
		w.ind--
		w.p("}")
		w.ind--
		w.p("} else if %s.kind != .null {", j)
		w.p("\tst.type_err(%s, %s)", j, tn)
		w.p("}")
	case *types.Map:
		kb, ok := u.Key().Underlying().(*types.Basic)
		if !ok || (kb.Info()&(types.IsString|types.IsInteger)) == 0 {
			w.p("st.type_err(%s, %s)", j, tn)
			return
		}
		_, isPM := t.isPMap(u)
		w.p("if %s.kind == .null {", j)
		if isPM {
			w.p("\t%s = %s", lv, t.zeroValue(tt))
		} else {
			w.p("\t%s = %s{}", lv, vt)
		}
		w.p("} else if %s.kind == .object {", j)
		w.ind++
		if isPM {
			w.p("if isnil(%s) { %s = go2v.new_pmap[%s, %s]() }", lv, lv, t.vType(u.Key()), t.elemType(u.Elem()))
		}
		ki, kk := w.tmp("i"), w.tmp("k")
		w.p("for %s, %s in %s.keys {", ki, kk, j)
		w.ind++
		e := w.tmp("e")
		w.p("mut %s := %s", e, t.zeroValue(u.Elem()))
		t.jDec(w, e, u.Elem(), j+".vals["+ki+"]")
		kv := t.vType(u.Key())
		if isPM {
			if kb.Info()&types.IsString == 0 {
				w.p("st.type_err(%s, %s)", j, tn)
			} else {
				w.p("%s.set(%s(%s), %s)", lv, kv, kk, e)
			}
		} else if kb.Info()&types.IsString != 0 {
			w.p("%s[%s(%s)] = %s", lv, kv, kk, e)
		} else {
			n, okv := w.tmp("n"), w.tmp("ok")
			if kb.Info()&types.IsUnsigned != 0 {
				w.p("%s, %s := %s.uint_of(%s, 64)", n, okv, jmod, kk)
			} else {
				w.p("%s, %s := %s.int_of(%s, 64)", n, okv, jmod, kk)
			}
			w.p("if %s { %s[%s(%s)] = %s } else { st.type_err(%s.JVal{ kind: .number }, %s) }", okv, lv, kv, n, e, jmod, vStrLit(jsonTypeName(u.Key())))
		}
		w.ind--
		w.p("}")
		w.ind--
		w.p("} else {")
		w.p("\tst.type_err(%s, %s)", j, tn)
		w.p("}")
	case *types.Struct:
		t.jDecStruct(w, lv, tt, u, j, tn)
	case *types.Interface:
		if u.Empty() {
			w.p("%s = st.to_any(%s)", lv, j)
			return
		}
		w.p("if %s.kind != .null { st.type_err(%s, %s) }", j, j, tn)
	default:
		w.p("st.type_err(%s, %s)", j, tn)
	}
}

func (t *pkgT) jDecBasic(w *jw, lv, vt string, b *types.Basic, j, tn string) {
	info := b.Info()
	switch {
	case info&types.IsBoolean != 0:
		w.p("if %s.kind == .bool_ { %s = %s(%s.b) } else if %s.kind != .null { st.type_err(%s, %s) }", j, lv, vt, j, j, j, tn)
	case info&types.IsInteger != 0:
		bits := 64
		switch b.Kind() {
		case types.Int8, types.Uint8:
			bits = 8
		case types.Int16, types.Uint16:
			bits = 16
		case types.Int32, types.Uint32:
			bits = 32
		}
		fn := "int_of"
		if info&types.IsUnsigned != 0 {
			fn = "uint_of"
		}
		n, ok := w.tmp("n"), w.tmp("ok")
		w.p("if %s.kind == .number {", j)
		w.p("\t%s, %s := %s.%s(%s.s, %d)", n, ok, jmod, fn, j, bits)
		w.p("\tif %s { %s = %s(%s) } else { st.num_err(%s, %s) }", ok, lv, vt, n, j, tn)
		w.p("} else if %s.kind != .null { st.type_err(%s, %s) }", j, j, tn)
	case info&types.IsFloat != 0:
		w.p("if %s.kind == .number { %s = %s(%s.s.f64()) } else if %s.kind != .null { st.type_err(%s, %s) }", j, lv, vt, j, j, j, tn)
	case info&types.IsString != 0:
		w.p("if %s.kind == .string_ { %s = %s(%s.s) } else if %s.kind != .null { st.type_err(%s, %s) }", j, lv, vt, j, j, j, tn)
	default:
		w.p("st.type_err(%s, %s)", j, tn)
	}
}

// jDecQuoted decodes a `,string` field: the JSON string holds the literal.
func (t *pkgT) jDecQuoted(w *jw, lv string, ft types.Type, j string) {
	b := ft.Underlying().(*types.Basic)
	inner := w.tmp("inner")
	w.p("if %s.kind == .string_ {", j)
	w.ind++
	if b.Info()&types.IsString != 0 {
		w.p("%s := %s.parse(%s.s.bytes()) or { %s.JVal{} }", inner, jmod, j, jmod)
	} else {
		w.p("%s := %s.parse(%s.s.bytes()) or { %s.JVal{ kind: .string_ } }", inner, jmod, j, jmod)
	}
	t.jDecBasic(w, lv, t.vType(ft), b, inner, vStrLit(jsonTypeName(ft)))
	w.ind--
	w.p("} else if %s.kind != .null {", j)
	w.p("\tst.set_err(error('json: invalid use of ,string struct tag, trying to unmarshal unquoted value into %s'))", jsonTypeName(ft))
	w.p("}")
}

func (t *pkgT) jDecStruct(w *jw, lv string, tt types.Type, st *types.Struct, j, tn string) {
	fields := t.jsonFields(st)
	structName := jsonTypeName(tt)
	if n, ok := tt.(*types.Named); ok {
		structName = n.Obj().Name()
	}
	w.p("if %s.kind == .object {", j)
	w.ind++
	saved := w.tmp("sv")
	w.p("%s := st.struct_", saved)
	ki, kk := w.tmp("i"), w.tmp("k")
	w.p("for %s, %s in %s.keys {", ki, kk, j)
	w.ind++
	if len(fields) == 0 {
		w.p("st.unknown_field(%s)", kk)
		w.p("_ = %s", ki)
	} else {
		// a match, not an if-else chain: V 0.5.3 caps nesting at 100 levels
		var exact, fold []string
		seenE, seenF := map[string]bool{}, map[string]bool{}
		for n, f := range fields {
			if !seenE[f.name] {
				seenE[f.name] = true
				exact = append(exact, fmt.Sprintf("%s { %d }", vStrLit(f.name), n))
			}
			if l := strings.ToLower(f.name); !seenF[l] {
				seenF[l] = true
				fold = append(fold, fmt.Sprintf("%s { %d }", vStrLit(l), n))
			}
		}
		idx := w.tmp("f")
		w.p("mut %s := match %s { %s else { -1 } }", idx, kk, strings.Join(exact, " "))
		w.p("if %s < 0 { %s = match %s.to_lower() { %s else { -1 } } }", idx, idx, kk, strings.Join(fold, " "))
		jv := w.tmp("jv")
		w.p("%s := %s.vals[%s]", jv, j, ki)
		w.p("match %s {", idx)
		w.ind++
		for n, f := range fields {
			w.p("%d {", n)
			w.ind++
			access := lv
			pushed := 0
			for k, seg := range f.path {
				access += "." + seg.name
				if k < len(f.path)-1 {
					if seg.ptr {
						w.p("if isnil(%s) { %s = &%s{} }", access, access, t.vType(seg.elem))
					}
					w.p("st.path << %s", vStrLit(seg.goName))
					pushed++
				}
			}
			w.p("st.struct_ = %s", vStrLit(structName))
			w.p("st.path << %s", vStrLit(f.name))
			pushed++
			if f.asString {
				t.jDecQuoted(w, access, f.v.Type(), jv)
			} else {
				t.jDec(w, access, f.v.Type(), jv)
			}
			for k := 0; k < pushed; k++ {
				w.p("st.path.delete_last()")
			}
			w.p("st.struct_ = %s", saved)
			w.ind--
			w.p("}")
		}
		w.p("else { st.unknown_field(%s) }", kk)
		w.ind--
		w.p("}")
	}
	w.ind--
	w.p("}")
	w.ind--
	w.p("} else if %s.kind != .null {", j)
	w.p("\tst.type_err(%s, %s)", j, tn)
	w.p("}")
}

// jsonByRefT: decode helpers take these by pointer (basics, and PMap
// maps, whose nil pointer the helper may replace).
func (t *pkgT) jsonByRefT(tt types.Type) bool {
	if _, ok := t.isPMap(tt); ok {
		return true
	}
	return jsonByRef(tt)
}

// jsonByRef reports decode targets V cannot take as mut parameters.
func jsonByRef(tt types.Type) bool {
	_, ok := tt.Underlying().(*types.Basic)
	return ok
}
