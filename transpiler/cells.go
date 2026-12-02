package transpiler

import (
	"fmt"
	"regexp"
	"strings"
)

// inlineCells rewrites calls of the go2v/go_reflect generic memory helpers
// (unbox2, unref2, unbox_str, load, store) into inline go2v.Cell casts.
// V's unused-code walker is cubic in the number of instantiations of one
// generic function (markused fn_decl_with_concrete_types dedups every
// instantiation list on every walk); pkg/tools had 12k unbox2 and 4k
// load/store instantiations and never finished. Generic struct casts do
// not go through that path.
func inlineCells(src string, isStruct func(string) bool) string {
	n := 0
	return inlineCellsIn(src, false, &n, isStruct)
}

var structDeclRe = regexp.MustCompile(`(?m)^(?:pub )?struct ([A-Za-z_][A-Za-z_0-9]*)\s*\{`)

// collectStructs records the V names (module-qualified) of the non-generic
// structs the package emits. A struct T can be reached through a plain
// &T(p) cast instead of a go2v.Cell[T] instance: every Cell instance is a
// new V type, and the full picoclaw build overflows V's 65535-type table.
func (t *pkgT) collectStructs(set map[string]bool) {
	add := func(src string) {
		for _, m := range structDeclRe.FindAllStringSubmatch(src, -1) {
			set[t.vpkg.VMod+"."+m[1]] = true
		}
	}
	for _, b := range t.fileBody {
		add(b)
	}
	for _, h := range t.hoisted {
		add(h)
	}
	for _, h := range t.helpers {
		add(h)
	}
	for _, g := range t.genTypes {
		add(g)
	}
}

func (t *pkgT) isStructV(name string) bool {
	if t.structNames == nil {
		return false
	}
	if !strings.Contains(name, ".") {
		name = t.vpkg.VMod + "." + name
	}
	return t.structNames[name]
}

func inlineCellsIn(src string, inUnsafe bool, cellN *int, isStruct func(string) bool) string {
	if !strings.Contains(src, "go2v.unbox2[") && !strings.Contains(src, "go2v.unref2[") &&
		!strings.Contains(src, "go2v.unbox_str[") && !strings.Contains(src, "go_reflect.load[") &&
		!strings.Contains(src, "go_reflect.store[") {
		return src
	}
	var out strings.Builder
	var stack []bool // per open brace: opened an unsafe block
	unsafeDepth := 0
	i := 0
	for i < len(src) {
		if strings.HasPrefix(src[i:], "//") {
			j := strings.IndexByte(src[i:], '\n')
			if j < 0 {
				j = len(src) - i
			}
			out.WriteString(src[i : i+j])
			i += j
			continue
		}
		switch ch := src[i]; ch {
		case '\'', '"', '`':
			j := i + 1
			for ; j < len(src) && src[j] != ch; j++ {
				if src[j] == '\\' {
					j++
				}
			}
			if j >= len(src) {
				j = len(src) - 1
			}
			out.WriteString(src[i : j+1])
			i = j + 1
			continue
		case '{':
			u := strings.HasSuffix(strings.TrimRight(src[:i], " "), "unsafe")
			stack = append(stack, u)
			if u {
				unsafeDepth++
			}
		case '}':
			if n := len(stack); n > 0 {
				if stack[n-1] {
					unsafeDepth--
				}
				stack = stack[:n-1]
			}
		}
		name, ok := cellCallAt(src, i)
		if !ok {
			out.WriteByte(src[i])
			i++
			continue
		}
		inU := inUnsafe || unsafeDepth > 0
		wrap := func(e string) string {
			if inU {
				return "(" + e + ")"
			}
			return "unsafe { " + e + " }"
		}
		tstart := i + len(name)
		tend := matchClose(src, tstart-1, '[', ']')
		if tend < 0 || tend+1 >= len(src) || src[tend+1] != '(' {
			out.WriteByte(src[i])
			i++
			continue
		}
		aend := matchClose(src, tend+1, '(', ')')
		if aend < 0 {
			out.WriteByte(src[i])
			i++
			continue
		}
		targs := splitTop(src[tstart:tend])
		args := splitTop(src[tend+2 : aend])
		raw := append([]string(nil), args...)
		for k := range args {
			args[k] = inlineCellsIn(strings.TrimSpace(args[k]), false, cellN, isStruct)
		}
		rep := ""
		lt := strings.TrimSpace(targs[len(targs)-1])
		if isStruct != nil && isStruct(lt) {
			// plain pointer casts: no Cell[T] instance
			switch name {
			case "go2v.unbox2[":
				if len(targs) == 2 && len(args) == 1 {
					rep = wrap("(*(&" + lt + "(go2v.ikey(" + args[0] + "))))") // (parens: V drops a bare deref before .field)
				}
			case "go2v.unref2[":
				if len(targs) == 2 && len(args) == 1 {
					rep = wrap("&" + lt + "(go2v.ikey(" + args[0] + "))")
				}
			case "go_reflect.load[":
				if len(targs) == 1 && len(args) == 1 {
					rep = wrap("(*(&" + lt + "(" + args[0] + ")))")
				}
			case "go_reflect.store[":
				if len(targs) == 1 && len(args) == 2 {
					*cellN++
					c := fmt.Sprintf("go2v_cell%d", *cellN)
					// the value lands inside unsafe { }: no nested unsafe
					st := "*" + c + " = " + inlineCellsIn(strings.TrimSpace(raw[1]), true, cellN, isStruct)
					if !inU {
						st = "unsafe { " + st + " }"
					}
					rep = "mut " + c + " := " + wrap("&"+lt+"("+args[0]+")") + "\n\t" + st
				}
			}
			if rep != "" {
				out.WriteString(rep)
				i = aend + 1
				continue
			}
		}
		if !cellType(lt) || name == "go2v.unref2[" && strings.HasPrefix(lt, "&") {
			name = "" // keep the generic call
		}
		switch name {
		case "go2v.unbox2[":
			if len(targs) == 2 && len(args) == 1 {
				rep = wrap("(&go2v.Cell[" + strings.TrimSpace(targs[1]) + "](go2v.ikey(" + args[0] + "))).v")
			}
		case "go2v.unref2[":
			if len(targs) == 2 && len(args) == 1 {
				rep = wrap("&(&go2v.Cell[" + strings.TrimSpace(targs[1]) + "](go2v.ikey(" + args[0] + "))).v")
			}
		case "go2v.unbox_str[":
			if len(targs) == 2 && len(args) == 1 {
				rep = strings.TrimSpace(targs[1]) + "(" + wrap("(&go2v.Cell[string](go2v.ikey("+args[0]+"))).v") + ")"
			}
		case "go_reflect.load[":
			if len(targs) == 1 && len(args) == 1 {
				rep = wrap("(&go2v.Cell[" + strings.TrimSpace(targs[0]) + "](" + args[0] + ")).v")
			}
		case "go_reflect.store[":
			if len(targs) == 1 && len(args) == 2 {
				*cellN++
				c := fmt.Sprintf("go2v_cell%d", *cellN)
				rep = "mut " + c + " := " + wrap("&go2v.Cell["+strings.TrimSpace(targs[0])+"]("+args[0]+")") + "\n\t" + c + ".v = " + args[1]
			}
		}
		if rep == "" {
			out.WriteString(src[i : aend+1])
		} else {
			out.WriteString(rep)
		}
		i = aend + 1
	}
	return out.String()
}

func cellCallAt(src string, i int) (string, bool) {
	if i > 0 {
		c := src[i-1]
		if c == '_' || c == '.' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			return "", false
		}
	}
	for _, n := range []string{"go2v.unbox2[", "go2v.unref2[", "go2v.unbox_str[", "go_reflect.load[", "go_reflect.store["} {
		if strings.HasPrefix(src[i:], n) {
			return n, true
		}
	}
	return "", false
}

// matchClose returns the index of the bracket closing the one at open,
// skipping nested brackets of all kinds and V string literals.
func matchClose(src string, open int, o, c byte) int {
	depth := 0
	for j := open; j < len(src); j++ {
		switch ch := src[j]; ch {
		case '\'', '"', '`':
			for j++; j < len(src) && src[j] != ch; j++ {
				if src[j] == '\\' {
					j++
				}
			}
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
			if depth == 0 {
				if ch != c {
					return -1
				}
				return j
			}
		}
	}
	return -1
}

// splitTop splits s at top-level commas.
func splitTop(s string) []string {
	var parts []string
	depth, last := 0, 0
	for j := 0; j < len(s); j++ {
		switch ch := s[j]; ch {
		case '\'', '"', '`':
			for j++; j < len(s) && s[j] != ch; j++ {
				if s[j] == '\\' {
					j++
				}
			}
		case '(', '[', '{':
			depth++
		case ')', ']', '}':
			depth--
		case ',':
			if depth == 0 {
				parts = append(parts, s[last:j])
				last = j + 1
			}
		}
	}
	return append(parts, s[last:])
}

// cellType: &go2v.Cell[T](p) parses for named types only (&T args fail)
// ([]T, map[K]V and fn types read as index expressions), and map values
// cannot be copied out of a cell.
func cellType(t string) bool {
	if t == "go_net.Error_" {
		return false // V's auto str of Cell[iface embedding IError] is invalid C
	}
	if t == "" || t[0] == '&' || strings.ContainsAny(t, "[(") || strings.HasPrefix(t, "map[") || strings.HasPrefix(t, "fn ") || strings.HasPrefix(t, "fn(") || strings.HasPrefix(t, "chan ") {
		return false
	}
	c := t[0]
	return c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z'
}

// bucketHot spreads calls of hot generic helpers over the bucketed copies
// in vlib go2v/buckets.v and go_reflect/buckets.v by a hash of the type
// arguments (V's markused cost is cubic per generic fn).
func bucketHot(src string) string {
	if !strings.Contains(src, "go2v.") && !strings.Contains(src, "go_reflect.") {
		return src
	}
	var out strings.Builder
	i := 0
	for i < len(src) {
		if strings.HasPrefix(src[i:], "//") {
			j := strings.IndexByte(src[i:], '\n')
			if j < 0 {
				j = len(src) - i
			}
			out.WriteString(src[i : i+j])
			i += j
			continue
		}
		if ch := src[i]; ch == '\'' || ch == '"' || ch == '`' {
			// string and rune literals stay as written (the self-hosted
			// transpiler's own hotNames table lives in string literals)
			j := i + 1
			for ; j < len(src) && src[j] != ch; j++ {
				if src[j] == '\\' {
					j++
				}
			}
			if j >= len(src) {
				j = len(src) - 1
			}
			out.WriteString(src[i : j+1])
			i = j + 1
			continue
		}
		n := hotCallAt(src, i)
		if n == "" {
			out.WriteByte(src[i])
			i++
			continue
		}
		open := i + len(n) - 1
		end := matchClose(src, open, '[', ']')
		if end < 0 {
			out.WriteString(n)
			i += len(n)
			continue
		}
		targs := src[open+1 : end]
		h := uint32(2166136261)
		for k := 0; k < len(targs); k++ {
			h = (h ^ uint32(targs[k])) * 16777619
		}
		out.WriteString(fmt.Sprintf("%s_b%d[", n[:len(n)-1], h%16))
		i = open + 1
	}
	return out.String()
}

var hotNames = []string{"go2v.unbox2[", "go2v.unref2[", "go2v.unbox_str[", "go2v.zero[", "go2v.cp[", "go2v.new_val[", "go_reflect.load[", "go_reflect.store["}

func hotCallAt(src string, i int) string {
	if src[i] != 'g' {
		return ""
	}
	if i > 0 {
		c := src[i-1]
		if c == '_' || c == '.' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' {
			return ""
		}
	}
	for _, n := range hotNames {
		if strings.HasPrefix(src[i:], n) {
			return n
		}
	}
	return ""
}
