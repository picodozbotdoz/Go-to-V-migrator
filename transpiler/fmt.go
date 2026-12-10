package transpiler

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

func constInt(tv types.TypeAndValue) (int64, bool) {
	if tv.Value == nil {
		return 0, false
	}
	return constant.Int64Val(constant.ToInt(tv.Value))
}

// fmtFlags are the width/precision/flag settings of one format verb. They are
// baked into composite formatting helpers (whose names carry f.key()) so a
// helper reproduces Go's output exactly, including bad-verb markers whose
// padding goes inside the %!verb(...) parentheses.
type fmtFlags struct {
	width string // "" when absent
	prec  string // "" when absent, otherwise ".N"
	minus bool
	zero  bool
	hash  bool // %#v: Go-syntax rendering (also %#x/%#o/%#X prefixes, %#q backquotes)
	space bool // " ": sign-space on integers, per-byte hex on strings/[]byte
}

func flagsOf(p fmtPiece) fmtFlags {
	return fmtFlags{width: p.width, prec: p.prec, minus: strings.Contains(p.flags, "-"), zero: strings.Contains(p.flags, "0"), hash: strings.Contains(p.flags, "#"), space: strings.Contains(p.flags, " ")}
}

func (f fmtFlags) plain() bool { return f.width == "" && f.prec == "" }

// key renders the flags for use inside a helper name ("" when default).
func (f fmtFlags) key() string {
	if f.plain() && !f.minus && !f.zero && !f.hash {
		return ""
	}
	k := ""
	if f.hash {
		k += "h"
	}
	k += "w" + f.width + strings.Replace(f.prec, ".", "p", 1)
	if f.minus {
		k += "m"
	}
	if f.zero {
		k += "z"
	}
	return k
}

// spec renders the flags in V interpolation syntax ("${x:SPEC}").
func (f fmtFlags) spec() string {
	if f.width == "" {
		return f.prec
	}
	switch {
	case f.minus:
		return "-" + f.width + f.prec
	case f.zero:
		return "0" + f.width + f.prec
	default:
		return f.width + f.prec
	}
}

// intSpec is spec() for integer verbs: V rejects a precision there, and
// Go's %.Nd means at least N digits, i.e. zero-padding to N.
func (f fmtFlags) intSpec() string {
	if f.prec == "" {
		return f.spec()
	}
	n := strings.TrimPrefix(f.prec, ".")
	g := f
	g.prec = ""
	if f.width == "" && n != "" && n != "0" {
		return "0" + n
	}
	return g.spec()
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
		return t.fmtOf(t.constLit(tv.Value, ty), ty, verb, plus, fmtFlags{})
	}
	return t.fmtOf(t.expr(e), tt, verb, plus, fmtFlags{})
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

// ensureTrunc adds the rune-safe string truncation helper used by
// precisions ("%.2s" cuts after 2 runes, not bytes).
func (t *pkgT) ensureTrunc() {
	t.addHelper("trunc", "fn go2v_trunc(s string, n int) string {\n\tr := s.runes()\n\tif r.len <= n {\n\t\treturn s\n\t}\n\treturn r[..n].string()\n}\n")
}

// fmtFinish applies precision (string leaves truncate by runes, like Go) and
// width padding to a leaf formatting expression.
func (t *pkgT) fmtFinish(x string, strish bool, f fmtFlags) string {
	if strish && f.prec != "" {
		t.ensureTrunc()
		n := strings.TrimPrefix(f.prec, ".")
		x = "go2v_trunc(" + x + ", " + n + ")"
	}
	if f.width != "" {
		t.addHelper("pad", "fn go2v_pad(s string, w int, left bool, zero bool) string {\n\tn := s.runes().len\n\tif n >= w {\n\t\treturn s\n\t}\n\tch := if zero { '0' } else { ' ' }\n\tif left {\n\t\treturn s + ch.repeat(w - n)\n\t}\n\treturn ch.repeat(w - n) + s\n}\n")
		x = fmt.Sprintf("go2v_pad(%s, %s, %v, %v)", x, f.width, f.minus, f.zero)
	}
	return x
}

// fmtQuote renders "..." quoting with precision applied inside the quotes
// (Go truncates the operand before quoting) and width outside.
func (t *pkgT) fmtQuote(x string, f fmtFlags) string {
	t.ensureQuoteHelper()
	if f.prec != "" {
		t.ensureTrunc()
		n := strings.TrimPrefix(f.prec, ".")
		x = "go2v_trunc(" + x + ", " + n + ")"
	}
	return t.fmtFinish("go2v_quote("+x+")", false, f)
}

// fmtBad renders Go's "%!verb(type=value)" marker for a verb that does not
// apply to tt. The flags apply to the inner %v rendering, matching Go
// ("%5s" on 42 gives "%!s(int=   42)").
func (t *pkgT) fmtBad(x string, tt types.Type, verb rune, plus bool, f fmtFlags) string {
	inner := t.fmtOf(x, tt, 'v', plus, f)
	return "'%!" + string(verb) + "(" + goTypeName(tt) + "=' + " + inner + " + ')'"
}

// validLeafVerb reports whether verb applies to a leaf of type tt (Go's
// rules for basic values and String/Error implementers). Composite types are
// always "valid": formatting recurses and the leaves decide.
func validLeafVerb(t *pkgT, tt types.Type, verb rune) bool {
	switch verb {
	case 'v', 'T', 'p':
		return true
	}
	if isErrorType(tt) {
		return verb == 's' || verb == 'q' || verb == 'x' || verb == 'X'
	}
	if types.IsInterface(tt) {
		return true // dynamic type decides inside the helper; never mark here
	}
	if t.hasMethod(tt, "String") || t.hasMethod(tt, "Error") {
		return verb == 's' || verb == 'q' || verb == 'x' || verb == 'X'
	}
	u := tt.Underlying()
	b, ok := u.(*types.Basic)
	if !ok {
		return true // composites recurse; leaves decide
	}
	switch {
	case b.Info()&types.IsString != 0:
		return verb == 's' || verb == 'q' || verb == 'x' || verb == 'X'
	case b.Info()&types.IsBoolean != 0:
		return verb == 't'
	case b.Info()&types.IsInteger != 0:
		return verb == 'd' || verb == 'c' || verb == 'o' || verb == 'b' || verb == 'x' || verb == 'X' || verb == 'q' || verb == 'U'
	case b.Info()&types.IsFloat != 0:
		return verb == 'f' || verb == 'F' || verb == 'e' || verb == 'E' || verb == 'g' || verb == 'G' || verb == 'x' || verb == 'X' || verb == 'b'
	}
	return true
}

// fmtOf formats V expression x of Go type tt like Go's fmt with the given
// verb and flags.
func (t *pkgT) fmtOf(x string, tt types.Type, verb rune, plus bool, f fmtFlags) string {
	x = atom(x)
	if tt == nil {
		return x + ".str()"
	}
	if b, ok := tt.(*types.Basic); ok && b.Info()&types.IsString == 0 && genericCallRe.MatchString(x) {
		// V 0.5.3: `'a' + f[int](x).str()` loses the .str() in C
		x = t.vType(tt) + "(" + x + ")"
	}
	if _, isTP := tt.(*types.TypeParam); isTP {
		// a type parameter's value formats by its instantiated dynamic type
		t.imports["go2v"] = true
		x = "go2v.any_of(" + x + ")"
		tt = types.Universe.Lookup("any").Type()
	}
	if t.foreignPrivate(tt) {
		t.warn(nil, "formatting %s (private to another package) approximated", tt)
		return "'{...}'"
	}
	if isErrorType(tt) {
		t.addHelper("errstr", "fn go2v_err_str(e IError) string {\n\tif e is none {\n\t\treturn '<nil>'\n\t}\n\treturn e.msg()\n}\n")
		m := "go2v_err_str(" + x + ")"
		switch verb {
		case 'q':
			return t.fmtQuote(m, f)
		case 'x', 'X':
			h := m + ".bytes().hex()"
			if verb == 'X' {
				h += ".to_upper()"
			}
			return t.fmtFinish(h, false, f)
		}
		return t.fmtFinish(m, true, f)
	}
	if f.hash && verb == 'v' {
		return t.fmtHash(x, tt, f)
	}
	if !validLeafVerb(t, tt, verb) {
		return t.fmtBad(x, tt, verb, plus, f)
	}
	if n, ok := types.Unalias(tt).(*types.Named); ok && (verb == 'v' || verb == 's') && n.Obj().Pkg() != nil &&
		n.Obj().Pkg().Path() == "io/fs" && n.Obj().Name() == "FileMode" {
		return t.methodFinish("go2v.file_mode_str("+x+")", verb, f) // mapped to u32: no V str()
	}
	if verb == 'v' || verb == 's' || verb == 'q' || verb == 'x' || verb == 'X' {
		if _, pm := t.isPMap(tt); pm {
			for _, mn := range []string{"Error", "String"} {
				if obj, _, _ := types.LookupFieldOrMethod(tt, true, t.pkg, mn); obj != nil {
					if f2, ok := obj.(*types.Func); ok {
						if fname, ok := t.pmapMethodFunc(f2); ok {
							if f2.Pkg() != t.pkg {
								fname = t.modRef(f2.Pkg()) + "." + fname
							}
							return t.methodFinish(fname+"("+x+")", verb, f)
						}
					}
				}
			}
		}
		if t.vType(derefType(tt)) == "strings.Builder" && t.hasMethod(tt, "String") {
			// bytes.Buffer / strings.Builder: V's Builder.str() empties
			// the builder, Go's String() does not
			return t.methodFinish(x+".bytestr()", verb, f)
		}
		if rx, et, ok := t.fmtRefEmbedRecv(x, tt); ok {
			// String/Error promoted through a field V keeps as a plain
			// field (bytes.Buffer, pointers, interfaces): V would not
			// promote it and would fall back to its own struct str()
			return t.fmtOf(rx, et, verb, plus, f)
		}
		if _, isPtr := tt.(*types.Pointer); isPtr && (t.hasMethod(tt, "Error") || t.hasMethod(tt, "String")) {
			// V miscompiles .str() on some generic-returned references:
			// call it on a local
			m := "str"
			if t.hasMethod(tt, "Error") {
				m = "msg"
			}
			h := "go2v_pstr_" + mangle(t.vType(tt))
			t.addHelper(h, "fn "+h+"(p "+t.vType(tt)+") string {\n\tmut go2v_q := unsafe { p }\n\treturn go2v_q."+m+"()\n}\n")
			return t.methodFinish(h+"("+x+")", verb, f)
		}
		if (t.hasMethod(tt, "Error") || t.hasMethod(tt, "String")) && t.fmtMethodMut(tt) && !isIdentLike(x) {
			// mut String/Error needs a mutable variable receiver
			m := "str"
			if t.hasMethod(tt, "Error") {
				m = "msg"
			}
			h := "go2v_m" + m + "_" + mangle(t.vType(tt))
			t.addHelper(h, "fn "+h+"(x "+t.vType(tt)+") string {\n\tmut y := unsafe { x }\n\treturn y."+m+"()\n}\n")
			return t.methodFinish(h+"("+x+")", verb, f)
		}
		if t.hasMethod(tt, "Error") {
			return t.methodFinish(x+".msg()", verb, f)
		}
		if t.hasMethod(tt, "String") {
			return t.methodFinish(x+".str()", verb, f)
		}
	}
	switch u := tt.Underlying().(type) {
	case *types.Basic:
		switch {
		case u.Info()&types.IsString != 0:
			ex := x
			if _, named := tt.(*types.Named); named {
				if strings.HasSuffix(x, ")") {
					// V cannot cast a call result by address, and '${x}'
					// calls a pointer-receiver str() on an rvalue
					t.imports["go2v"] = true
					ex = "go2v.str_cast(" + x + ")"
				} else {
					ex = "string(" + x + ")"
				}
			}
			switch verb {
			case 'v', 's':
				return t.fmtFinish(ex, true, f)
			case 'q':
				return t.fmtQuote(ex, f)
			case 'x', 'X':
				h := ex + ".bytes().hex()"
				if verb == 'X' {
					h += ".to_upper()"
				}
				return t.fmtFinish(h, false, f)
			}
			return t.fmtBad(x, tt, verb, plus, f)
		case u.Info()&types.IsBoolean != 0:
			return t.fmtFinish(x+".str()", false, f)
		case u.Info()&types.IsFloat != 0:
			t.ensureFloatHelper()
			if verb == 'x' || verb == 'X' {
				// hexadecimal float: exact mantissa, renormalized subnormals;
				// with precision: fixed digit count, half-even rounding —
				// both from the shared go2v module (strconv fmtX port)
				t.ensureHexfloatHelper()
				upper := strconv.FormatBool(verb == 'X')
				if f.prec != "" {
					n := strings.TrimPrefix(f.prec, ".")
					if u.Kind() == types.Float32 {
						return t.fmtFinish("go2v.fmt_hexfloat32("+x+", "+n+", "+upper+")", false, f)
					}
					return t.fmtFinish("go2v.fmt_hexfloat64("+x+", "+n+", "+upper+")", false, f)
				}
				if u.Kind() == types.Float32 {
					return t.fmtFinish("go2v.fmt_hexfloat32("+x+", -1, "+upper+")", false, f)
				}
				return t.fmtFinish("go2v.fmt_hexfloat64("+x+", -1, "+upper+")", false, f)
			}
			if verb == 'b' {
				// decimal mantissa times a power of two
				t.ensureHexfloatHelper()
				if u.Kind() == types.Float32 {
					return t.fmtFinish("go2v.fmt_bfloat32("+x+")", false, f)
				}
				return t.fmtFinish("go2v.fmt_bfloat64("+x+")", false, f)
			}
			if (verb == 'v' || verb == 'g' || verb == 'G') && f.prec != "" {
				// %.Nv behaves like %.Ng: prec significant digits,
				// half-even rounding on the exact value
				t.ensurePrecHelper()
				n := strings.TrimPrefix(f.prec, ".")
				if u.Kind() == types.Float32 {
					return t.fmtFinish("go2v.fmt_g_prec32("+x+", "+n+")", false, f)
				}
				return t.fmtFinish("go2v.fmt_g_prec64("+x+", "+n+")", false, f)
			}
			switch verb {
			case 'f', 'F':
				prec := f.prec
				if prec == "" {
					prec = ".6"
				}
				return "'${f64(" + x + "):" + f.specWithoutPrec() + prec + "f}'"
			case 'e', 'E':
				prec := f.prec
				if prec == "" {
					prec = ".6"
				}
				return "'${f64(" + x + "):" + f.specWithoutPrec() + prec + string(verb) + "}'"
			case 'g', 'G':
				if u.Kind() == types.Float32 {
					return t.fmtFinish("go2v_fmt_f32("+x+")", false, f)
				}
				return t.fmtFinish("go2v_fmt_f64(f64("+x+"))", false, f)
			}
			if u.Kind() == types.Float32 {
				return t.fmtFinish("go2v_fmt_f32("+x+")", false, f)
			}
			return t.fmtFinish("go2v_fmt_f64(f64("+x+"))", false, f)
		case u.Info()&types.IsInteger != 0:
			if f.prec != "" && f.width == "" && verb != 'c' && verb != 'q' && verb != 'U' {
				// %.Nd: at least N digits, which V spells as zero-padding
				// (separate statements: V mis-compiles a parallel assignment
				// whose right side calls a method on an assigned field)
				f.width = strings.TrimPrefix(f.prec, ".")
				f.prec, f.zero = "", true
				if f.width == "" || f.width == "0" {
					f.width, f.zero = "", false
				}
			}
			// i64-cast when V cannot format the type directly
			vt := t.vType(tt)
			vx := x
			if _, named := tt.(*types.Named); named || vt == "u8" {
				vx = "i64(" + x + ")"
			}
			if vt == "rune" {
				vx = "i32(" + x + ")" // V rune is u32, Go rune is i32
			}
			switch verb {
			case 'c':
				return t.fmtFinish("rune("+x+").str()", false, f)
			case 'q':
				t.ensureQuoteHelper()
				return t.fmtFinish("go2v_quote_rune(rune("+x+"))", false, f)
			case 'x', 'X', 'o', 'b':
				r := "'${" + vx + ":" + f.intSpec() + string(verb) + "}'"
				if f.hash && verb != 'b' {
					t.addHelper("hashp", "fn go2v_hashp(s string, p string) string {\n\tif s.starts_with('-') {\n\t\treturn '-' + p + s[1..]\n\t}\n\treturn p + s\n}\n")
					pfx := "0x"
					if verb == 'X' {
						pfx = "0X"
					} else if verb == 'o' {
						pfx = "0"
					}
					r = "go2v_hashp(" + r + ", '" + pfx + "')"
				}
				return r
			case 'U':
				return t.fmtFinish("'U+' + '${i64("+x+"):04X}'", false, f)
			case 'd':
				if f.plain() {
					return vx + ".str()"
				}
				return "'${" + vx + ":" + f.intSpec() + "}'"
			}
			// 'v' (the + flag never signs %v, even for integers)
			// precision on integers means minimum digits, zero-padded
			dig := ""
			if f.prec != "" {
				t.addHelper("digpad", "fn go2v_digpad(s string, n int) string {\n\tif s.len >= n {\n\t\treturn s\n\t}\n\treturn '0'.repeat(n - s.len) + s\n}\n")
				dig = "go2v_digpad(" + "$STR" + ", " + strings.TrimPrefix(f.prec, ".") + ")"
			}
			if vt == "rune" || vt == "u8" {
				s := "int(i32(" + x + ")).str()"
				if dig != "" {
					s = strings.Replace(dig, "$STR", s, 1)
				}
				return t.fmtFinish(s, false, f)
			}
			if _, named := tt.(*types.Named); named {
				s := t.vType(u) + "(" + x + ").str()"
				if dig != "" {
					s = strings.Replace(dig, "$STR", s, 1)
				}
				return t.fmtFinish(s, false, f)
			}
			s := x + ".str()"
			if dig != "" {
				s = strings.Replace(dig, "$STR", s, 1)
			}
			return t.fmtFinish(s, false, f)
		}
	case *types.Pointer:
		if _, isStruct := u.Elem().Underlying().(*types.Struct); isStruct {
			if verb == 'v' || verb == 's' || verb == 'q' || verb == 'x' || verb == 'X' {
				if t.hasMethod(u.Elem(), "String") || t.hasMethod(u.Elem(), "Error") {
					if verb == 'v' || verb == 's' {
						return x + ".str()"
					}
					base := x + ".str()"
					if verb == 'q' {
						return t.fmtQuote(base, f)
					}
					h := base + ".bytes().hex()"
					if verb == 'X' {
						h += ".to_upper()"
					}
					return t.fmtFinish(h, false, f)
				}
			}
			return "'&' + " + t.fmtOf("(*"+x+")", u.Elem(), verb, plus, f)
		}
		return "'0x' + u64(unsafe { voidptr(" + stripUnsafe(x) + ") }).hex()"
	case *types.Slice, *types.Array:
		var elem types.Type
		if s, ok := u.(*types.Slice); ok {
			elem = s.Elem()
		} else {
			elem = u.(*types.Array).Elem()
		}
		if b, ok := elem.Underlying().(*types.Basic); ok && b.Kind() == types.Byte {
			switch verb {
			case 's':
				return t.fmtFinish(x+".bytestr()", true, f)
			case 'q':
				return t.fmtQuote(x+".bytestr()", f)
			case 'x', 'X':
				if f.space {
					return t.fmtFinish(t.hexspace(x+".bytestr()", false), false, f)
				}
				h := x + ".hex()"
				if verb == 'X' {
					h += ".to_upper()"
				}
				return t.fmtFinish(h, false, f)
			}
		}
		name := t.fmtHelperName(tt, verb, plus, f)
		if _, done := t.helpers[name]; !done {
			t.addHelper(name, "")
			arg := t.vType(tt)
			sig := "(a " + arg + ")"
			if _, anon := types.Unalias(elem).(*types.Struct); anon {
				// foreign anonymous struct elements are another module's Anon type
				sig = "[A](a A)"
			}
			body := fmt.Sprintf("fn %s%s string {\n\tmut parts := []string{}\n\tfor x in a {\n\t\tparts << %s\n\t}\n\treturn '[' + parts.join(' ') + ']'\n}\n", name, sig, t.fmtOf("x", elem, verb, plus, f))
			t.helpers[name] = body
		}
		return name + "(" + x + ")"
	case *types.Map:
		name := t.fmtHelperName(tt, verb, plus, f)
		if pm, ok := t.isPMap(tt); ok {
			if _, done := t.helpers[name]; !done {
				t.addHelper(name, "")
				// unsorted: identity keys have no stable order. Generic over
				// the map: each package synthesizes its own PMap struct, and
				// a foreign struct field holds the foreign one.
				t.helpers[name] = fmt.Sprintf("fn %s[M](m M) string {\n\tmut parts := []string{}\n\tfor pk, v in m.rvals() {\n\t\tk := m.keys[pk] or { continue }\n\t\tparts << %s + ':' + %s\n\t}\n\treturn 'map[' + parts.join(' ') + ']'\n}\n", name, t.fmtOf("k", pm.Key(), verb, plus, f), t.fmtOf("v", pm.Elem(), verb, plus, f))
			}
			return name + "(" + x + ")"
		}
		if _, done := t.helpers[name]; !done {
			t.addHelper(name, "")
			arg := t.vType(tt)
			body := fmt.Sprintf("fn %s(m %s) string {\n\tmut keys := m.keys()\n\tkeys.sort(a < b)\n\tmut parts := []string{}\n\tfor k in keys {\n\t\tparts << %s + ':' + %s\n\t}\n\treturn 'map[' + parts.join(' ') + ']'\n}\n", name, arg, t.fmtOf("k", u.Key(), verb, plus, f), t.fmtOf("m[k]", u.Elem(), verb, plus, f))
			t.helpers[name] = body
		}
		return name + "(" + x + ")"
	case *types.Struct:
		if named, ok := tt.(*types.Named); ok && named.Obj().Pkg() != nil && (!t.isTranslated(named.Obj().Pkg().Path()) || (named.Obj().Pkg() != t.pkg && !named.Obj().Exported())) {
			t.warn(nil, "formatting %s (internals of a non-translated package) approximated", tt)
			return "'{}'"
		}
		if foreignFields(tt, u) {
			return "'{}'"
		}
		name := t.fmtHelperName(tt, verb, plus, f)
		if _, done := t.helpers[name]; !done {
			t.addHelper(name, "")
			var parts []string
			for i := 0; i < u.NumFields(); i++ {
				fld := u.Field(i)
				var p string
				if _, isPtr := fld.Type().Underlying().(*types.Pointer); isPtr && !t.hasMethod(fld.Type(), "String") && !t.hasMethod(fld.Type(), "Error") {
					// Go prints nested pointers as addresses
					if fld.Embedded() {
						p = "'0x' + u64(unsafe { voidptr(&s." + t.objName(fld) + ") }).hex()"
					} else {
						p = "'0x' + u64(unsafe { voidptr(s." + t.objName(fld) + ") }).hex()"
					}
				} else {
					// Go's + flag adds field names, never signs: propagate it
					// only into (pointers to) struct fields
					fp := false
					fu := fld.Type().Underlying()
					if _, ok := fu.(*types.Struct); ok {
						fp = plus
					} else if pt, ok := fu.(*types.Pointer); ok {
						if _, ok := pt.Elem().Underlying().(*types.Struct); ok {
							fp = plus
						}
					}
					p = t.fmtOf("s."+t.objName(fld), fld.Type(), verb, fp, f)
				}
				if plus {
					p = vQuote(fld.Name()+":") + " + " + p
				}
				parts = append(parts, p)
			}
			joined := "''"
			if len(parts) > 0 {
				// an array join keeps V's expression depth small for wide structs
				joined = "[" + strings.Join(parts, ", ") + "].join(' ')"
			}
			body := fmt.Sprintf("fn %s(s_ %s) string {\n\tmut s := unsafe { s_ }\n\treturn '{' + %s + '}'\n}\n", name, t.vType(tt), joined)
			if _, named := types.Unalias(tt).(*types.Named); !named {
				// anonymous structs: each module hoists its own Anon struct,
				// so a foreign struct's field holds a different V type
				body = fmt.Sprintf("fn %s[S](s_ S) string {\n\tmut s := unsafe { s_ }\n\treturn '{' + %s + '}'\n}\n", name, joined)
			}
			t.helpers[name] = body
		}
		return name + "(" + x + ")"
	case *types.Interface:
		switch verb {
		case 'T':
			return t.fmtFinish(t.dynTypeName(x, tt), false, f)
		case 'p':
			t.imports["go2v"] = true
			if name := t.pptrHelper(tt); name != "" {
				return t.fmtFinish("'0x' + u64("+name+"("+x+")).hex()", false, f)
			}
			return t.fmtFinish("'0x' + u64(go2v.ikey("+x+")).hex()", false, f)
		}
		return t.fmtIface(x, tt, verb, plus, f)
	}
	return t.fmtFinish(x+".str()", false, f)
}

// methodFinish wraps a String()/Error() result per verb: v/s as-is, q quoted,
// x/X hex — matching Go, which invokes String()/Error() for those verbs.
func (t *pkgT) methodFinish(call string, verb rune, f fmtFlags) string {
	if verb == 'q' {
		return t.fmtQuote(call, f)
	}
	if verb == 'x' || verb == 'X' {
		h := call + ".bytes().hex()"
		if verb == 'X' {
			h += ".to_upper()"
		}
		return t.fmtFinish(h, false, f)
	}
	return t.fmtFinish(call, true, f)
}

// specWithoutPrec is f.spec() minus any precision (for float verbs where the
// precision is appended separately).
func (f fmtFlags) specWithoutPrec() string {
	g := f
	g.prec = ""
	return g.spec()
}

func (t *pkgT) fmtHelperName(tt types.Type, verb rune, plus bool, f fmtFlags) string {
	// V forbids uppercase letters in function names, so uppercase verbs get
	// a decimal code suffix to stay unique against their lowercase twin.
	suffix := string(verb)
	if verb >= 'A' && verb <= 'Z' {
		suffix = string(verb-'A'+'a') + strconv.Itoa(int(verb))
	}
	if plus {
		suffix += "p"
	}
	if k := f.key(); k != "" {
		suffix += "_" + k
	}
	return "go2v_fmt_" + mangle(strings.ReplaceAll(t.vType(tt), ".", "0")) + "_" + suffix
}

// anyBasicKinds lists the basic Go types an empty interface can hold.
// Kinds whose V representation collides with an earlier entry are dropped
// (V cannot tell them apart inside an interface): Go uint maps to V u64 like
// uint64, so only uint64 keeps an arm and a Go uint in an any prints as
// "uint64". Named types whose underlying is basic/slice/map/array are V
// aliases of their underlying type as well, so they are deliberately NOT
// enumerated: one of the two would always capture the other's values.
var anyBasicKinds = []types.BasicKind{
	types.Int, types.Int8, types.Int16, types.Int32, types.Int64,
	types.Uint8, types.Uint16, types.Uint32, types.Uint64,
	types.Float32, types.Float64,
	types.Bool, types.String,
}

// anyBasics returns the basic arms for an empty interface: all kinds whose V
// type is distinct.
func (t *pkgT) anyBasics() []types.Type {
	var out []types.Type
	seen := map[string]bool{}
	for _, k := range anyBasicKinds {
		vt := t.vType(types.Typ[k])
		if seen[vt] {
			continue
		}
		seen[vt] = true
		out = append(out, types.Typ[k])
	}
	return out
}

// anyNamedOk reports whether a named type can get its own arm when enumerating
// an empty interface's contents. V aliases (`type ID = i64`) keep their own
// type_idx inside an interface (only V's `is` conflates them with the base),
// and go2v tests dynamic types by type_idx, so basic-kinded named types
// qualify. Slice/map/array aliases still share helpers badly.
func anyNamedOk(named *types.Named) bool {
	switch named.Underlying().(type) {
	case *types.Struct, *types.Basic:
		return true
	}
	return false
}

// anyNamedArmOk: anyNamedOk, minus pointers to named basics (V cannot
// format &alias-of-builtin as a pointer).
func anyNamedArmOk(named *types.Named, ptr bool) bool {
	if _, isBasic := named.Underlying().(*types.Basic); isBasic && ptr {
		return false
	}
	return anyNamedOk(named)
}

// mentionsArray reports whether tt is or contains a fixed array type: V's
// parser cannot pass slice-of-array types as generic arguments
// (unbox2[Any, []][2]string] reads as two index expressions).
func mentionsArray(tt types.Type) bool {
	switch x := tt.(type) {
	case *types.Array:
		return true
	case *types.Slice:
		return mentionsArray(x.Elem())
	case *types.Map:
		return mentionsArray(x.Key()) || mentionsArray(x.Elem())
	case *types.Pointer:
		return mentionsArray(x.Elem())
	case *types.Struct:
		for i := 0; i < x.NumFields(); i++ {
			if mentionsArray(x.Field(i).Type()) {
				return true
			}
		}
	}
	return false
}

// mentionsAnon reports whether rendering vType(tt) would hoist an anonymous
// struct/interface type. Hoisted Anon types are private to their module and
// V cannot pass them as generic arguments to go2v.unbox2 (which is
// monomorphized inside module go2v), so such types get no any-arm.
func mentionsAnon(tt types.Type) bool {
	switch x := tt.(type) {
	case *types.Struct, *types.Interface:
		return true
	case *types.Pointer:
		return mentionsAnon(x.Elem())
	case *types.Slice:
		return mentionsAnon(x.Elem())
	case *types.Array:
		return mentionsAnon(x.Elem())
	case *types.Map:
		return mentionsAnon(x.Key()) || mentionsAnon(x.Elem())
	}
	return false
}

// anyArmUnsafe reports whether tt mentions an unexported named type.
// Unexported types become private V structs (even in their own module), and
// go2v.unbox2 is monomorphized inside module go2v, which cannot name them —
// so such types must not appear as unbox2 generic arguments.
func anyArmUnsafe(tt types.Type) bool {
	switch x := tt.(type) {
	case *types.Named:
		return !x.Obj().Exported()
	case *types.Pointer:
		return anyArmUnsafe(x.Elem())
	case *types.Slice:
		return anyArmUnsafe(x.Elem())
	case *types.Array:
		return anyArmUnsafe(x.Elem())
	case *types.Map:
		return anyArmUnsafe(x.Key()) || anyArmUnsafe(x.Elem())
	}
	return false
}

// anyCompositeTypes lists composite slice/map types used anywhere in the
// package and assignable to iface, so %v/%T of an any holding them can be
// rendered. Arrays are excluded (V generics cannot take fixed array types),
// anonymous structs and types mentioning them as well (unbox2 monomorphizes
// in module go2v and cannot name private Anon hoists), and everything
// touching unexported named types (private V structs, same problem). Named
// struct types come from implementerTypes instead. Results are sorted for
// determinism.
func (t *pkgT) anyCompositeTypes(iface *types.Interface) []types.Type {
	if !iface.Empty() {
		return nil
	}
	var out []types.Type
	seen := map[string]bool{}
	for e, tv := range t.info.Types {
		tt := tv.Type
		if tt == nil || t.inSkippedSpec(e) {
			continue
		}
		switch tt.Underlying().(type) {
		case *types.Slice, *types.Map:
		default:
			continue
		}
		// Pointer/interface-keyed maps become private synthesized PMap
		// structs, which unbox2 monomorphization cannot name either.
		if _, pm := t.isPMap(tt); pm {
			continue
		}
		if mentionsAnon(tt) || mentionsArray(tt) || anyArmUnsafe(tt) || hasTypeParam(tt) || t.prog.mentionsPruned(tt) {
			continue
		}
		if !types.AssignableTo(tt, iface) || !t.visibleType(tt) {
			continue
		}
		key := types.TypeString(tt, nil)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, tt)
	}
	sort.Slice(out, func(i, j int) bool {
		return types.TypeString(out[i], nil) < types.TypeString(out[j], nil)
	})
	const maxArms = 64
	if len(out) > maxArms {
		t.warn(nil, "too many distinct composite types stored in any; formatting limited to the first %d", maxArms)
		out = out[:maxArms]
	}
	return out
}

// visibleType reports whether all types mentioned by tt can be named in the
// generated V code: universe types, the current package, and named types of
// translated packages the current package can see.
func (t *pkgT) visibleType(tt types.Type) bool {
	switch x := tt.(type) {
	case *types.Basic:
		return true
	case *types.Named:
		p := x.Obj().Pkg()
		if p == nil {
			return true
		}
		if p == t.pkg {
			return true
		}
		return t.visiblePkgs()[p] && t.isTranslated(p.Path())
	case *types.Pointer:
		return t.visibleType(x.Elem())
	case *types.Slice:
		return t.visibleType(x.Elem())
	case *types.Array:
		return t.visibleType(x.Elem())
	case *types.Map:
		return t.visibleType(x.Key()) && t.visibleType(x.Elem())
	case *types.Struct:
		for i := 0; i < x.NumFields(); i++ {
			if !t.visibleType(x.Field(i).Type()) {
				return false
			}
		}
		return true
	}
	return false
}

// hashStringExpr renders a string-typed expression as a plain V string
// (named string types are cast), for %q/#q handling.
func (t *pkgT) hashStringExpr(x string, tt types.Type) string {
	if sl, ok := tt.Underlying().(*types.Slice); ok {
		if b, ok := sl.Elem().Underlying().(*types.Basic); ok && b.Kind() == types.Byte {
			return "(" + x + ").bytestr()" // %#q of []byte
		}
	}
	if _, named := tt.(*types.Named); named {
		if strings.HasSuffix(x, ")") {
			t.imports["go2v"] = true
			return "go2v.str_cast(" + x + ")" // V cannot cast a call result by address
		}
		return "string(" + x + ")"
	}
	return x
}

// hexspace renders per-byte hex with single spaces (Go's "% x"/"% X" on
// strings and byte slices; lowercase even for %X, matching fmt's quirk).
func (t *pkgT) hexspace(expr string, upper bool) string {
	t.addHelper("hexspace", "fn go2v_hexspace(s string, upper bool) string {\n\tmut parts := []string{}\n\tfor b in s.bytes() {\n\t\tmut h := '${b:02x}'\n\t\tif upper {\n\t\t\th = h.to_upper()\n\t\t}\n\t\tparts << h\n\t}\n\treturn parts.join(' ')\n}\n")
	return "go2v_hexspace(" + expr + ", false)"
}

// spaceSign prefixes a space to non-negative signed renderings (Go's space
// flag).
func (t *pkgT) spaceSign(expr string) string {
	t.addHelper("spacesign", "fn go2v_sp(s string) string {\n\tif s.starts_with('-') || s.starts_with('+') || s.starts_with(' ') {\n\t\treturn s\n\t}\n\treturn ' ' + s\n}\n")
	return "go2v_sp(" + expr + ")"
}

// hashPrefix wraps an integer/byte-string rendering with Go's %#x/%#X/%#o
// prefix, placed after any sign.
func (t *pkgT) hashPrefix(expr string, pfx string) string {
	t.addHelper("hashp", "fn go2v_hashp(s string, p string) string {\n\tif s.starts_with('-') {\n\t\treturn '-' + p + s[1..]\n\t}\n\treturn p + s\n}\n")
	return "go2v_hashp(" + expr + ", '" + pfx + "')"
}

// fmtHash renders Go-syntax (%#v) output for concrete types: structs as
// main.Point{X:1, Y:2}, slices/maps/arrays as Go literals with ", "
// separators, []byte elements as 0x-hex, named basic types bare, and no
// String()/Error() invocation.
func (t *pkgT) fmtHash(x string, tt types.Type, f fmtFlags) string {
	switch u := tt.Underlying().(type) {
	case *types.Basic:
		if u.Info()&types.IsString != 0 {
			t.ensureQuoteHelper()
			return t.fmtFinish("go2v_quote("+t.hashStringExpr(x, tt)+")", false, f)
		}
		if u.Info()&types.IsBoolean != 0 {
			return t.fmtFinish(x+".str()", false, f)
		}
		if u.Info()&types.IsFloat != 0 {
			t.ensureFloatHelper()
			if u.Kind() == types.Float32 {
				return t.fmtFinish("go2v_fmt_f32("+x+")", false, f)
			}
			return t.fmtFinish("go2v_fmt_f64(f64("+x+"))", false, f)
		}
		if u.Info()&types.IsInteger != 0 {
			vt := t.vType(tt)
			if vt == "rune" || vt == "u8" {
				return t.fmtFinish("int(i32("+x+")).str()", false, f)
			}
			if _, named := tt.(*types.Named); named {
				return t.fmtFinish(t.vType(u)+"("+x+").str()", false, f)
			}
			return t.fmtFinish(x+".str()", false, f)
		}
	case *types.Interface:
		// dynamic types resolve through the enumerated any-helper with
		// hash-flavored arms
		return t.fmtIface(x, tt, 'v', false, f)
	case *types.Slice:
		elem := u.Elem()
		byteElem := false
		if b, ok := elem.Underlying().(*types.Basic); ok && b.Kind() == types.Byte {
			byteElem = true
		}
		hdr := goTypeName(tt)
		if byteElem {
			if _, named := types.Unalias(tt).(*types.Named); !named {
				// Go's %#v spells plain byte slices as []byte (unlike %T's []uint8)
				hdr = "[]byte"
			}
		}
		name := t.fmtHelperName(tt, 'v', false, f)
		if _, done := t.helpers[name]; !done {
			t.addHelper(name, "")
			var elemExpr string
			if byteElem {
				elemExpr = "'0x' + '${x:02x}'"
			} else {
				elemExpr = t.fmtOf("x", elem, 'v', false, f)
			}
			t.helpers[name] = fmt.Sprintf("fn %s(a %s) string {\n\tmut parts := []string{}\n\tfor x in a {\n\t\tparts << %s\n\t}\n\treturn '%s{' + parts.join(', ') + '}'\n}\n", name, t.vType(tt), elemExpr, hdr)
		}
		return name + "(" + x + ")"
	case *types.Array:
		elem := u.Elem()
		byteElem := false
		if b, ok := elem.Underlying().(*types.Basic); ok && b.Kind() == types.Byte {
			byteElem = true
		}
		name := t.fmtHelperName(tt, 'v', false, f)
		if _, done := t.helpers[name]; !done {
			t.addHelper(name, "")
			var elemExpr string
			if byteElem {
				elemExpr = "'0x' + '${x:02x}'"
			} else {
				elemExpr = t.fmtOf("x", elem, 'v', false, f)
			}
			hdr := goTypeName(tt)
			if byteElem {
				hdr = "[" + strconv.FormatInt(u.Len(), 10) + "]byte"
			}
			t.helpers[name] = fmt.Sprintf("fn %s(a %s) string {\n\tmut parts := []string{}\n\tfor x in a {\n\t\tparts << %s\n\t}\n\treturn '%s{' + parts.join(', ') + '}'\n}\n", name, t.vType(tt), elemExpr, hdr)
		}
		return name + "(" + x + ")"
	case *types.Map:
		if _, pm := t.isPMap(tt); pm {
			// identity-keyed maps keep the plain rendering
			return t.fmtOf(x, tt, 'v', false, fmtFlags{})
		}
		name := t.fmtHelperName(tt, 'v', false, f)
		if _, done := t.helpers[name]; !done {
			t.addHelper(name, "")
			arg := t.vType(tt)
			kExpr := t.fmtOf("k", u.Key(), 'v', false, f)
			vExpr := t.fmtOf("m[k]", u.Elem(), 'v', false, f)
			t.helpers[name] = fmt.Sprintf("fn %s(m %s) string {\n\tmut keys := m.keys()\n\tkeys.sort(a < b)\n\tmut parts := []string{}\n\tfor k in keys {\n\t\tparts << %s + ':' + %s\n\t}\n\treturn '%s{' + parts.join(', ') + '}'\n}\n", name, arg, kExpr, vExpr, goTypeName(tt))
		}
		return name + "(" + x + ")"
	case *types.Struct:
		if named, ok := tt.(*types.Named); ok && named.Obj().Pkg() != nil && (!t.isTranslated(named.Obj().Pkg().Path()) || (named.Obj().Pkg() != t.pkg && !named.Obj().Exported())) {
			return "'{}'"
		}
		if foreignFields(tt, u) {
			return "'{}'"
		}
		name := t.fmtHelperName(tt, 'v', false, f)
		if _, done := t.helpers[name]; !done {
			t.addHelper(name, "")
			var parts []string
			for i := 0; i < u.NumFields(); i++ {
				fld := u.Field(i)
				var p string
				if _, isPtr := fld.Type().Underlying().(*types.Pointer); isPtr && !t.hasMethod(fld.Type(), "String") && !t.hasMethod(fld.Type(), "Error") {
					if fld.Embedded() {
						p = "'0x' + u64(unsafe { voidptr(&s." + t.objName(fld) + ") }).hex()"
					} else {
						p = "'0x' + u64(unsafe { voidptr(s." + t.objName(fld) + ") }).hex()"
					}
				} else {
					p = t.fmtOf("s."+t.objName(fld), fld.Type(), 'v', false, f)
				}
				parts = append(parts, vQuote(fld.Name()+":")+" + "+p)
			}
			joined := "''"
			if len(parts) > 0 {
				joined = "[" + strings.Join(parts, ", ") + "].join(', ')"
			}
			t.helpers[name] = fmt.Sprintf("fn %s(s_ %s) string {\n\tmut s := unsafe { s_ }\n\treturn '%s{' + %s + '}'\n}\n", name, t.vType(tt), goTypeName(tt), joined)
		}
		return name + "(" + x + ")"
	case *types.Pointer:
		// Go prints (*main.T)(0x…): addresses cannot match, keep plain form
		return t.fmtOf(x, tt, 'v', false, fmtFlags{})
	}
	return t.fmtOf(x, tt, 'v', false, fmtFlags{})
}

// fmtIface formats an interface value by testing for known implementers.
func (t *pkgT) fmtIface(x string, tt types.Type, verb rune, plus bool, f fmtFlags) string {
	iface := tt.Underlying().(*types.Interface)
	name := t.fmtHelperName(tt, verb, plus, f)
	if _, done := t.helpers[name]; done {
		return name + "(" + x + ")"
	}
	t.addHelper(name, "")
	var ifs []string
	ts, ptr := t.implementerTypes(iface)
	if iface.Empty() && verb == 'v' && !plus && f.key() == "" {
		// named types format through the program-wide table their owning
		// modules fill (fmtTabInits), not through per-package arms
		ifs = append(ifs, "\tif s := go2v.fmt_any_tab(v) {\n\t\treturn s\n\t}\n")
		ts = nil
	}
	for i, nt := range ts {
		var ct types.Type = nt
		if ptr[i] {
			ct = types.NewPointer(nt)
		}
		if iface.Empty() && !anyNamedArmOk(nt, ptr[i]) {
			continue // V aliases cannot be told apart from their underlying type
		}
		ifs = append(ifs, fmt.Sprintf("\tif %s {\n\t\treturn %s\n\t}\n", t.ifaceTest("v", tt, ct), t.fmtOf(t.ifaceExtract("v", tt, ct), ct, verb, plus, f)))
	}
	if iface.Empty() {
		// V builtin error values (error('...'), boxed custom errors)
		errT := types.Universe.Lookup("error").Type()
		ifs = append(ifs, fmt.Sprintf("\tif go2v.is_error(v) {\n\t\treturn %s\n\t}\n", t.fmtOf("go2v.to_error(v)", errT, verb, plus, f)))
		for _, b := range t.anyBasics() {
			ifs = append(ifs, fmt.Sprintf("\tif %s {\n\t\treturn %s\n\t}\n", t.ifaceTest("v", tt, b), t.fmtOf(t.ifaceExtract("v", tt, b), b, verb, plus, f)))
		}
		for _, ct := range t.anyCompositeTypes(iface) {
			ifs = append(ifs, fmt.Sprintf("\tif %s {\n\t\treturn %s\n\t}\n", t.ifaceTest("v", tt, ct), t.fmtOf(t.ifaceExtract("v", tt, ct), ct, verb, plus, f)))
		}
	}
	nilCheck := ""
	if n := t.nilIface(tt); n != "" {
		niled := "'<nil>'"
		if verb != 'v' && verb != 'T' {
			niled = "'%!" + string(verb) + "(<nil>)'"
		}
		nilCheck = "\tif v is " + n + " {\n\t\treturn " + niled + "\n\t}\n"
	}
	fallback := "'?'"
	if t.vType(tt) == "go2v.Any" && (verb == 'v' || verb == 's') {
		// []any / map[string]any (JSON-shaped values) format at run time
		fallback = fmt.Sprintf("go2v.fmt_any_fallback(v, `%c`, %v)", verb, plus)
	}
	t.helpers[name] = fmt.Sprintf("fn %s(v %s) string {\n%s%s\treturn %s\n}\n", name, t.vType(tt), nilCheck, strings.Join(ifs, ""), fallback)
	return name + "(" + x + ")"
}

func (t *pkgT) hasMethod(tt types.Type, name string) bool {
	ms := types.NewMethodSet(tt)
	for i := 0; i < ms.Len(); i++ {
		if ms.At(i).Obj().Name() == name {
			sig := ms.At(i).Obj().Type().(*types.Signature)
			// only Error() string / String() string make fmt call them
			return sig.Params().Len() == 0 && sig.Results().Len() == 1 && types.Identical(sig.Results().At(0).Type(), types.Typ[types.String])
		}
	}
	return false
}

// ensurePrecHelper adds Go's exact decimal rounding for floats:
// %.Nv/%.Ng (precision = significant digits, half-even ties, trailing
// zeros stripped, %e/%f style switch at the same thresholds as strconv)
// and exact %f with fixed decimals. The value m*2^e2 is expanded into a
// little-endian decimal digit array by multiplying with 2 or 5 per binary
// exponent step, which is exact by construction.
// ensurePrecHelper marks the go2v import: %.Nf/%.Ne/%.Ng precision
// rendering delegates to the shared exact-decimal engine in the go2v
// module (fmt_g_prec64/fmt_f_prec64/fmt_e_prec64 and f32 variants).
func (t *pkgT) ensurePrecHelper() {
	t.imports["go2v"] = true
}

// ensureHexfloatHelper adds Go's %x/%X hexadecimal float rendering:
// normalized 0x1.<frac>p<exp> with the exact mantissa (trailing zero
// nibbles stripped), subnormals renormalized like Go.
// ensureHexfloatHelper marks the go2v import: %x/%X/%b on floats render
// through the shared strconv-fmtX port in the go2v module
// (fmt_hexfloat64/fmt_hexfloat32/fmt_bfloat64/fmt_bfloat32).
func (t *pkgT) ensureHexfloatHelper() {
	t.imports["go2v"] = true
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
	if !ok && strings.ContainsAny(constant.StringVal(tv.Value), "*[") {
		return t.dynSprintf(c, fmtArg, args) // run-time widths and arg indexes
	}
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
	f := flagsOf(p)
	plus := strings.Contains(p.flags, "+")
	tt := t.typeOf(a)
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
	// Interface operands (any, error is handled elsewhere) go through the
	// per-interface helper for every verb: the dynamic type decides there.
	if tt != nil && types.IsInterface(tt) && !isErrorType(tt) && p.verb != 'p' {
		return t.fmtOf(x, tt, p.verb, plus, f)
	}
	switch p.verb {
	case 'v':
		return t.fmtOf(x, tt, 'v', plus, f)
	case 's':
		return t.fmtOf(x, tt, 's', false, f)
	case 'd':
		if basic != nil && basic.Info()&types.IsInteger != 0 {
			vx := x
			if _, named := tt.(*types.Named); named || t.vType(tt) == "u8" {
				vx = "i64(" + x + ")"
			}
			if t.vType(tt) == "rune" {
				vx = "i32(" + x + ")" // V rune is u32, Go rune is i32
			}
			if strings.Contains(p.flags, "+") {
				t.addHelper("plus", "fn go2v_plus(n i64) string {\n\treturn if n >= 0 { '+' + n.str() } else { n.str() }\n}\n")
				return t.fmtFinish("go2v_plus(i64(int("+x+")))", false, f)
			}
			if f.space {
				return t.fmtFinish(t.spaceSign(vx+".str()"), false, f)
			}
			if f.plain() {
				return vx + ".str()"
			}
			return "'${" + vx + ":" + f.intSpec() + "}'"
		}
		return t.fmtOf(x, tt, 'd', false, f)
	case 'f', 'F':
		if basic != nil && basic.Info()&types.IsFloat != 0 {
			t.ensurePrecHelper()
			n := strings.TrimPrefix(p.prec, ".")
			if n == "" {
				n = "6"
			}
			if basic.Kind() == types.Float32 {
				return t.fmtFinish("go2v.fmt_f_prec32("+x+", "+n+")", false, f)
			}
			return t.fmtFinish("go2v.fmt_f_prec64("+x+", "+n+")", false, f)
		}
		return t.fmtOf(x, tt, p.verb, plus, f)
	case 'e', 'E':
		if basic != nil && basic.Info()&types.IsFloat != 0 {
			t.ensurePrecHelper()
			n := strings.TrimPrefix(p.prec, ".")
			if n == "" {
				n = "6"
			}
			if basic.Kind() == types.Float32 {
				return t.fmtFinish("go2v.fmt_e_prec32("+x+", "+n+", "+strconv.FormatBool(p.verb == 'E')+")", false, f)
			}
			return t.fmtFinish("go2v.fmt_e_prec64("+x+", "+n+", "+strconv.FormatBool(p.verb == 'E')+")", false, f)
		}
		return t.fmtOf(x, tt, p.verb, plus, f)
	case 'g', 'G':
		if basic != nil && basic.Info()&types.IsFloat != 0 {
			if p.prec != "" {
				t.ensurePrecHelper()
				n := strings.TrimPrefix(p.prec, ".")
				if basic.Kind() == types.Float32 {
					return t.fmtFinish("go2v.fmt_g_prec32("+x+", "+n+")", false, f)
				}
				r := "go2v.fmt_g_prec64(" + x + ", " + n + ")"
				if p.verb == 'G' {
					r += ".replace('e', 'E')"
				}
				return t.fmtFinish(r, false, f)
			}
			t.ensureFloatHelper()
			if basic.Kind() == types.Float32 {
				return t.fmtFinish("go2v_fmt_f32("+x+")", false, f)
			}
			return t.fmtFinish("go2v_fmt_f64(f64("+x+"))", false, f)
		}
		return t.fmtOf(x, tt, p.verb, plus, f)
	case 't':
		if basic != nil && basic.Info()&types.IsBoolean != 0 {
			return t.fmtFinish(x+".str()", false, f)
		}
		return t.fmtOf(x, tt, 't', false, f)
	case 'c':
		if basic != nil && basic.Info()&types.IsInteger != 0 {
			return t.fmtFinish("rune("+x+").str()", false, f)
		}
		return t.fmtOf(x, tt, 'c', false, f)
	case 'q':
		if basic != nil && basic.Info()&types.IsInteger != 0 {
			t.ensureQuoteHelper()
			return t.fmtFinish("go2v_quote_rune(rune("+x+"))", false, f)
		}
		if f.hash {
			// %#q: backquoted when the string can be raw
			t.ensureQuoteHelper()
			ex := t.hashStringExpr(x, tt)
			t.addHelper("bq", "fn go2v_backquote(s string) string {\n\tif s.contains(\"`\") || s.contains(\"\\n\") || s.contains(\"\\r\") {\n\t\treturn go2v_quote(s)\n\t}\n\treturn \"`\" + s + \"`\"\n}\n")
			return t.fmtFinish("go2v_backquote("+ex+")", false, f)
		}
		return t.fmtOf(x, tt, 'q', false, f)
	case 'x', 'X':
		if basic != nil && basic.Info()&types.IsString != 0 {
			if f.space {
				return t.fmtFinish(t.hexspace(x, false), false, f)
			}
			h := x + ".bytes().hex()"
			if p.verb == 'X' {
				h += ".to_upper()"
			}
			if f.hash {
				h = t.hashPrefix(h, "0x")
			}
			return t.fmtFinish(h, false, f)
		}
		if basic != nil && basic.Info()&types.IsInteger != 0 {
			vx := x
			if _, named := tt.(*types.Named); named || t.vType(tt) == "rune" || t.vType(tt) == "u8" {
				vx = "i64(" + x + ")"
				if t.vType(tt) == "rune" {
					vx = "i64(i32(" + x + "))" // V rune is u32
				}
			}
			r := "'${" + vx + ":" + f.intSpec() + string(p.verb) + "}'"
			if f.hash {
				pfx := "0x"
				if p.verb == 'X' {
					pfx = "0X"
				}
				r = t.hashPrefix(r, pfx)
			}
			if f.space {
				r = t.spaceSign(r)
			}
			return r
		}
		return t.fmtOf(x, tt, p.verb, plus, f)
	case 'o':
		if basic != nil && basic.Info()&types.IsInteger != 0 {
			vx := x
			if _, named := tt.(*types.Named); named || t.vType(tt) == "rune" || t.vType(tt) == "u8" {
				vx = "i64(" + x + ")"
				if t.vType(tt) == "rune" {
					vx = "i64(i32(" + x + "))" // V rune is u32
				}
			}
			if f.plain() {
				r := "'${" + x + ":o}'"
				if f.hash {
					r = t.hashPrefix(r, "0")
				}
				return r
			}
			r := "'${" + vx + ":" + f.intSpec() + "o}'"
			if f.hash {
				r = t.hashPrefix(r, "0")
			}
			return r
		}
		return t.fmtOf(x, tt, 'o', false, f)
	case 'b':
		if basic != nil && basic.Info()&types.IsInteger != 0 {
			vx := x
			if _, named := tt.(*types.Named); named || t.vType(tt) == "rune" || t.vType(tt) == "u8" {
				vx = "i64(" + x + ")"
				if t.vType(tt) == "rune" {
					vx = "i64(i32(" + x + "))" // V rune is u32
				}
			}
			if f.plain() {
				return "'${" + x + ":b}'"
			}
			return "'${" + vx + ":" + f.intSpec() + "b}'"
		}
		return t.fmtOf(x, tt, 'b', false, f)
	case 'U':
		if basic != nil && basic.Info()&types.IsInteger != 0 {
			if strings.Contains(p.flags, "#") {
				// Go %#U: U+XXXX 'c' (quote the printable form of the rune)
				t.ensureQuoteHelper()
				return t.fmtFinish("'U+' + '${i64(int("+x+")):04X}' + ' ' + go2v_quote_rune(rune(int("+x+")))", false, f)
			}
			return t.fmtFinish("'U+' + '${i64(int("+x+")):04X}'", false, f)
		}
		return t.fmtOf(x, tt, 'U', false, f)
	case 'T':
		if types.IsInterface(tt) && !isErrorType(tt) {
			return t.fmtFinish(t.dynTypeName(x, tt), false, f)
		}
		return t.fmtFinish(vQuote(goTypeName(tt)), false, f)
	case 'p':
		if types.IsInterface(tt) {
			// pointer identity of the boxed value (addresses are not
			// reproducible across runtimes; only nil is goldenable)
			t.imports["go2v"] = true
			// the address source is wrapper-aware (a wrapped pointer
			// unwraps to the original); width applies to the whole result
			if name := t.pptrHelper(tt); name != "" {
				return t.fmtFinish("'0x' + u64("+name+"("+x+")).hex()", false, f)
			}
			return t.fmtFinish("'0x' + u64(go2v.ikey("+x+")).hex()", false, f)
		}
		if tt != nil {
			if _, isPtr := tt.Underlying().(*types.Pointer); isPtr {
				// nil prints 0x0 exactly like Go; live addresses differ
				return t.fmtFinish("'0x' + u64(unsafe { voidptr("+stripUnsafe(x)+") }).hex()", false, f)
			}
			switch tt.Underlying().(type) {
			case *types.Slice, *types.Map, *types.Signature:
				// Go prints &s[0]-style addresses: not goldenable, keep an
				// address-shaped value
				t.imports["go2v"] = true
				return t.fmtFinish("'0x' + u64(go2v.ikey("+x+")).hex()", false, f)
			}
			// non-pointer operand: Go's %!p(type=value) marker
			return t.fmtBad(x, tt, 'p', plus, f)
		}
		return t.fmtBad(x, tt, 'p', plus, f)
	case 'w':
		// fmt.Errorf's %w formats its error operand exactly like %v (the
		// wrap chain itself is not represented in the V output).
		if tt != nil && isErrorType(tt) {
			return t.fmtOf(x, tt, 'v', false, f)
		}
		t.warn(a, "unsupported verb %%%c", p.verb)
		return t.fmtOf(x, tt, 'v', false, f)
	}
	t.warn(a, "unsupported verb %%%c", p.verb)
	// keep the original verb: Go renders unknown verbs as %!verb(type=…)
	// markers, recursing into composites element by element
	return t.fmtOf(x, tt, p.verb, false, f)
}

func goTypeString(tt types.Type, pkg *types.Package) string {
	return types.TypeString(tt, func(p *types.Package) string { return p.Name() })
}

// goTypeName renders a type the way Go's %T and %!verb(...) markers spell
// it: byte→uint8, rune→int32, package-qualified named types ("main.Point").
func goTypeName(tt types.Type) string {
	switch x := tt.(type) {
	case *types.Alias:
		return goTypeName(types.Unalias(x))
	case *types.Basic:
		switch x.Kind() {
		case types.Byte:
			return "uint8"
		case types.Rune:
			return "int32"
		}
		return x.String()
	case *types.Pointer:
		return "*" + goTypeName(x.Elem())
	case *types.Slice:
		return "[]" + goTypeName(x.Elem())
	case *types.Array:
		return "[" + strconv.FormatInt(x.Len(), 10) + "]" + goTypeName(x.Elem())
	case *types.Map:
		return "map[" + goTypeName(x.Key()) + "]" + goTypeName(x.Elem())
	case *types.Named:
		p := x.Obj().Pkg()
		if p != nil && p.Name() != "" {
			return p.Name() + "." + x.Obj().Name()
		}
		return x.Obj().Name()
	case *types.Struct:
		var fs []string
		for i := 0; i < x.NumFields(); i++ {
			fs = append(fs, x.Field(i).Name()+" "+goTypeName(x.Field(i).Type()))
		}
		if len(fs) == 0 {
			return "struct {}"
		}
		return "struct { " + strings.Join(fs, "; ") + " }"
	case *types.Interface:
		if x.Empty() {
			return "interface {}"
		}
	}
	return types.TypeString(tt, func(p *types.Package) string { return p.Name() })
}

func (t *pkgT) ensureQuoteHelper() {
	t.addHelper("quote", `fn go2v_quote(s string) string {
	mut b := []u8{}
	b << u8(34)
	mut i := 0
	for i < s.len {
		c0 := s[i]
		if c0 >= 0x80 {
			n := utf8_char_len(c0)
			mut valid_ := n > 1 && i + n <= s.len
			for j := 1; valid_ && j < n; j++ {
				valid_ = s[i + j] & 0xc0 == 0x80
			}
			if !valid_ {
				b << '\\x${c0:02x}'.bytes()
				i++
				continue
			}
			b << s[i..i + n].bytes()
			i += n
			continue
		}
		r := rune(c0)
		i++
		match r {
			`+"`\"`"+` { b << '\\"'.bytes() }
			`+"`\\\\`"+` { b << '\\\\'.bytes() }
			`+"`\\n`"+` { b << '\\n'.bytes() }
			`+"`\\t`"+` { b << '\\t'.bytes() }
			`+"`\\r`"+` { b << '\\r'.bytes() }
			`+"`\\a`"+` { b << '\\a'.bytes() }
			`+"`\\b`"+` { b << '\\b'.bytes() }
			`+"`\\v`"+` { b << '\\v'.bytes() }
			`+"`\\f`"+` { b << '\\f'.bytes() }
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
	go2v_q := go2v_quote(r.str())
	return "'" + go2v_q[1..go2v_q.len - 1] + "'"
}
`)
}

// sprintC is sprint for call c, spreading a trailing `xs...` operand.
func (t *pkgT) sprintC(c *ast.CallExpr, args []ast.Expr, ln bool) string {
	if !c.Ellipsis.IsValid() || len(args) != 1 {
		return t.sprint(args, ln)
	}
	name := "go2v_sprint_spread"
	if ln {
		name += "_ln"
	}
	if _, done := t.helpers[name]; !done {
		t.addHelper(name, "")
		t.imports["go2v"] = true
		anyT := types.Universe.Lookup("any").Type()
		item := t.fmtOf("x", anyT, 'v', false, fmtFlags{})
		sep := "\t\tif i > 0 {\n\t\t\tb.write_string(' ')\n\t\t}\n"
		if !ln {
			// Print adds spaces only between operands that are not strings
			sep = "\t\tis_str := go2v.any_tix(x) == typeof[string]().idx\n" +
				"\t\tif i > 0 && !is_str && !prev_str {\n\t\t\tb.write_string(' ')\n\t\t}\n" +
				"\t\tprev_str = is_str\n"
		}
		t.helpers[name] = "fn " + name + "(xs []go2v.Any) string {\n\tmut b := strings.new_builder(0)\n\tmut prev_str := false\n" +
			"\tfor i, x in xs {\n" + sep + "\t\tb.write_string(" + item + ")\n\t}\n\t_ = prev_str\n\treturn b.str()\n}\n"
	}
	return name + "(" + t.expr(args[0]) + ")"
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
			if iface.Empty() && !anyNamedArmOk(nt, ptr[i]) {
				continue // V aliases cannot be told apart from their underlying type
			}
			b.WriteString("\tif " + t.ifaceTest("v", tt, ct) + " {\n\t\treturn " + vQuote(goTypeName(ct)) + "\n\t}\n")
		}
		if iface.Empty() {
			for _, bt := range t.anyBasics() {
				b.WriteString("\tif " + t.ifaceTest("v", tt, bt) + " {\n\t\treturn " + vQuote(bt.String()) + "\n\t}\n")
			}
			for _, ct := range t.anyCompositeTypes(iface) {
				b.WriteString("\tif " + t.ifaceTest("v", tt, ct) + " {\n\t\treturn " + vQuote(goTypeName(ct)) + "\n\t}\n")
			}
		}
		tail := "\treturn '?'\n"
		if iface.Empty() && t.vType(tt) == "go2v.Any" {
			// e.g. what encoding/json decodes into interface{}
			tail = "\treturn go2v.type_name_fallback(v)\n"
		}
		t.helpers[name] = "fn " + name + "(v " + t.vType(tt) + ") string {\n" + b.String() + tail + "}\n"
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
		vs = append(vs, t.dynArgExpr(a, anyT))
	}
	if len(vs) == 0 {
		return "go2v.sprintf(" + f + ", []go2v.Any{})"
	}
	return "go2v.sprintf(" + f + ", [" + strings.Join(vs, ", ") + "])"
}

// dynArgExpr renders one argument of a run-time format call. Basic values
// pass through go2v.Any (fmt_arg knows them); composites, Stringer/error
// values and non-empty interfaces are wrapped in a generated DynFormatter so
// go2v.sprintf resolves every verb exactly like the static helpers do.
func (t *pkgT) dynArgExpr(a ast.Expr, anyT types.Type) string {
	at := t.typeOf(a)
	if at == nil {
		return t.valueExpr(a, anyT, false)
	}
	if isErrorType(at) {
		return t.dynWrapper(at, t.expr(a))
	}
	if types.IsInterface(at) {
		if isEmptyIface(at) {
			return t.valueExpr(a, anyT, false) // resolved by fmt_arg at run time
		}
		return t.dynWrapper(at, t.expr(a))
	}
	if b, ok := at.Underlying().(*types.Basic); ok && !t.hasMethod(at, "String") && !t.hasMethod(at, "Error") {
		_ = b
		if _, named := at.(*types.Named); !named {
			// unnamed basics box cleanly and fmt_arg knows them
			return t.valueExpr(a, anyT, false)
		}
		// named basic: V aliases box under the underlying type's identity,
		// which fmt_arg cannot see — wrap so every verb resolves
		return t.dynWrapper(at, t.expr(a))
	}
	switch at.Underlying().(type) {
	case *types.Slice, *types.Map, *types.Struct, *types.Pointer:
		return t.dynWrapper(at, t.expr(a))
	}
	if t.hasMethod(at, "String") || t.hasMethod(at, "Error") {
		return t.dynWrapper(at, t.expr(a))
	}
	return t.valueExpr(a, anyT, false)
}

// dynWrapper generates (once per type) a wrapper struct implementing
// go2v.DynFormatter plus a verb-dispatcher that reuses the static per-type
// helpers, and returns the boxed wrapper expression.
func (t *pkgT) dynWrapper(ct types.Type, val string) string {
	t.imports["go2v"] = true
	id := mangle(t.vType(ct))
	w := "Go2vDynFmt_" + id
	d := "go2v_dyn_" + id
	tn := "?"
	if !isErrorType(ct) {
		tn = goTypeName(ct)
	}
	// leaf-string types (error / Stringer / Errorer) render to a single
	// string, so precision truncates the whole result like Go; composites
	// would need per-element truncation and ignore prec here.
	// float-underlying named types resolve precision at run time (%.Ng etc)
	fl, isFloatCt := ct.Underlying().(*types.Basic)
	isFloatCt = isFloatCt && fl.Info()&types.IsFloat != 0
	body := "return " + d + "(x.v, verb, plus, prec)"
	if isErrorType(ct) || t.hasMethod(ct, "String") || t.hasMethod(ct, "Error") {
		body = "mut s := " + d + "(x.v, verb, plus, prec)\n\tif prec >= 0 {\n\t\ts = go2v.dyn_trunc(s, prec)\n\t}\n\treturn s"
	}
	t.addHelper(w+"_wrap", "struct "+w+" {\n\tv "+t.vType(ct)+"\n}\n\nfn (x "+w+") go2v_dyn_fmt(verb u8, plus bool, prec int) string {\n\t"+body+"\n}\n\nfn (x "+w+") go2v_dyn_type() string {\n\treturn '"+tn+"'\n}\n")
	if _, done := t.helpers[d]; !done {
		t.addHelper(d, "")
		var b strings.Builder
		b.WriteString("fn " + d + "(v " + t.vType(ct) + ", verb u8, plus bool, prec int) string {\n\tmatch verb {\n")
		verbs := []rune{'v', 's', 'q', 'd', 'c', 'o', 'b', 'x', 'X', 't', 'f', 'e', 'E', 'g', 'G', 'U'}
		for _, vr := range verbs {
			body := t.fmtOf("v", ct, vr, false, fmtFlags{})
			if isFloatCt && (vr == 'g' || vr == 'f' || vr == 'e' || vr == 'E' || vr == 'G' || vr == 'x' || vr == 'X') {
				// run-time precision selects the exact renderer
				fnName := "go2v.fmt_g_prec64"
				uc := "false"
				extra := ""
				if vr == 'f' {
					fnName = "go2v.fmt_f_prec64"
				} else if vr == 'e' || vr == 'E' {
					fnName = "go2v.fmt_e_prec64"
					if vr == 'E' {
						uc = "true"
					}
					extra = ", " + uc
				} else if vr == 'x' || vr == 'X' {
					fnName = "go2v.fmt_hexfloat64"
					uc = strconv.FormatBool(vr == 'X')
					extra = ", " + uc
				}
				b.WriteString("\t\t`" + string(vr) + "` { if prec >= 0 { return " + fnName + "(f64(v), prec" + extra + ") } return " + body + " }\n")
				continue
			}
			if vr == 'v' {
				bodyPlus := t.fmtOf("v", ct, 'v', true, fmtFlags{})
				if bodyPlus != body {
					b.WriteString("\t\t`v` {\n\t\t\tif plus {\n\t\t\t\treturn " + bodyPlus + "\n\t\t\t}\n\t\t\treturn " + body + "\n\t\t}\n")
					continue
				}
			}
			b.WriteString("\t\t`" + string(vr) + "` { return " + body + " }\n")
		}
		b.WriteString("\t\telse { return " + t.fmtOf("v", ct, 'v', false, fmtFlags{}) + " }\n")
		b.WriteString("\t}\n}\n")
		t.helpers[d] = b.String()
	}
	return "go2v.Any(" + w + "{v: " + val + "})"
}

// foreignFields reports `type T other.S`: the fields belong to another
// package, whose V field names (renamed against its own methods) T's V
// struct does not share.
func foreignFields(tt types.Type, u *types.Struct) bool {
	named, ok := tt.(*types.Named)
	if !ok || u.NumFields() == 0 || named.Obj().Pkg() == nil {
		return false
	}
	fp := u.Field(0).Pkg()
	return fp != nil && fp != named.Obj().Pkg()
}

// fmtRefEmbedRecv: when tt's fmt method (Error, else String) is promoted
// through at least one embedded field that go2v lowers to a plain V field
// (isRefEmbed), it returns the receiver expression qualified down to the
// embedded field that declares the method, and that field's type.
func (t *pkgT) fmtRefEmbedRecv(x string, tt types.Type) (string, types.Type, bool) {
	name := ""
	if t.hasMethod(tt, "Error") {
		name = "Error"
	} else if t.hasMethod(tt, "String") {
		name = "String"
	} else {
		return "", nil, false
	}
	_, idx, _ := types.LookupFieldOrMethod(tt, true, t.pkg, name)
	if len(idx) < 2 {
		return "", nil, false
	}
	path, refHop := "", false
	cur := tt
	for _, d := range idx[:len(idx)-1] {
		sf, ok := derefType(cur).Underlying().(*types.Struct)
		if !ok || d >= sf.NumFields() || !sf.Field(d).Embedded() {
			return "", nil, false
		}
		emb := sf.Field(d)
		if isRefEmbed(emb.Type()) {
			refHop = true
			path += "." + t.objName(emb)
		} else {
			named, ok := derefType(emb.Type()).(*types.Named)
			if !ok || named.Obj().Pkg() == nil {
				return "", nil, false
			}
			if pk := t.prog.pkgOf(named.Obj().Pkg()); pk == nil || pk.Mode != modeTranslate {
				return "", nil, false
			}
			vt := t.vType(named)
			if i := strings.LastIndex(vt, "."); i >= 0 {
				vt = vt[i+1:]
			}
			path += "." + vt
		}
		cur = emb.Type()
	}
	if !refHop {
		return "", nil, false
	}
	if !isIdentLike(x) {
		x = "(" + x + ")"
	}
	if _, isPtr := cur.(*types.Pointer); !isPtr && !t.hasMethod(cur, name) {
		// pointer-receiver method on an embedded value: Go calls it
		// on the field's address
		return "unsafe { &" + x + path + " }", types.NewPointer(cur), true
	}
	return x + path, cur, true
}

var typeofIdxRe = regexp.MustCompile(`typeof\[[^\]]+\]\(\)\.idx`)

// fmtTabInits registers the %v formatter of every type this package owns
// that the program boxes into an empty interface (see fmtIface): one copy
// per type, instead of one arm per type in every package's dispatcher.
func (t *pkgT) fmtTabInits() []string {
	anyT := types.Universe.Lookup("any").Type()
	iface := anyT.Underlying().(*types.Interface)
	ts, ptr := t.implementerTypes(iface)
	var lines []string
	for i, nt := range ts {
		if nt.Obj().Pkg() != t.pkg || !anyNamedArmOk(nt, ptr[i]) {
			continue
		}
		var ct types.Type = nt
		if ptr[i] {
			ct = types.NewPointer(nt)
		}
		idxs := typeofIdxRe.FindAllString(t.ifaceTest("v", anyT, ct), -1)
		if len(idxs) == 0 {
			continue
		}
		fn := "go2v_fmtr_" + mangle(t.vType(ct))
		body := t.fmtOf(t.ifaceExtract("v", anyT, ct), ct, 'v', false, fmtFlags{})
		t.addHelper(fn, "fn "+fn+"(v go2v.Any) string {\n\treturn "+body+"\n}\n")
		for _, ix := range idxs {
			lines = append(lines, "go2v.fmt_reg("+ix+", "+fn+")")
		}
	}
	return lines
}

var genericCallRe = regexp.MustCompile(`^[A-Za-z_][\w.]*\[[^\]]+\]\(.*\)$`)
