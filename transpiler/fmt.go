package transpiler

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"strconv"
	"strings"
)

func constInt(tv types.TypeAndValue) (int64, bool) {
	if tv.Value == nil {
		return 0, false
	}
	return constant.Int64Val(constant.ToInt(tv.Value))
}

// fmtValue renders a V string expression equal to Go's fmt output of e.
func (t *pkgT) fmtValue(e ast.Expr, verb rune, plus bool) string {
	tt := t.typeOf(e)
	tv := t.info.Types[e]
	if tv.Value != nil {
		ty := tv.Type
		if isUntyped(ty) {
			ty = types.Default(ty)
		}
		if verb == 'v' || verb == 's' {
			if _, named := ty.(*types.Named); !named {
				if s, ok := goConstString(tv.Value, ty); ok {
					return vQuote(s)
				}
			}
		}
		return t.fmtOf(t.constLit(tv.Value, ty), ty, verb, plus)
	}
	return t.fmtOf(t.expr(e), tt, verb, plus)
}

// atom parenthesises x unless it is already a primary expression.
func atom(x string) string {
	depth := 0
	inStr := byte(0)
	for i := 0; i < len(x); i++ {
		c := x[i]
		if inStr != 0 {
			if c == '\\' {
				i++
			} else if c == inStr {
				inStr = 0
			}
			continue
		}
		switch c {
		case '\'', '"', '`':
			inStr = c
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ' ', '+', '-', '*', '/', '%', '<', '>', '=', '!', '&', '|', '^':
			if depth == 0 && !(c == '&' && i == 0) && !(c == '-' && i == 0) {
				return "(" + x + ")"
			}
			if depth == 0 && i == 0 {
				return "(" + x + ")"
			}
		}
	}
	return x
}

// goConstString formats a constant exactly as Go's fmt would.
func goConstString(v constant.Value, ty types.Type) (string, bool) {
	b, ok := ty.Underlying().(*types.Basic)
	if !ok {
		return "", false
	}
	switch {
	case v.Kind() == constant.String:
		return constant.StringVal(v), true
	case v.Kind() == constant.Bool:
		return fmt.Sprint(constant.BoolVal(v)), true
	case b.Info()&types.IsFloat != 0:
		f, _ := constant.Float64Val(v)
		if b.Kind() == types.Float32 {
			return fmt.Sprint(float32(f)), true
		}
		return fmt.Sprint(f), true
	case b.Info()&types.IsInteger != 0:
		return constant.ToInt(v).ExactString(), true
	}
	return "", false
}

// fmtOf formats V expression x of Go type tt.
func (t *pkgT) fmtOf(x string, tt types.Type, verb rune, plus bool) string {
	x = atom(x)
	if tt == nil {
		return x + ".str()"
	}
	if t.foreignPrivate(tt) {
		t.warn(nil, "formatting %s (private to another package) approximated", tt)
		return "'{...}'"
	}
	if isErrorType(tt) {
		t.addHelper("errstr", "fn go2v_err_str(e IError) string {\n\tif e is none {\n\t\treturn '<nil>'\n\t}\n\treturn e.msg()\n}\n")
		return "go2v_err_str(" + x + ")"
	}
	if verb == 'v' || verb == 's' {
		if _, pm := isPMap(tt); pm {
			for _, mn := range []string{"Error", "String"} {
				if obj, _, _ := types.LookupFieldOrMethod(tt, true, t.pkg, mn); obj != nil {
					if f, ok := obj.(*types.Func); ok {
						if fname, ok := t.pmapMethodFunc(f); ok {
							if f.Pkg() != t.pkg {
								fname = t.modRef(f.Pkg()) + "." + fname
							}
							return fname + "(" + x + ")"
						}
					}
				}
			}
		}
		if _, isPtr := tt.(*types.Pointer); isPtr && (t.hasMethod(tt, "Error") || t.hasMethod(tt, "String")) {
			// V miscompiles .str() on some generic-returned references:
			// call it on a local
			m := "str"
			if t.hasMethod(tt, "Error") {
				m = "msg"
			}
			h := "go2v_pstr_" + mangle(t.vType(tt))
			t.addHelper(h, "fn "+h+"(p "+t.vType(tt)+") string {\n\tmut q := unsafe { p }\n\treturn q."+m+"()\n}\n")
			return h + "(" + x + ")"
		}
		if (t.hasMethod(tt, "Error") || t.hasMethod(tt, "String")) && t.fmtMethodMut(tt) && !isIdentLike(x) {
			// mut String/Error needs a mutable variable receiver
			m := "str"
			if t.hasMethod(tt, "Error") {
				m = "msg"
			}
			h := "go2v_m" + m + "_" + mangle(t.vType(tt))
			t.addHelper(h, "fn "+h+"(x "+t.vType(tt)+") string {\n\tmut y := unsafe { x }\n\treturn y."+m+"()\n}\n")
			return h + "(" + x + ")"
		}
		if t.hasMethod(tt, "Error") {
			return x + ".msg()"
		}
		if t.hasMethod(tt, "String") {
			return x + ".str()"
		}
	}
	switch u := tt.Underlying().(type) {
	case *types.Basic:
		switch {
		case u.Info()&types.IsString != 0:
			if _, named := tt.(*types.Named); named {
				if strings.HasSuffix(x, ")") {
					return "'${" + x + "}'" // V cannot cast a call result by address
				}
				return "string(" + x + ")"
			}
			return x
		case u.Info()&types.IsBoolean != 0:
			return x + ".str()"
		case u.Info()&types.IsFloat != 0:
			t.ensureFloatHelper()
			if u.Kind() == types.Float32 {
				return "go2v_fmt_f32(" + x + ")"
			}
			return "go2v_fmt_f64(f64(" + x + "))"
		case u.Info()&types.IsInteger != 0:
			if verb == 'c' {
				return "rune(" + x + ").str()"
			}
			vt := t.vType(tt)
			if vt == "rune" || vt == "u8" {
				return "int(" + x + ").str()"
			}
			if _, named := tt.(*types.Named); named {
				return t.vType(u) + "(" + x + ").str()"
			}
			return x + ".str()"
		}
	case *types.Pointer:
		if _, isStruct := u.Elem().Underlying().(*types.Struct); isStruct {
			if t.hasMethod(u.Elem(), "String") && (verb == 'v' || verb == 's') {
				return x + ".str()"
			}
			return "'&' + " + t.fmtOf("(*"+x+")", u.Elem(), verb, plus)
		}
		return "'0x' + u64(voidptr(" + x + ")).hex()"
	case *types.Slice, *types.Array:
		var elem types.Type
		if s, ok := u.(*types.Slice); ok {
			elem = s.Elem()
		} else {
			elem = u.(*types.Array).Elem()
		}
		if b, ok := elem.Underlying().(*types.Basic); ok && b.Kind() == types.Byte && verb == 's' {
			return x + ".bytestr()"
		}
		name := t.fmtHelperName(tt, verb, plus)
		if _, done := t.helpers[name]; !done {
			t.addHelper(name, "")
			arg := t.vType(tt)
			body := fmt.Sprintf("fn %s(a %s) string {\n\tmut parts := []string{}\n\tfor x in a {\n\t\tparts << %s\n\t}\n\treturn '[' + parts.join(' ') + ']'\n}\n", name, arg, t.fmtOf("x", elem, verb, plus))
			t.helpers[name] = body
		}
		return name + "(" + x + ")"
	case *types.Map:
		name := t.fmtHelperName(tt, verb, plus)
		if pm, ok := isPMap(tt); ok {
			if _, done := t.helpers[name]; !done {
				t.addHelper(name, "")
				// unsorted: identity keys have no stable order
				t.helpers[name] = fmt.Sprintf("fn %s(m %s) string {\n\tmut parts := []string{}\n\tfor pk, v in m.rvals() {\n\t\tk := m.keys[pk] or { continue }\n\t\tparts << %s + ':' + %s\n\t}\n\treturn 'map[' + parts.join(' ') + ']'\n}\n", name, t.vType(tt), t.fmtOf("k", pm.Key(), verb, plus), t.fmtOf("v", pm.Elem(), verb, plus))
			}
			return name + "(" + x + ")"
		}
		if _, done := t.helpers[name]; !done {
			t.addHelper(name, "")
			arg := t.vType(tt)
			body := fmt.Sprintf("fn %s(m %s) string {\n\tmut keys := m.keys()\n\tkeys.sort()\n\tmut parts := []string{}\n\tfor k in keys {\n\t\tparts << %s + ':' + %s\n\t}\n\treturn 'map[' + parts.join(' ') + ']'\n}\n", name, arg, t.fmtOf("k", u.Key(), verb, plus), t.fmtOf("m[k]", u.Elem(), verb, plus))
			t.helpers[name] = body
		}
		return name + "(" + x + ")"
	case *types.Struct:
		if named, ok := tt.(*types.Named); ok && named.Obj().Pkg() != nil && (!t.isTranslated(named.Obj().Pkg().Path()) || (named.Obj().Pkg() != t.pkg && !named.Obj().Exported())) {
			t.warn(nil, "formatting %s (internals of a non-translated package) approximated", tt)
			return "'{}'"
		}
		name := t.fmtHelperName(tt, verb, plus)
		if _, done := t.helpers[name]; !done {
			t.addHelper(name, "")
			var parts []string
			for i := 0; i < u.NumFields(); i++ {
				f := u.Field(i)
				var p string
				if _, isPtr := f.Type().Underlying().(*types.Pointer); isPtr && !t.hasMethod(f.Type(), "String") && !t.hasMethod(f.Type(), "Error") {
					// Go prints nested pointers as addresses
					if f.Embedded() {
						p = "'0x' + u64(voidptr(&s." + t.objName(f) + ")).hex()"
					} else {
						p = "'0x' + u64(voidptr(s." + t.objName(f) + ")).hex()"
					}
				} else {
					p = t.fmtOf("s."+t.objName(f), f.Type(), verb, plus)
				}
				if plus {
					p = vQuote(f.Name()+":") + " + " + p
				}
				parts = append(parts, p)
			}
			joined := "''"
			if len(parts) > 0 {
				// an array join keeps V's expression depth small for wide structs
				joined = "[" + strings.Join(parts, ", ") + "].join(' ')"
			}
			body := fmt.Sprintf("fn %s(s_ %s) string {\n\tmut s := unsafe { s_ }\n\treturn '{' + %s + '}'\n}\n", name, t.vType(tt), joined)
			t.helpers[name] = body
		}
		return name + "(" + x + ")"
	case *types.Interface:
		return t.fmtIface(x, tt, verb, plus)
	}
	return x + ".str()"
}

func (t *pkgT) fmtHelperName(tt types.Type, verb rune, plus bool) string {
	suffix := string(verb)
	if plus {
		suffix += "p"
	}
	return "go2v_fmt_" + mangle(t.vType(tt)) + "_" + suffix
}

// fmtIface formats an interface value by testing for known implementers.
func (t *pkgT) fmtIface(x string, tt types.Type, verb rune, plus bool) string {
	iface := tt.Underlying().(*types.Interface)
	name := t.fmtHelperName(tt, verb, plus)
	if _, done := t.helpers[name]; done {
		return name + "(" + x + ")"
	}
	t.addHelper(name, "")
	var ifs []string
	ts, ptr := t.implementerTypes(iface)
	for i, nt := range ts {
		var ct types.Type = nt
		if ptr[i] {
			ct = types.NewPointer(nt)
		}
		ifs = append(ifs, fmt.Sprintf("\tif %s {\n\t\treturn %s\n\t}\n", t.ifaceTest("v", tt, ct), t.fmtOf(t.ifaceExtract("v", tt, ct), ct, verb, plus)))
	}
	if iface.Empty() {
		for _, b := range []types.Type{types.Typ[types.Int], types.Typ[types.String], types.Typ[types.Bool], types.Typ[types.Float64], types.Typ[types.Int64], types.Typ[types.Rune], types.Typ[types.Byte]} {
			ifs = append(ifs, fmt.Sprintf("\tif %s {\n\t\treturn %s\n\t}\n", t.ifaceTest("v", tt, b), t.fmtOf(t.ifaceExtract("v", tt, b), b, verb, plus)))
		}
	}
	nilCheck := ""
	if n := t.nilIface(tt); n != "" {
		nilCheck = "\tif v is " + n + " {\n\t\treturn '<nil>'\n\t}\n"
	}
	t.helpers[name] = fmt.Sprintf("fn %s(v %s) string {\n%s%s\treturn '?'\n}\n", name, t.vType(tt), nilCheck, strings.Join(ifs, ""))
	return name + "(" + x + ")"
}

func (t *pkgT) hasMethod(tt types.Type, name string) bool {
	ms := types.NewMethodSet(tt)
	for i := 0; i < ms.Len(); i++ {
		if ms.At(i).Obj().Name() == name {
			sig := ms.At(i).Obj().Type().(*types.Signature)
			return sig.Params().Len() == 0 && sig.Results().Len() == 1
		}
	}
	return false
}

func (t *pkgT) ensureFloatHelper() {
	t.addHelper("fmtf64", `// go2v_fmt_f64 formats like Go's %v for float64 (shortest repr, %g rules).
fn go2v_fmt_f64(f f64) string {
	if f != f {
		return 'NaN'
	}
	if f > 1.7976931348623157e+308 {
		return '+Inf'
	}
	if f < -1.7976931348623157e+308 {
		return '-Inf'
	}
	return go2v_fmt_g(f.str())
}

fn go2v_fmt_f32(f f32) string {
	return go2v_fmt_g(f.str())
}

fn go2v_fmt_g(s0 string) string {
	mut s := s0
	mut neg := false
	if s.starts_with('-') {
		neg = true
		s = s[1..]
	}
	mut mant := s
	mut exp := 0
	idx := s.index_any('eE')
	if idx >= 0 {
		mant = s[..idx]
		exp = s[idx + 1..].int()
	}
	mut intpart := mant
	mut frac := ''
	if dot := mant.index('.') {
		intpart = mant[..dot]
		frac = mant[dot + 1..]
	}
	mut digits := (intpart + frac).trim_left('0')
	lead := (intpart + frac).len - digits.len
	mut dp := intpart.len + exp - lead
	digits = digits.trim_right('0')
	if digits == '' {
		return if neg { '-0' } else { '0' }
	}
	x := dp - 1
	mut out := ''
	if x < -4 || x >= 6 {
		out = digits[..1]
		if digits.len > 1 {
			out += '.' + digits[1..]
		}
		out += 'e'
		out += if x < 0 { '-' } else { '+' }
		ax := if x < 0 { -x } else { x }
		if ax < 10 {
			out += '0'
		}
		out += ax.str()
	} else if dp <= 0 {
		out = '0.' + '0'.repeat(-dp) + digits
	} else if dp >= digits.len {
		out = digits + '0'.repeat(dp - digits.len)
	} else {
		out = digits[..dp] + '.' + digits[dp..]
	}
	return if neg { '-' + out } else { out }
}
`)
}

// ---- format strings ----

type fmtPiece struct {
	lit   string
	verb  rune
	flags string
	width string
	prec  string
	arg   int
}

func parseFormat(f string) ([]fmtPiece, bool) {
	var out []fmtPiece
	var lit strings.Builder
	arg := 0
	for i := 0; i < len(f); i++ {
		c := f[i]
		if c != '%' {
			lit.WriteByte(c)
			continue
		}
		i++
		if i >= len(f) {
			return nil, false
		}
		if f[i] == '%' {
			lit.WriteByte('%')
			continue
		}
		if lit.Len() > 0 {
			out = append(out, fmtPiece{lit: lit.String()})
			lit.Reset()
		}
		p := fmtPiece{arg: arg}
		for i < len(f) && strings.ContainsRune("+-# 0", rune(f[i])) {
			p.flags += string(f[i])
			i++
		}
		for i < len(f) && f[i] >= '0' && f[i] <= '9' {
			p.width += string(f[i])
			i++
		}
		if i < len(f) && f[i] == '.' {
			i++
			p.prec = "."
			for i < len(f) && f[i] >= '0' && f[i] <= '9' {
				p.prec += string(f[i])
				i++
			}
		}
		if i >= len(f) || f[i] == '*' || f[i] == '[' {
			return nil, false
		}
		p.verb = rune(f[i])
		arg++
		out = append(out, p)
	}
	if lit.Len() > 0 {
		out = append(out, fmtPiece{lit: lit.String()})
	}
	return out, true
}

// sprintf renders a V string expression for fmt.Sprintf(format, args...).
func (t *pkgT) sprintf(c *ast.CallExpr, fmtArg ast.Expr, args []ast.Expr) string {
	tv := t.info.Types[fmtArg]
	if tv.Value == nil || tv.Value.Kind() != constant.String {
		return t.dynSprintf(c, fmtArg, args)
	}
	pieces, ok := parseFormat(constant.StringVal(tv.Value))
	if !ok {
		t.warn(c, "unsupported format string")
		return "'UNSUPPORTED_FORMAT'"
	}
	var parts []string
	for _, p := range pieces {
		if p.verb == 0 {
			parts = append(parts, vQuote(p.lit))
			continue
		}
		if p.arg >= len(args) {
			parts = append(parts, vQuote("%!"+string(p.verb)+"(MISSING)"))
			continue
		}
		parts = append(parts, t.fmtVerb(p, args[p.arg]))
	}
	if len(parts) == 0 {
		return "''"
	}
	return strings.Join(parts, " + ")
}

func (t *pkgT) fmtVerb(p fmtPiece, a ast.Expr) string {
	return t.fmtVerb2(p, a)
}

func (t *pkgT) fmtVerb2(p fmtPiece, a ast.Expr) string {
	tt := t.typeOf(a)
	spec := ""
	minus := strings.Contains(p.flags, "-")
	zero := strings.Contains(p.flags, "0")
	if p.width != "" {
		if minus {
			spec = "-" + p.width
		} else if zero {
			spec = "0" + p.width
		} else {
			spec = p.width
		}
	}
	interp := func(x, extra string) string {
		s := spec + p.prec + extra
		if s == "" {
			return x
		}
		return "'${" + x + ":" + s + "}'"
	}
	pad := func(s string) string {
		if p.width == "" {
			return s
		}
		t.addHelper("pad", "fn go2v_pad(s string, w int, left bool) string {\n\tn := s.runes().len\n\tif n >= w {\n\t\treturn s\n\t}\n\tif left {\n\t\treturn s + ' '.repeat(w - n)\n\t}\n\treturn ' '.repeat(w - n) + s\n}\n")
		return fmt.Sprintf("go2v_pad(%s, %s, %v)", s, p.width, minus)
	}
	x := ""
	if tv := t.info.Types[a]; tv.Value != nil {
		ty := tv.Type
		if isUntyped(ty) {
			ty = types.Default(ty)
		}
		x = t.constLit(tv.Value, ty)
		tt = ty
	} else {
		x = atom(t.expr(a))
	}
	var basic *types.Basic
	if tt != nil {
		basic, _ = tt.Underlying().(*types.Basic)
	}
	switch p.verb {
	case 'v':
		return pad(t.fmtOf(x, tt, 'v', strings.Contains(p.flags, "+")))
	case 's':
		return pad(t.fmtOf(x, tt, 's', false))
	case 'd':
		if basic != nil && basic.Info()&types.IsInteger != 0 {
			vx := x
			if _, named := tt.(*types.Named); named || t.vType(tt) == "rune" || t.vType(tt) == "u8" {
				vx = "i64(" + x + ")"
			}
			if strings.Contains(p.flags, "+") {
				t.addHelper("plus", "fn go2v_plus(n i64) string {\n\treturn if n >= 0 { '+' + n.str() } else { n.str() }\n}\n")
				return pad("go2v_plus(i64(" + x + "))")
			}
			if spec == "" {
				return vx + ".str()"
			}
			return interp(vx, "")
		}
		return pad(t.fmtOf(x, tt, 'd', false))
	case 'f', 'F', 'e', 'g':
		prec := p.prec
		if p.verb == 'f' || p.verb == 'F' {
			if prec == "" {
				prec = ".6"
			}
			return "'${f64(" + x + "):" + spec + prec + "f}'"
		}
		if p.verb == 'e' {
			if prec == "" {
				prec = ".6"
			}
			return "'${f64(" + x + "):" + spec + prec + "e}'"
		}
		t.ensureFloatHelper()
		return pad("go2v_fmt_f64(f64(" + x + "))")
	case 't':
		return pad(x + ".str()")
	case 'c':
		return pad("rune(" + x + ").str()")
	case 'q':
		t.ensureQuoteHelper()
		if basic != nil && basic.Info()&types.IsInteger != 0 {
			return pad("go2v_quote_rune(rune(" + x + "))")
		}
		return pad("go2v_quote(" + t.fmtOf(x, tt, 's', false) + ")")
	case 'x', 'X':
		if basic != nil && basic.Info()&types.IsString != 0 {
			h := x + ".bytes().hex()"
			if p.verb == 'X' {
				h += ".to_upper()"
			}
			return pad(h)
		}
		if basic != nil && basic.Info()&types.IsInteger != 0 {
			return "'${" + x + ":" + spec + string(p.verb) + "}'"
		}
		if s, ok := tt.Underlying().(*types.Slice); ok {
			if b, ok := s.Elem().Underlying().(*types.Basic); ok && b.Kind() == types.Byte {
				h := x + ".hex()"
				if p.verb == 'X' {
					h += ".to_upper()"
				}
				return pad(h)
			}
		}
	case 'o':
		return "'${" + x + ":" + spec + "o}'"
	case 'b':
		return "'${" + x + ":" + spec + "b}'"
	case 'T':
		if types.IsInterface(tt) && !isErrorType(tt) {
			return pad(t.dynTypeName(x, tt))
		}
		return pad(vQuote(goTypeString(tt, t.pkg)))
	case 'p':
		if types.IsInterface(tt) {
			t.imports["go2v"] = true
			return "'0x' + u64(go2v.ikey(" + x + ")).hex()"
		}
		return "'0x' + u64(voidptr(" + x + ")).hex()"
	}
	t.warn(a, "unsupported verb %%%c", p.verb)
	return pad(t.fmtOf(x, tt, 'v', false))
}

func goTypeString(tt types.Type, pkg *types.Package) string {
	return types.TypeString(tt, func(p *types.Package) string { return p.Name() })
}

func (t *pkgT) ensureQuoteHelper() {
	t.addHelper("quote", `fn go2v_quote(s string) string {
	mut b := []u8{}
	b << u8(34)
	for r in s.runes() {
		match r {
			`+"`\"`"+` { b << '\\"'.bytes() }
			`+"`\\\\`"+` { b << '\\\\'.bytes() }
			`+"`\\n`"+` { b << '\\n'.bytes() }
			`+"`\\t`"+` { b << '\\t'.bytes() }
			`+"`\\r`"+` { b << '\\r'.bytes() }
			else {
				if r < 32 || r == 127 {
					b << '\\x'.bytes()
					b << '${u8(r):02x}'.bytes()
				} else {
					b << r.str().bytes()
				}
			}
		}
	}
	b << u8(34)
	return b.bytestr()
}

fn go2v_quote_rune(r rune) string {
	if r == `+"`'`"+` {
		return "'\\\\''"
	}
	q := go2v_quote(r.str())
	return "'" + q[1..q.len - 1] + "'"
}
`)
}

// sprint mimics fmt.Sprint / Print spacing; ln selects Sprintln rules.
func (t *pkgT) sprint(args []ast.Expr, ln bool) string {
	if len(args) == 0 {
		return "''"
	}
	var parts []string
	for i, a := range args {
		if i > 0 {
			if ln {
				parts = append(parts, "' '")
			} else if !t.isStringTyped(args[i-1]) && !t.isStringTyped(a) {
				parts = append(parts, "' '")
			}
		}
		parts = append(parts, t.fmtValue(a, 'v', false))
	}
	return strings.Join(parts, " + ")
}

func (t *pkgT) isStringTyped(e ast.Expr) bool {
	tt := t.typeOf(e)
	if tt == nil {
		return false
	}
	b, ok := tt.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}

var _ = strconv.Itoa

// foreignPrivate reports whether tt mentions an unexported type of another
// package, which V code here cannot name.
func (t *pkgT) foreignPrivate(tt types.Type) bool {
	switch x := tt.(type) {
	case *types.Named:
		return x.Obj().Pkg() != nil && x.Obj().Pkg() != t.pkg && !x.Obj().Exported()
	case *types.Pointer:
		return t.foreignPrivate(x.Elem())
	case *types.Slice:
		return t.foreignPrivate(x.Elem())
	case *types.Array:
		return t.foreignPrivate(x.Elem())
	case *types.Map:
		return t.foreignPrivate(x.Key()) || t.foreignPrivate(x.Elem())
	}
	return false
}

// dynTypeName renders Go's %T of an interface value: its dynamic type.
func (t *pkgT) dynTypeName(x string, tt types.Type) string {
	name := "go2v_typename_" + mangle(t.vType(tt))
	if _, done := t.helpers[name]; !done {
		t.addHelper(name, "")
		iface := tt.Underlying().(*types.Interface)
		var b strings.Builder
		if n := t.nilIface(tt); n != "" {
			b.WriteString("\tif v is " + n + " {\n\t\treturn '<nil>'\n\t}\n")
		}
		ts, ptr := t.implementerTypes(iface)
		for i, nt := range ts {
			var ct types.Type = nt
			if ptr[i] {
				ct = types.NewPointer(nt)
			}
			b.WriteString("\tif " + t.ifaceTest("v", tt, ct) + " {\n\t\treturn " + vQuote(types.TypeString(ct, func(p *types.Package) string { return p.Name() })) + "\n\t}\n")
		}
		if iface.Empty() {
			for _, bt := range []types.Type{types.Typ[types.Int], types.Typ[types.String], types.Typ[types.Bool], types.Typ[types.Float64], types.Typ[types.Int64], types.Typ[types.Rune], types.Typ[types.Byte]} {
				b.WriteString("\tif " + t.ifaceTest("v", tt, bt) + " {\n\t\treturn " + vQuote(bt.String()) + "\n\t}\n")
			}
		}
		t.helpers[name] = "fn " + name + "(v " + t.vType(tt) + ") string {\n" + b.String() + "\treturn '?'\n}\n"
	}
	return name + "(" + x + ")"
}

// dynSprintf formats with a format string known only at run time.
func (t *pkgT) dynSprintf(c *ast.CallExpr, fmtArg ast.Expr, args []ast.Expr) string {
	t.imports["go2v"] = true
	f := t.expr(fmtArg)
	if c.Ellipsis.IsValid() && len(args) == 1 {
		return "go2v.sprintf(" + f + ", " + t.expr(args[0]) + ")"
	}
	anyT := types.Universe.Lookup("any").Type()
	var vs []string
	for _, a := range args {
		at := t.typeOf(a)
		if at != nil && !types.IsInterface(at) && (t.hasMethod(at, "String") || t.hasMethod(at, "Error")) {
			vs = append(vs, "go2v.Any("+t.fmtOf(t.expr(a), at, 'v', false)+")")
			continue
		}
		vs = append(vs, t.valueExpr(a, anyT, false))
	}
	if len(vs) == 0 {
		return "go2v.sprintf(" + f + ", []go2v.Any{})"
	}
	return "go2v.sprintf(" + f + ", [" + strings.Join(vs, ", ") + "])"
}
