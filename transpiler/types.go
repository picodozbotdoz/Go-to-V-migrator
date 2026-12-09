package transpiler

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/constant"
	"go/types"
	"sort"
	"strconv"
	"strings"
)

// stdTypes maps qualified Go stdlib type names to V types.
var stdTypes = map[string]string{
	"strings.Builder":  "strings.Builder",
	"strings.Replacer": "go2v.GoReplacer",
	"weak.Pointer":     "go_weak.Pointer", // non-generic: V mis-instantiates generic structs cast to interfaces
	"bytes.Buffer":     "strings.Builder",
	"strings.Reader":   "go2v.StrReader",
	// go:embed: valid in packages that declare an embed.FS variable, whose
	// go2v.EmbedFS is in the go2v module (vlib/go2v/embedfs.v).
	// FileInfo and DirEntry are plain structs in the go2v module.
	"embed.FS":                   "go2v.EmbedFS",
	"io/fs.FS":                   "go2v.EmbedFS",
	"io/fs.DirEntry":             "go2v.DirEntry",
	"io/fs.FileInfo":             "go2v.FileInfo",
	"io/fs.File":                 "go2v.FsFile",
	"io/fs.FileMode":             "u32",
	"os.File":                    "go2v.File",
	"os.Root":                    "go2v.Root",
	"log.Logger":                 "go_io.GoLogger",
	"os.Process":                 "go2v.OsProcess",
	"os.Signal":                  "go2v.OsSignal",
	"sort.StringSlice":           "[]string",
	"sort.IntSlice":              "[]int",
	"sort.Float64Slice":          "[]f64",
	"fmt.Stringer":               "go2v.Stringer",
	"fmt.State":                  "go2v.FmtState",
	"io/fs.PathError":            "go2v.PathError",
	"os.LinkError":               "go2v.LinkError",
	"runtime.Error":              "go2v.RuntimeError",
	"runtime/debug.CrashOptions": "go2v.CrashOptions",
	"os/user.User":               "go2v.OsUser",
	"fmt.Formatter":              "go2v.Formatter",
	"fmt.GoStringer":             "go2v.GoStringer",
	"runtime.Func":               "go2v.RuntimeFunc",
	"runtime.Frames":             "go2v.RuntimeFrames",
	"runtime.Frame":              "go2v.RuntimeFrame",
	"runtime.Cleanup":            "go2v.RuntimeCleanup",
	"sort.Interface":             "go2v.SortInterface",
	"runtime/debug.BuildInfo":    "go2v.BuildInfo",
	"runtime/debug.Module":       "go2v.BuildModule",
	"runtime/debug.BuildSetting": "go2v.BuildSetting",
	// same method set as hash.Hash; V cannot convert between the two
	"crypto/internal/fips140.Hash": "go_hash.Hash",
}

func (t *pkgT) vType(tt types.Type) string {
	if t.recSelf != nil && tt == types.Type(t.recSelf) {
		return "voidptr" // see recFnOf
	}
	switch x := tt.(type) {
	case *types.Basic:
		return basicV(x)
	case *types.Alias:
		return t.vType(types.Unalias(x))
	case *types.Named:
		if isErrorType(x) {
			return "IError"
		}
		if pm, ok := t.isPMap(x); ok && x.Obj().Pkg() != nil {
			// V passes an alias of a reference type by address to methods
			// of the referenced struct, so named PMaps use the PMap type
			return t.pmapType(pm)
		}
		if plainChanNamed(x) {
			return t.vType(x.Underlying()) // V has no chan aliases
		}
		if genericNonStructRecv(x) {
			// V has no generic fn/map/slice aliases: spell the type out
			return t.vType(x.Underlying())
		}
		obj := x.Obj()
		if obj.Pkg() == nil {
			return obj.Name()
		}
		if isNamedAny(x) {
			// a named any (crypto.PublicKey) is go2v.Any itself: V's casts
			// between distinct empty interfaces miscompile
			t.imports["go2v"] = true
			return "go2v.Any"
		}
		if obj.Pkg() != t.pkg {
			key := obj.Pkg().Path() + "." + obj.Name()
			if v, ok := stdTypes[key]; ok {
				if i := strings.Index(v, "."); i > 0 {
					t.imports[v[:i]] = true
				}
				return v
			}
			if key == "iter.Seq" && x.TypeArgs().Len() == 1 {
				// lowered to a slice, like maps.Keys / maps.Values
				return "[]" + t.elemType(x.TypeArgs().At(0))
			}
			if pk := t.prog.pkgOf(obj.Pkg()); pk == nil || pk.Mode == modeMapped {
				if _, isSig := x.Underlying().(*types.Signature); isSig {
					return t.vType(x.Underlying()) // e.g. iter.Seq2[K, V]
				}
			}
			mod := t.modRef(obj.Pkg())
			return mod + "." + t.objName(obj) + t.typeArgs(x)
		}
		if x.TypeArgs().Len() == 0 {
			if tps := localTParams(obj); len(tps) > 0 {
				var ns []string
				for _, tp := range tps {
					ns = append(ns, t.vType(tp))
				}
				return t.objName(obj) + "[" + strings.Join(ns, ", ") + "]"
			}
		}
		return t.objName(obj) + t.typeArgs(x)
	case *types.Pointer:
		if _, isSig := x.Elem().(*types.Signature); isSig {
			return "&" + t.elemType(x.Elem()) // `&fn (..)(p)` misparses
		}
		_, isSl := x.Elem().(*types.Slice)
		_, isArr := x.Elem().(*types.Array)
		if (isSl || isArr) && hasTypeParam(x.Elem()) {
			// an alias cannot name a type parameter (`type A = []T`)
			return "&" + t.vType(x.Elem())
		}
		if isSl || isArr {
			// V rejects &[]T and &[N]T outside fn params; an alias is accepted
			el := t.vType(x.Elem())
			name := "Go2vSlice" + mangle(el)
			t.addHelper("slicealias_"+name, "pub type "+name+" = "+el+"\n")
			return "&" + name
		}
		return "&" + t.vType(x.Elem())
	case *types.Slice:
		return "[]" + t.elemType(x.Elem())
	case *types.Array:
		if t.loweredArray(x) {
			// V slices alias like Go; fixed arrays cannot (see findSlicedArrays)
			return "[]" + t.elemType(x.Elem())
		}
		return fmt.Sprintf("[%d]%s", x.Len(), t.elemType(x.Elem()))
	case *types.Map:
		if pm, ok := t.isPMap(x); ok {
			return t.pmapType(pm)
		}
		return "map[" + t.vType(x.Key()) + "]" + t.elemType(x.Elem())
	case *types.Chan:
		return "chan " + t.elemType(x.Elem())
	case *types.Signature:
		if r := recFnOf(x); r != nil && t.recSelf == nil {
			return t.vType(r) // the fn values are cast to the alias
		}
		t.inSigType++
		defer func() { t.inSigType-- }()
		return t.sigString(x, true)
	case *types.TypeParam:
		return tpName(x)
	case *types.Interface:
		if x.Empty() {
			t.imports["go2v"] = true
			return "go2v.Any"
		}
		return t.anonType(x)
	case *types.Struct:
		return t.anonType(x)
	case *types.Tuple:
		var ps []string
		for i := 0; i < x.Len(); i++ {
			ps = append(ps, t.vType(x.At(i).Type()))
		}
		return "(" + strings.Join(ps, ", ") + ")"
	}
	return fmt.Sprintf("UNSUPPORTED_%T", tt)
}

// elemType renders container element types; bare fn types are aliased
// because `[]fn () int{}` does not parse in V.
func (t *pkgT) elemType(tt types.Type) string {
	if sig, ok := tt.(*types.Signature); ok {
		s := t.sigString(sig, true)
		name := "Go2vFn" + mangleFn(s)
		t.addHelper("fnalias_"+name, "pub type "+name+" = "+s+"\n")
		return name
	}
	v := t.vType(tt)
	if strings.HasPrefix(v, "fn ") {
		// a named fn type spelled inline: `[]fn () !T{}` misparses
		name := "Go2vFn" + mangleFn(v)
		t.addHelper("fnalias_"+name, "pub type "+name+" = "+v+"\n")
		return name
	}
	if strings.HasPrefix(v, "chan ") && strings.Contains(v, "[") {
		// V 0.5.3: a `chan []T` type argument instantiates `PMap_K__V`
		name := "Go2vChan" + mangleFn(v[5:])
		t.addHelper("chanalias_"+name, "pub type "+name+" = "+v+"\n")
		return name
	}
	return v
}

// mangleFn names a fn type; unlike mangleUpper it keeps result/pointer
// markers so `fn ()` and `fn () !` get distinct names.
func mangleFn(s string) string {
	r := strings.NewReplacer("!", " res ", "?", " opt ", "&", " ref ", "[]", " arr ", "map[", " map ")
	return mangleUpper(r.Replace(s))
}

func mangleUpper(s string) string {
	var b strings.Builder
	up := true
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') {
			if up && r >= 'a' && r <= 'z' {
				r -= 32
			}
			b.WriteRune(r)
			up = false
		} else {
			up = true
		}
	}
	return b.String()
}

// anonType hoists anonymous struct/interface types to named declarations.
// Interfaces mentioning type parameters of an enclosing generic function
// hoist as generic interfaces (V: `interface Anon1[T]`), and the returned
// name carries the parameter list for use inside the generic scope.
func (t *pkgT) anonType(tt types.Type) string {
	if t.anon == nil {
		t.anon = map[string]string{}
	}
	if st, ok := tt.(*types.Struct); ok && st.NumFields() == 0 {
		// struct{} is one shared type so channels and sets of it cross
		// module boundaries (context.Done in the go_context shim)
		t.imports["go2v"] = true
		return "go2v.Empty"
	}
	key := tt.String() + localTypesKey(tt)
	if n, ok := t.anon[key]; ok {
		return n
	}
	if st, ok := tt.(*types.Struct); ok {
		// a struct field's anonymous type belongs to the field's package:
		// one V type (core.Anon1), not a copy per user package
		if opk := t.prog.anonStructOwner(st); opk != nil && opk != t.pkg && t.reaches(opk) {
			if ot := t.prog.pkgTOf(opk); ot != nil {
				n := t.modRef(opk) + "." + ot.anonType(tt)
				t.anon[key] = n
				return n
			}
		}
	}
	if it, ok := tt.(*types.Interface); ok && !it.Empty() && interfaceTParams(it) == "" {
		if opk := t.prog.anonIfaceOwner(it); opk != nil && opk != t.pkg && t.reaches(opk) {
			if ot := t.prog.pkgTOf(opk); ot != nil {
				n := t.modRef(opk) + "." + ot.anonType(tt)
				t.anon[key] = n
				return n
			}
		}
	}
	name := fmt.Sprintf("Anon%d", len(t.anon)+1)
	var tps string
	if it, ok := tt.(*types.Interface); ok {
		if tps = interfaceTParams(it); tps == "" {
			// a substituted constraint matches an already hoisted generic
			// anonymous interface: reuse it as an instantiation
			if inst := t.matchIfaceTemplate(it); inst != "" {
				t.anon[key] = inst
				return inst
			}
		}
	}
	t.anon[key] = name + tps
	saved, savedInd := t.out, t.ind
	savedPre := t.pre // pending statements belong to the enclosing body
	t.pre = nil
	defer func() { t.pre = savedPre }()
	t.out = &bytes.Buffer{}
	t.ind = 0
	switch u := tt.(type) {
	case *types.Struct:
		for i := 0; i < u.NumFields(); i++ {
			if t.prog.mentionsPruned(u.Field(i).Type()) {
				// only pruned code uses it (V 0.5.3 checks every struct)
				t.out = saved
				t.ind = savedInd
				return name
			}
		}
		t.p("pub struct %s {", name) // pub: generic go2v helpers may be instantiated with it
		t.emitStructFields(u)
		t.p("}")
		t.emitAnonForwarders(name, u)
	case *types.Interface:
		t.p("pub interface %s%s {", name, tps)
		var mutMs []string
		for i := 0; i < u.NumMethods(); i++ {
			m := u.Method(i)
			t.sigMut0 = t.shimIfaceMutParam(m, 0)
			t.ifaceSig = true
			line := t.objName(m) + t.sigString(m.Type().(*types.Signature), false)
			t.ifaceSig = false
			t.sigMut0 = false
			if t.ifaceMethodMut(m) {
				mutMs = append(mutMs, line) // must match the Go2vNil sentinel
				continue
			}
			t.p("\t%s", line)
		}
		if len(mutMs) > 0 {
			t.p("mut:")
			for _, l := range mutMs {
				t.p("\t%s", l)
			}
		}
		t.p("}")
		t.p("")
		t.emitNilStruct("pub ", name, u) // pub: other modules may use the Anon
		if tps != "" {
			// register as a template: substituted copies become
			// instantiations instead of fresh declarations
			tpl := &ifaceTemplate{name: name, tt: u}
			for _, tp := range orderTParams(u) {
				tpl.tps = append(tpl.tps, tp)
			}
			t.anonTpl = append(t.anonTpl, tpl)
		}
	}
	t.hoisted = append(t.hoisted, t.out.String())
	t.out, t.ind = saved, savedInd
	return name + tps
}

// interfaceTParams lists the type parameters mentioned by the interface's
// method signatures, in first-appearance order, as a V parameter list.
func interfaceTParams(u *types.Interface) string {
	order := orderTParams(u)
	if len(order) == 0 {
		return ""
	}
	var ns []string
	for _, tp := range order {
		ns = append(ns, tpName(tp))
	}
	return "[" + strings.Join(ns, ", ") + "]"
}

// orderTParams returns the type parameters mentioned by the interface's
// method signatures, in first-appearance order.
func orderTParams(u *types.Interface) []*types.TypeParam {
	seen := map[*types.TypeParam]bool{}
	var order []*types.TypeParam
	var walk func(tt types.Type)
	walk = func(tt types.Type) {
		switch x := tt.(type) {
		case *types.TypeParam:
			if !seen[x] {
				seen[x] = true
				order = append(order, x)
			}
		case *types.Pointer:
			walk(x.Elem())
		case *types.Slice:
			walk(x.Elem())
		case *types.Array:
			walk(x.Elem())
		case *types.Map:
			walk(x.Key())
			walk(x.Elem())
		case *types.Chan:
			walk(x.Elem())
		case *types.Signature:
			for i := 0; i < x.Params().Len(); i++ {
				walk(x.Params().At(i).Type())
			}
			for i := 0; i < x.Results().Len(); i++ {
				walk(x.Results().At(i).Type())
			}
		}
	}
	for i := 0; i < u.NumMethods(); i++ {
		walk(u.Method(i).Type())
	}
	return order
}

func basicV(b *types.Basic) string {
	switch b.Kind() {
	case types.Bool, types.UntypedBool:
		return "bool"
	case types.Int, types.UntypedInt:
		return "int"
	case types.Int8:
		return "i8"
	case types.Int16:
		return "i16"
	case types.Int32, types.UntypedRune:
		if b.Name() == "int32" {
			return "i32" // V compares rune as unsigned
		}
		return "rune"
	case types.Int64:
		return "i64"
	case types.Uint:
		return "u64"
	case types.Uint8:
		return "u8"
	case types.Uint16:
		return "u16"
	case types.Uint32:
		return "u32"
	case types.Uint64:
		return "u64"
	case types.Uintptr:
		return "usize"
	case types.Float32:
		return "f32"
	case types.Float64, types.UntypedFloat:
		return "f64"
	case types.String, types.UntypedString:
		return "string"
	case types.UnsafePointer:
		return "voidptr"
	case types.UntypedNil:
		return "voidptr"
	case types.Complex64, types.Complex128, types.UntypedComplex:
		// V has no complex numbers: the real part (see constLit, real())
		return "f64"
	}
	return "UNSUPPORTED_" + b.Name()
}

func (t *pkgT) zeroValue(tt types.Type) string {
	if isErrorType(tt) {
		return "IError(none)"
	}
	if isIterSeq(tt) {
		return t.vType(tt) + "{}"
	}
	if tp, ok := tt.(*types.TypeParam); ok {
		// generic zero: V has no cast form for a type parameter; the
		// composite `U{}` is the idiom (a go2v.Nil cast only fits interface
		// type params). Covers map reads with comma-ok inside generics.
		t.imports["go2v"] = true
		if n, elem, z := t.instArrayLen(tp); n >= 0 {
			// every instance passes the same array length
			return t.vType(tp) + "([]" + elem + "{len: " + strconv.Itoa(n) + ", init: " + z + "})"
		}
		if n, elem := t.arrayTermsLen(tp); n > 0 {
			// array type arguments are lowered to slices, so every
			// instance shares one V type: size the zero for the longest
			return t.vType(tp) + "([]" + elem + "{len: " + strconv.Itoa(n) + "})"
		}
		return "go2v.zero[" + t.vType(tp) + "]()"
	}
	if named, ok := types.Unalias(tt).(*types.Named); ok && named.Obj().Pkg() != nil {
		if z, ok := stdZero[named.Obj().Pkg().Path()+"."+named.Obj().Name()]; ok {
			t.needImportsFor(z)
			return z
		}
	}
	switch u := tt.Underlying().(type) {
	case *types.Basic:
		var z string
		switch {
		case u.Info()&types.IsBoolean != 0:
			z = "false"
		case u.Info()&types.IsString != 0:
			z = "''"
		case u.Info()&types.IsFloat != 0:
			z = "0.0"
		default:
			z = "0"
		}
		vt := t.vType(tt)
		if vt == "int" || vt == "bool" || vt == "string" || vt == "f64" {
			return z
		}
		return vt + "(" + z + ")"
	case *types.Pointer:
		if el := types.Unalias(tt.Underlying().(*types.Pointer).Elem()); isTypeParam(el) || namedBasic(el) {
			return "go2v.zero[" + t.vType(tt) + "]()" // V refuses &T(nil) when T is a string alias
		}
		return t.vType(tt) + "(unsafe { nil })"
	case *types.Slice, *types.Map:
		if pm, ok := t.isPMap(tt); ok {
			return t.pmapNil(pm) // nil map, like Go
		}
		vt := t.vType(tt)
		if n, named := tt.(*types.Named); named && n.Obj().Pkg() != nil && n.Obj().Pkg() != t.pkg && (t.isTranslated(n.Obj().Pkg().Path()) || t.isShim(n.Obj().Pkg().Path())) && strings.Contains(vt, ".") {
			if sl, isSl := n.Underlying().(*types.Slice); isSl {
				// mod.SliceAlias{} (and mod.SliceAlias([]E{})) trip V's parser,
				// which then qualifies later names with mod: return the zero
				// from a helper, whose result converts implicitly
				fn := "go2v_zero_" + mangle(vt)
				t.addHelper(fn, "fn "+fn+"() "+vt+" {\n\treturn []"+t.elemType(sl.Elem())+"{}\n}\n")
				return fn + "()"
			}
		}
		return vt + "{}"
	case *types.Array:
		init := ""
		if types.IsInterface(u.Elem()) && !isErrorType(u.Elem()) {
			if z := t.nilIfaceValue(u.Elem()); z != "" {
				init = "init: " + z // V zero-fills interfaces with garbage
			}
		}
		if _, isPtr := u.Elem().Underlying().(*types.Pointer); isPtr && t.loweredArray(u) {
			init = "init: unsafe { nil }" // see fieldDefault
		}
		if ea, ok := u.Elem().Underlying().(*types.Array); ok && ea.Len() > 0 && t.loweredArray(ea) {
			init = "init: " + t.zeroValue(u.Elem()) // [N][M]T: each element is its own []T
		}
		if t.loweredArray(u) && u.Len() == 0 {
			// a [0]T value is never nil: slicing it must give a non-nil slice
			t.imports["go2v"] = true
			return "go2v.empty[" + t.elemType(u.Elem()) + "]()"
		}
		if t.loweredArray(u) {
			if init != "" {
				init = ", " + init
			}
			z := "[]" + t.elemType(u.Elem()) + fmt.Sprintf("{len: %d%s}", u.Len(), init)
			if _, named := types.Unalias(tt).(*types.Named); named {
				// keep the named type: its methods are not on []T
				vt := t.vType(tt)
				if strings.Contains(vt, ".") {
					// mod.Alias([]E{..}) trips V's parser: a helper converts
					fn := "go2v_zero_" + mangle(vt)
					t.addHelper(fn, "fn "+fn+"() "+vt+" {\n\treturn "+z+"\n}\n")
					return fn + "()"
				}
				z = vt + "(" + z + ")"
			}
			return z
		}
		return t.vType(tt) + "{" + init + "}"
	case *types.Struct:
		return t.vType(tt) + "{}"
	case *types.Signature:
		return t.elemType(tt) + "(unsafe { nil })"
	case *types.Chan:
		return t.nilChan(tt)
	case *types.Interface:
		if z := t.nilIfaceValue(tt); z != "" {
			return z
		}
		// a mapped interface (stdTypes) may resolve to a V builtin: bool for
		// io/fs.FileInfo (embed stat), for example - use the builtin zero
		switch vt := t.vType(tt); vt {
		case "bool":
			return "false"
		case "string":
			return "''"
		case "f64":
			return "0.0"
		case "int", "i8", "i16", "i32", "i64", "u8", "u16", "u32", "u64", "usize", "isize":
			return "0"
		}
		t.warn(nil, "zero value of interface type %s is not representable in V", tt)
		return t.vType(tt) + "(unsafe { nil })"
	}
	return "0"
}

// constLit renders a constant value as a V literal of the given type.
func (t *pkgT) constLit(v constant.Value, tt types.Type) string {
	vt := t.vType(tt)
	switch v.Kind() {
	case constant.Complex:
		// V has no complex numbers; go2v models them by their real part
		re, _ := constant.Float64Val(constant.Real(v))
		return "f64(" + strconv.FormatFloat(re, 'g', -1, 64) + ")"
	case constant.Bool:
		return strconv.FormatBool(constant.BoolVal(v))
	case constant.String:
		s := vQuote(constant.StringVal(v))
		if _, named := types.Unalias(tt).(*types.Named); named {
			return vt + "(" + s + ")"
		}
		return s
	case constant.Int:
		s := v.ExactString()
		if b, ok := tt.Underlying().(*types.Basic); ok && b.Info()&types.IsFloat != 0 {
			s += ".0"
			if vt == "f64" {
				return s
			}
			return vt + "(" + s + ")"
		}
		if vt == "int" {
			if b, ok := tt.(*types.Basic); ok && b.Info()&types.IsUntyped != 0 {
				// V int is 32-bit: widen untyped constants that do not fit.
				if i, ok := constant.Int64Val(v); ok && (i > 1<<31-1 || i < -1<<31) {
					return "i64(" + s + ")"
				} else if !ok {
					if _, ok := constant.Uint64Val(v); ok {
						return "u64(" + s + ")"
					}
					f, _ := constant.Float64Val(v)
					return "f64(" + strconv.FormatFloat(f, 'g', -1, 64) + ")"
				}
			}
			// typed Go int constants: widen too (Go's int is 64-bit on the
			// checked platform, V's is 32-bit — comparisons stay valid)
			if i, ok := constant.Int64Val(v); ok && (i > 1<<31-1 || i < -1<<31) {
				return "i64(" + s + ")"
			}
			return s
		}
		if vt == "rune" {
			if i, ok := constant.Int64Val(v); ok && i >= 32 && i < 127 && i != '`' && i != '\\' {
				if _, named := tt.(*types.Named); !named {
					return "`" + string(rune(i)) + "`"
				}
			}
		}
		if vt == "u64" || vt == "i64" {
			// avoid overflowing int literals
			return vt + "(" + s + ")"
		}
		return vt + "(" + s + ")"
	case constant.Float:
		f, _ := constant.Float64Val(v)
		s := strconv.FormatFloat(f, 'g', -1, 64)
		if !strings.ContainsAny(s, ".eEn") {
			s += ".0"
		}
		if b, ok := tt.Underlying().(*types.Basic); ok && b.Info()&types.IsInteger != 0 {
			if vt == "int" {
				return s
			}
			return vt + "(" + s + ")"
		}
		if vt == "f64" {
			return s
		}
		return vt + "(" + s + ")"
	}
	return v.ExactString()
}

// vQuote quotes s as a V single-quoted string literal.
func vQuote(s string) string {
	var b strings.Builder
	b.WriteByte('\'')
	for i := 0; i < len(s); {
		c := s[i]
		switch c {
		case '\'':
			b.WriteString(`\'`)
		case '\\':
			b.WriteString(`\\`)
		case '$':
			b.WriteString(`\$`)
		case '\n':
			b.WriteString(`\n`)
		case '\t':
			b.WriteString(`\t`)
		case '\r':
			b.WriteString(`\r`)
		case 0:
			b.WriteString(`\x00`)
		default:
			if c < 0x20 || c == 0x7f {
				fmt.Fprintf(&b, `\x%02x`, c)
			} else if c >= 0x80 {
				// keep valid UTF-8 sequences, escape invalid bytes
				r, size := decodeRune(s[i:])
				if r == 0xFFFD && size <= 1 {
					fmt.Fprintf(&b, `\x%02x`, c)
				} else {
					b.WriteString(s[i : i+size])
				}
				i += size
				continue
			} else {
				b.WriteByte(c)
			}
		}
		i++
	}
	b.WriteByte('\'')
	return b.String()
}

func (t *pkgT) typeArgs(x *types.Named) string {
	if x.TypeArgs().Len() == 0 {
		return ""
	}
	var as []string
	for i := 0; i < x.TypeArgs().Len(); i++ {
		as = append(as, t.elemType(x.TypeArgs().At(i)))
	}
	return "[" + strings.Join(as, ", ") + "]"
}

// tpName names a type parameter: V requires single capital letters.
func tpName(tp *types.TypeParam) string {
	const letters = "TUWXYZABCDEFGHIJKLMNOPQRS"
	return string(letters[tp.Index()%len(letters)])
}

// isNamedAny reports a non-generic named type whose underlying type is the
// empty interface.
func isNamedAny(tt types.Type) bool {
	n, ok := tt.(*types.Named)
	if !ok || n.TypeParams().Len() > 0 || n.TypeArgs().Len() > 0 {
		return false
	}
	it, ok := n.Underlying().(*types.Interface)
	return ok && it.Empty() && it.IsMethodSet()
}

// isIterSeq reports whether tt is iter.Seq[T] (lowered to []T).
func isIterSeq(tt types.Type) bool {
	n, ok := types.Unalias(tt).(*types.Named)
	return ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "iter" && n.Obj().Name() == "Seq"
}

// localTypesKey distinguishes anonymous types that mention same-named local
// types of different functions (each func's `type msg struct`).
func localTypesKey(tt types.Type) string {
	var b strings.Builder
	seen := map[types.Type]bool{}
	var walk func(types.Type)
	walk = func(x types.Type) {
		if seen[x] {
			return
		}
		seen[x] = true
		switch y := x.(type) {
		case *types.Named:
			if o := y.Obj(); o.Pkg() != nil && o.Parent() != o.Pkg().Scope() {
				fmt.Fprintf(&b, "@%d", o.Pos())
			}
		case *types.Pointer:
			walk(y.Elem())
		case *types.Slice:
			walk(y.Elem())
		case *types.Array:
			walk(y.Elem())
		case *types.Map:
			walk(y.Key())
			walk(y.Elem())
		case *types.Struct:
			for i := 0; i < y.NumFields(); i++ {
				walk(y.Field(i).Type())
			}
		}
	}
	walk(tt)
	return b.String()
}

// localTParams lists the enclosing generic function's type parameters that
// a function-local type mentions (Go forbids generic local types, so they
// can only come from the enclosing function); such types are hoisted as
// generic V structs.
func localTParams(obj *types.TypeName) []*types.TypeParam {
	if obj.Pkg() == nil || obj.Parent() == nil || obj.Parent() == obj.Pkg().Scope() {
		return nil
	}
	seen := map[*types.TypeParam]bool{}
	visited := map[types.Type]bool{}
	var out []*types.TypeParam
	var walk func(tt types.Type)
	walk = func(tt types.Type) {
		if tt == nil || visited[tt] {
			return
		}
		visited[tt] = true
		switch x := tt.(type) {
		case *types.TypeParam:
			if !seen[x] {
				seen[x] = true
				out = append(out, x)
			}
		case *types.Named:
			for i := 0; i < x.TypeArgs().Len(); i++ {
				walk(x.TypeArgs().At(i))
			}
			if o := x.Obj(); o.Pkg() != nil && o.Parent() != nil && o.Parent() != o.Pkg().Scope() {
				walk(x.Underlying())
			}
		case *types.Alias:
			walk(types.Unalias(x))
		case *types.Pointer:
			walk(x.Elem())
		case *types.Slice:
			walk(x.Elem())
		case *types.Array:
			walk(x.Elem())
		case *types.Chan:
			walk(x.Elem())
		case *types.Map:
			walk(x.Key())
			walk(x.Elem())
		case *types.Struct:
			for i := 0; i < x.NumFields(); i++ {
				walk(x.Field(i).Type())
			}
		case *types.Tuple:
			for i := 0; i < x.Len(); i++ {
				walk(x.At(i).Type())
			}
		case *types.Signature:
			walk(x.Params())
			walk(x.Results())
		case *types.Interface:
			for i := 0; i < x.NumMethods(); i++ {
				walk(x.Method(i).Type())
			}
		}
	}
	walk(obj.Type().Underlying())
	sort.Slice(out, func(i, j int) bool { return out[i].Index() < out[j].Index() })
	return out
}

// arrayTermsLen reports the longest array length (and V element type) of a
// type parameter whose constraint lists only array types.
func (t *pkgT) arrayTermsLen(tp *types.TypeParam) (int, string) {
	iface, ok := tp.Constraint().Underlying().(*types.Interface)
	if !ok {
		return 0, ""
	}
	n, elem := 0, ""
	for i := 0; i < iface.NumEmbeddeds(); i++ {
		u, ok := iface.EmbeddedType(i).(*types.Union)
		if !ok {
			return 0, ""
		}
		for j := 0; j < u.Len(); j++ {
			at, ok := u.Term(j).Type().(*types.Array)
			if !ok || !t.loweredArray(at) {
				return 0, ""
			}
			if int(at.Len()) > n {
				n = int(at.Len())
			}
			elem = t.elemType(at.Elem())
		}
	}
	return n, elem
}

// instArrayLen: tp's constraint has only array terms and every concrete
// instance of its declaration passes a lowered array of one length n
// (n = -1 otherwise). Lowered array type arguments share one V type, so
// the length cannot come from the instance itself.
func (t *pkgT) instArrayLen(tp *types.TypeParam) (int, string, string) {
	iface, ok := tp.Constraint().Underlying().(*types.Interface)
	if !ok || iface.NumEmbeddeds() == 0 {
		return -1, "", ""
	}
	for i := 0; i < iface.NumEmbeddeds(); i++ {
		u, ok := iface.EmbeddedType(i).(*types.Union)
		if !ok {
			return -1, "", ""
		}
		for j := 0; j < u.Len(); j++ {
			if _, ok := u.Term(j).Type().Underlying().(*types.Array); !ok {
				return -1, "", ""
			}
		}
	}
	m := t.prog.monoIdx()
	owner := m.owner[tp]
	if owner == nil {
		return -1, "", ""
	}
	n, elem, z := -1, "", ""
	for _, args := range m.insts[owner] {
		if tp.Index() >= len(args) {
			return -1, "", ""
		}
		at, ok := args[tp.Index()].Underlying().(*types.Array)
		if !ok {
			if _, isTP := args[tp.Index()].(*types.TypeParam); isTP {
				continue // instance made inside other generic code
			}
			return -1, "", ""
		}
		if !t.loweredArray(at) || (n >= 0 && int(at.Len()) != n) {
			return -1, "", ""
		}
		n, elem, z = int(at.Len()), t.elemType(at.Elem()), t.zeroValue(at.Elem())
	}
	return n, elem, z
}

// anonStructOwner returns the translated package declaring a named struct
// with a field of anonymous struct type st (directly or behind pointers
// and containers).
func (p *Program) anonStructOwner(st *types.Struct) *types.Package {
	if p.anonOwners == nil {
		p.anonOwners = map[*types.Struct]*types.Package{}
		unwrap := func(ft types.Type) types.Type {
			for {
				var next types.Type
				switch x := ft.(type) {
				case *types.Pointer:
					next = x.Elem()
				case *types.Slice:
					next = x.Elem()
				case *types.Array:
					next = x.Elem()
				case *types.Map:
					next = x.Elem()
				}
				if next == nil {
					break
				}
				ft = next
			}
			return ft
		}
		for _, pk := range p.Pkgs {
			if pk.Mode != modeTranslate || pk.Types == nil {
				continue
			}
			add := func(ft types.Type) {
				if as, ok := unwrap(ft).(*types.Struct); ok && as.NumFields() > 0 {
					if _, seen := p.anonOwners[as]; !seen {
						p.anonOwners[as] = pk.Types
						p.anonOwnerList = append(p.anonOwnerList, as)
					}
				}
			}
			sc := pk.Types.Scope()
			for _, n := range sc.Names() {
				tn, ok := sc.Lookup(n).(*types.TypeName)
				if !ok {
					continue
				}
				u, ok := tn.Type().Underlying().(*types.Struct)
				if !ok {
					// a named map/slice of an anonymous struct
					// (event.OlmCiphertexts) owns its element type too
					if _, isSt := tn.Type().Underlying().(*types.Struct); !isSt {
						add(tn.Type().Underlying())
					}
					continue
				}
				for i := 0; i < u.NumFields(); i++ {
					add(u.Field(i).Type())
				}
			}
		}
	}
	if o, ok := p.anonOwners[st]; ok {
		return o
	}
	// an identical literal spelled in another package (crypto's
	// map[..]struct{...} for event.OlmCiphertexts) is the same Go type
	for _, as := range p.anonOwnerList {
		if types.Identical(as, st) {
			return p.anonOwners[as] // callers check the import (cycles)
		}
	}
	return nil
}

// anonIfaceOwner returns the translated package whose exported API
// (function signatures, struct fields) spells the anonymous interface it
// first: one V type (html.Anon1) instead of a copy per user package, so
// values cross module boundaries (goldmark's interface{ renderer.Option;
// html.Option } options).
func (p *Program) anonIfaceOwner(it *types.Interface) *types.Package {
	if p.ifaceOwners == nil {
		p.ifaceOwners = map[*types.Interface]*types.Package{}
		for _, pk := range p.Pkgs {
			if pk.Mode != modeTranslate || pk.Types == nil {
				continue
			}
			add := func(ft types.Type) {
				if ai, ok := ft.(*types.Interface); ok && !ai.Empty() && interfaceTParams(ai) == "" {
					if _, seen := p.ifaceOwners[ai]; !seen {
						p.ifaceOwners[ai] = pk.Types
						p.ifaceOwnerList = append(p.ifaceOwnerList, ai)
					}
				}
			}
			addSig := func(sig *types.Signature) {
				for i := 0; i < sig.Params().Len(); i++ {
					add(sig.Params().At(i).Type())
				}
				for i := 0; i < sig.Results().Len(); i++ {
					add(sig.Results().At(i).Type())
				}
			}
			sc := pk.Types.Scope()
			for _, n := range sc.Names() {
				switch o := sc.Lookup(n).(type) {
				case *types.Func:
					addSig(o.Type().(*types.Signature))
				case *types.TypeName:
					if u, ok := o.Type().Underlying().(*types.Struct); ok {
						for i := 0; i < u.NumFields(); i++ {
							add(u.Field(i).Type())
						}
					}
					if nt, ok := o.Type().(*types.Named); ok {
						for i := 0; i < nt.NumMethods(); i++ {
							addSig(nt.Method(i).Type().(*types.Signature))
						}
					}
				}
			}
		}
	}
	if o, ok := p.ifaceOwners[it]; ok {
		return o
	}
	for _, ai := range p.ifaceOwnerList {
		if types.Identical(ai, it) {
			return p.ifaceOwners[ai]
		}
	}
	return nil
}

// plainChanNamed: a named channel type without methods. V allows no
// aliases of chan types, so such types are spelled out at every use.
func plainChanNamed(n *types.Named) bool {
	if n.Obj().Pkg() == nil {
		return false // (methods become free functions: pmapMethodFunc)
	}
	_, ok := n.Underlying().(*types.Chan)
	return ok
}

// namedBasic: a named type over a basic type (V refuses &Alias(nil) for
// those, e.g. a named string).
func namedBasic(tt types.Type) bool {
	n, ok := tt.(*types.Named)
	if !ok {
		return false
	}
	_, ok = n.Underlying().(*types.Basic)
	return ok
}

// variadicElemV renders the element type of a variadic parameter. A named
// non-generic fn type is spelled out: V reports interface implementations
// mismatched when a variadic parameter uses a fn type alias of another
// module (opt ...options.Option).
func (t *pkgT) variadicElemV(el types.Type, spell bool) string {
	if !spell {
		return t.vType(el) // plain functions keep the alias (call sites match)
	}
	if n, ok := types.Unalias(el).(*types.Named); ok && n.TypeParams().Len() == 0 {
		if _, isSig := n.Underlying().(*types.Signature); isSig {
			return t.vType(n.Underlying())
		}
	}
	return t.vType(el)
}

// reaches reports whether the package imports opk, directly or not.
func (t *pkgT) reaches(opk *types.Package) bool {
	seen := map[*types.Package]bool{}
	var walk func(p *types.Package) bool
	walk = func(p *types.Package) bool {
		for _, ip := range p.Imports() {
			if ip == opk {
				return true
			}
			if !seen[ip] {
				seen[ip] = true
				if walk(ip) {
					return true
				}
			}
		}
		return false
	}
	return walk(t.pkg)
}

// isRecFn reports a named func type whose single result is itself
// (`type stateFn func(*lexer) stateFn`). V rejects an alias that names
// itself, so the alias returns voidptr instead: function values of the
// Go signature are cast to it (unsafe { T(f) }) and calls through it cast
// their result back (T(f(x))).
func isRecFn(n *types.Named) bool {
	sig, ok := n.Underlying().(*types.Signature)
	if !ok || sig.Results().Len() != 1 || n.TypeParams().Len() > 0 {
		return false
	}
	r, _ := types.Unalias(sig.Results().At(0).Type()).(*types.Named)
	return r == n
}

// recFnOf returns the recursive func type T whose underlying signature is
// tt (an unnamed signature or T itself), or nil.
func recFnOf(tt types.Type) *types.Named {
	if n, ok := types.Unalias(tt).(*types.Named); ok {
		if isRecFn(n) {
			return n
		}
		return nil
	}
	sig, ok := tt.(*types.Signature)
	if !ok || sig.Recv() != nil || sig.Results().Len() != 1 {
		return nil
	}
	r, _ := types.Unalias(sig.Results().At(0).Type()).(*types.Named)
	if r != nil && isRecFn(r) && types.Identical(r.Underlying(), sig) {
		return r
	}
	return nil
}

// recFnValue casts a function value of a recursive func type's signature
// (a declared func, method value or literal) to the V alias.
func (t *pkgT) recFnValue(e ast.Expr, s string) string {
	if e == t.callFun {
		return s
	}
	tt := t.typeOf(e)
	if _, named := types.Unalias(tt).(*types.Named); named {
		return s
	}
	switch x := ast.Unparen(e).(type) {
	case *ast.Ident:
		if _, ok := t.info.Uses[x].(*types.Func); !ok {
			return s
		}
	case *ast.SelectorExpr:
		if _, ok := t.info.Uses[x.Sel].(*types.Func); !ok {
			return s
		}
	default:
		return s
	}
	if r := recFnOf(tt); r != nil {
		return "unsafe { " + t.vType(r) + "(" + s + ") }"
	}
	return s
}

// recFnResult casts the voidptr result of a call through a recursive func
// type value back to the alias (calls of declared funcs return it as is).
func (t *pkgT) recFnResult(c *ast.CallExpr, s string) string {
	fun := ast.Unparen(c.Fun)
	tv := t.info.Types[fun]
	if tv.IsType() || tv.Type == nil {
		return s
	}
	switch x := fun.(type) {
	case *ast.Ident:
		if _, ok := t.info.Uses[x].(*types.Func); ok {
			return s
		}
	case *ast.SelectorExpr:
		if _, ok := t.info.Uses[x.Sel].(*types.Func); ok {
			return s
		}
	}
	if r := recFnOf(tv.Type); r != nil {
		return t.vType(r) + "(" + s + ")"
	}
	return s
}
