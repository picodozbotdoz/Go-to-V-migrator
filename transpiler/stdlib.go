package transpiler

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strconv"
	"strings"
)

// stdValues maps stdlib package-level variables.
var stdValues = map[string]string{
	"os.Args":               "os.args",
	"strconv.IntSize":       "64", // V 0.5.3 int is 64-bit
	"os.Stdin":              "go2v.stdin_file()",
	"os.Interrupt":          "go2v.OsSignal(go_syscall.sigint)",
	"os.Kill":               "go2v.OsSignal(go_syscall.sigkill)",
	"os.Stdout":             "go2v.stdout_file()",
	"os.Stderr":             "go2v.stderr_file()",
	"os.ErrNotExist":        "go2v.err_not_exist",
	"io/fs.ErrNotExist":     "go2v.err_not_exist",
	"os.ErrClosed":          "go2v.err_closed",
	"io/fs.ErrClosed":       "go2v.err_closed",
	"net/http.NoBody":       "go_net_http.no_body()",
	"net.ErrClosed":         "go2v.err_closed",
	"os.ErrExist":           "go2v.err_exist",
	"io/fs.ErrExist":        "go2v.err_exist",
	"os.ErrInvalid":         "go2v.err_invalid",
	"io/fs.ErrInvalid":      "go2v.err_invalid",
	"os.ErrPermission":      "go2v.err_permission",
	"io/fs.ErrPermission":   "go2v.err_permission",
	"io/fs.SkipDir":         "go2v.err_skip_dir",
	"io/fs.SkipAll":         "go2v.err_skip_all",
	"path/filepath.SkipDir": "go2v.err_skip_dir",
	"path/filepath.SkipAll": "go2v.err_skip_all",
	// "crypto/rand.Reader": "go2v.crypto_rand_reader()",
}

// stdFuncs maps stdlib functions to V templates. $N is the N-th argument,
// $* all arguments. A leading "import:" list is not needed: modules are
// inferred from the template text.
var stdFuncs = map[string]string{
	"strings.Contains":                 "$0.contains($1)",
	"strings.ContainsRune":             "$0.contains(rune($1).str())",
	"strings.ContainsAny":              "$0.contains_any($1)",
	"strings.HasPrefix":                "$0.starts_with($1)",
	"strings.HasSuffix":                "$0.ends_with($1)",
	"strings.Index":                    "go2v_index($0, $1)",
	"strings.LastIndex":                "go2v_last_index($0, $1)",
	"strings.IndexByte":                "$0.index_u8($1)",
	"strings.IndexRune":                "go2v_index($0, rune($1).str())",
	"strings.Split":                    "go2v_split($0, $1)",
	"strings.SplitSeq":                 "go2v_split($0, $1)", // iter.Seq is lowered to []T
	"strings.FieldsSeq":                "$0.fields()",
	"strings.SplitN":                   "$0.split_nth($1, $2)",
	"strings.SplitAfterN":              "go2v.split_after_n($0, $1, $2)",
	"strings.Join":                     "$0.join($1)",
	"strings.Repeat":                   "$0.repeat($1)",
	"strings.ReplaceAll":               "$0.replace($1, $2)",
	"strings.ToUpper":                  "$0.to_upper()",
	"strings.ToLower":                  "$0.to_lower()",
	"strings.TrimSpace":                "$0.trim_space()",
	"strings.Trim":                     "$0.trim($1)",
	"strings.TrimLeft":                 "$0.trim_left($1)",
	"strings.TrimRight":                "$0.trim_right($1)",
	"strings.TrimPrefix":               "$0.trim_string_left($1)",
	"strings.TrimSuffix":               "$0.trim_string_right($1)",
	"strings.Fields":                   "$0.fields()",
	"strings.Count":                    "$0.count($1)",
	"strings.EqualFold":                "($0.to_lower() == $1.to_lower())",
	"strings.Title":                    "$0.title()",
	"strconv.Itoa":                     "$0.str()",
	"strconv.Atoi":                     "go2v.atoi($0)",
	"strconv.ParseInt":                 "go2v.parse_int($0, $1, $2)",
	"strconv.ParseFloat":               "strconv.atof64($0)",
	"strconv.ParseUint":                "go2v.parse_uint($0, $1, $2)",
	"strconv.Unquote":                  "go2v_unquote($0)",
	"strings.CutPrefix":                "go2v_cut_prefix($0, $1)",
	"strings.CutSuffix":                "go2v_cut_suffix($0, $1)",
	"strconv.FormatInt":                "go2v.format_int($0, $1)",
	"strconv.Quote":                    "go2v_quote($0)",
	"strconv.FormatBool":               "$0.str()",
	"math.Sqrt":                        "math.sqrt($0)",
	"math.Abs":                         "math.abs($0)",
	"math.Floor":                       "math.floor($0)",
	"math.Ceil":                        "math.ceil($0)",
	"math.Pow":                         "math.pow($0, $1)",
	"math.Max":                         "math.max($0, $1)",
	"math.Min":                         "math.min($0, $1)",
	"math.Mod":                         "math.fmod($0, $1)",
	"math.Round":                       "math.round($0)",
	"math.Trunc":                       "math.trunc($0)",
	"math.Log":                         "math.log($0)",
	"math.Exp":                         "math.exp($0)",
	"math.Sin":                         "math.sin($0)",
	"math.Cos":                         "math.cos($0)",
	"math.Inf":                         "math.inf($0)",
	"math.NaN":                         "math.nan()",
	"unsafe.String":                    "go2v.unsafe_string($0, int($1))",
	"unsafe.Slice":                     "go2v.unsafe_slice($0, int($1))",
	"unsafe.SliceData":                 "go2v.slice_data($0)",
	"unsafe.StringData":                "$0.str",
	"unsafe.Sizeof":                    "usize(sizeof($0))",
	"unsafe.Add":                       "voidptr(u64($0) + u64($1))",
	"math.IsNaN":                       "math.is_nan($0)",
	"math.IsInf":                       "math.is_inf($0, $1)",
	"math.Hypot":                       "math.hypot($0, $1)",
	"math.Ldexp":                       "math.ldexp($0, $1)",
	"math.Frexp":                       "math.frexp($0)",
	"math.Float64bits":                 "math.f64_bits($0)",
	"math.Float64frombits":             "math.f64_from_bits($0)",
	"math.Float32bits":                 "math.f32_bits($0)",
	"math.Float32frombits":             "math.f32_from_bits($0)",
	"math.Signbit":                     "math.signbit($0)",
	"math.Log2":                        "math.log2($0)",
	"strconv.AppendInt":                "go2v.append_int($0, $1, $2)",
	"strconv.UnquoteChar":              "go2v.unquote_char($0, $1)",
	"strings.NewReader":                "go2v.new_str_reader($0)",
	"strings.Compare":                  "go2v.str_compare($0, $1)",
	"bytes.NewBufferString":            "go2v.new_buffer_string($0)",
	"bytes.NewBuffer":                  "go2v.new_buffer($0)",
	"strings.LastIndexAny":             "go2v.last_index_any($0, $1)",
	"sort.Search":                      "go2v.search($0, $1)",
	"sort.SearchStrings":               "go2v.search_sorted($0, $1)",
	"sort.SearchInts":                  "go2v.search_sorted($0, $1)",
	"sort.SearchFloat64s":              "go2v.search_sorted($0, $1)",
	"strings.Clone":                    "$0.clone()",
	"strings.ToValidUTF8":              "go2v.to_valid_utf8($0, $1)",
	"os.IsPathSeparator":               "($0 == u8(47))",
	"os.DirFS":                         "go2v.EmbedFS{root: $0}",
	"os.Truncate":                      "os.truncate($0, u64($1))",
	"os.Chtimes":                       "os.utime($0, $1.unix(), $2.unix())",
	"io/fs.ValidPath":                  "go2v.fs_valid_path($0)",
	"io/fs.Glob":                       "$0.glob($1)",
	"sort.Find":                        "go2v.sort_find($0, $1)",
	"unicode.IsGraphic":                "go2v.is_graphic($0)",
	"runtime.Caller":                   "go2v.caller($0)",
	"runtime.Version":                  "'go1.25-go2v'",
	"log.New":                          "go_io.log_new($0, $1, $2)",
	"net/http/httputil.DumpRequestOut": "go2v.http_dump_unsupported()",
	"net/http/httputil.DumpRequest":    "go2v.http_dump_unsupported()",
	"net/http/httputil.DumpResponse":   "go2v.http_dump_unsupported()",
	"fmt.Sscanf":                       "go2v.scan_unsupported()",
	"encoding/xml.Unmarshal":           "go2v.xml_unsupported()",
	"encoding/xml.Marshal":             "go2v.xml_marshal_unsupported()",
	"fmt.Sscan":                        "go2v.scan_unsupported()",
	"fmt.Sscanln":                      "go2v.scan_unsupported()",
	"runtime.Stack":                    "go2v.runtime_stack($0, $1)",
	"runtime.Callers":                  "go2v.callers($0, $1)",
	"runtime.CallersFrames":            "go2v.callers_frames($0)",
	"maps.Equal":                       "go2v.maps_equal($0, $1)",
	"runtime.KeepAlive":                "go2v.keep_alive($0)",
	"runtime.Goexit":                   "go2v.goexit()",
	"runtime.GOMAXPROCS":               "go2v.gomaxprocs($0)",
	"runtime.NumCPU":                   "go2v.num_cpu()",
	"runtime.SetFinalizer":             "go2v.set_finalizer()",
	"runtime/debug.ReadBuildInfo":      "go2v.read_build_info()",
	"runtime.FuncForPC":                "go2v.func_for_pc($0)",
	"runtime.AddCleanup":               "go2v.add_cleanup()",
	"runtime.LockOSThread":             "go2v.lock_os_thread()",
	"runtime.Gosched":                  "go2v.gosched()",
	"os.Getpagesize":                   "go2v.getpagesize()",
	"runtime.UnlockOSThread":           "go2v.lock_os_thread()",
	"math/rand.Intn":                   "go2v.rand_intn($0)",
	//	"crypto/rand.Read":                     "go2v.crypto_rand_read($0)",
	"math/rand.Int63n":                     "i64(go2v.rand_intn(int($0)))",
	"math/rand.Int":                        "go2v.rand_int()",
	"math/rand.Int63":                      "go2v.rand_int63()",
	"math/rand.Float64":                    "go2v.rand_f64()",
	"math/rand/v2.IntN":                    "go2v.rand_intn($0)",
	"math/rand/v2.Uint64":                  "go2v.rand_u64()",
	"math/rand.Uint64":                     "go2v.rand_u64()",
	"math/rand/v2.Float64":                 "go2v.rand_f64()",
	"os.Getwd":                             "go2v.getwd()",
	"os.Environ":                           "go2v.environ()",
	"os.Expand":                            "go2v.os_expand($0, $1)",
	"os.ExpandEnv":                         "go2v.os_expand($0, os.getenv)",
	"runtime/debug.Stack":                  "go2v.debug_stack()",
	"runtime/debug.PrintStack":             "print_backtrace()",
	"os.Open":                              "go2v.os_open($0)",
	"os.Create":                            "go2v.os_create($0)",
	"os.OpenFile":                          "go2v.os_open_file($0, $1, u32($2))",
	"os.CreateTemp":                        "go2v.os_create_temp($0, $1)",
	"os.Getpid":                            "go2v.getpid()",
	"os.FindProcess":                       "go2v.find_process($0)",
	"os.Rename":                            "go2v.os_rename($0, $1)",
	"os.Chmod":                             "os.chmod($0, int($1))",
	"os.Executable":                        "go2v.os_executable()",
	"os.UserHomeDir":                       "go2v.user_home_dir()",
	"os.UserCacheDir":                      "go2v.user_cache_dir()",
	"os.UserConfigDir":                     "go2v.user_config_dir()",
	"maps.Keys":                            "$0.keys()", // iter.Seq lowered to an array
	"maps.Values":                          "$0.values()",
	"crypto/subtle.ConstantTimeCompare":    "go2v.constant_time_compare($0, $1)",
	"maps.Copy":                            "go2v.maps_copy(mut $0, $1)",
	"maps.Clone":                           "$0.clone()",
	"os.Exit":                              "exit($0)",
	"os.Getenv":                            "os.getenv($0)",
	"fmt.FormatString":                     "go2v.fmt_format_string($0, $1)",
	"runtime/debug.SetCrashOutput":         "go2v.set_crash_output($0, $1)",
	"os/user.Current":                      "go2v.os_user_current()",
	"os.Pipe":                              "go2v.os_pipe()",
	"os.NewFile":                           "go2v.os_new_file($0, $1)",
	"os.SameFile":                          "go2v.os_same_file($0, $1)",
	"os.ReadFile":                          "go2v.os_read_file($0)",
	"os.WriteFile":                         "go2v.write_file($0, $1, u32($2))",
	"os.MkdirAll":                          "go2v.mkdir_all($0, u32($1))",
	"os.Mkdir":                             "go2v.mkdir($0, u32($1))",
	"os.Chdir":                             "os.chdir($0)",
	"os.Remove":                            "os.rm($0)",
	"os.Stat":                              "go2v.os_stat($0)",
	"os.Lstat":                             "go2v.os_lstat($0)",
	"os.TempDir":                           "os.temp_dir()",
	"os.ReadDir":                           "go2v.os_read_dir($0)",
	"os.LookupEnv":                         "go2v.lookup_env($0)",
	"os.Setenv":                            "go2v.setenv($0, $1)",
	"os.Unsetenv":                          "go2v.unsetenv($0)",
	"os.MkdirTemp":                         "go2v.mkdir_temp($0, $1)",
	"os.RemoveAll":                         "os.rmdir_all($0)",
	"os.IsNotExist":                        "go2v.is_not_exist($0)",
	"os.IsPermission":                      "go2v.is_permission($0)",
	"os.OpenRoot":                          "go2v.open_root($0)",
	"os.IsExist":                           "go2v.is_exist($0)",
	"strconv.ParseBool":                    "go2v.parse_bool($0)",
	"strings.Map":                          "go2v.str_map($0, $1)",
	"strings.TrimFunc":                     "go2v.str_trim_func($0, $1)",
	"strings.TrimLeftFunc":                 "go2v.str_trim_left_func($0, $1)",
	"strings.TrimRightFunc":                "go2v.str_trim_right_func($0, $1)",
	"strings.FieldsFunc":                   "go2v.str_fields_func($0, $1)",
	"strings.IndexFunc":                    "go2v.str_index_func($0, $1)",
	"strings.LastIndexFunc":                "go2v.str_last_index_func($0, $1)",
	"strings.ContainsFunc":                 "(go2v.str_index_func($0, $1) >= 0)",
	"strings.IndexAny":                     "go2v.str_index_any($0, $1)",
	"strings.SplitAfter":                   "go2v.str_split_after($0, $1)",
	"strings.ToTitle":                      "$0.to_upper()",
	"strings.Replace":                      "go2v.str_replace_n($0, $1, $2, $3)",
	"strings.LastIndexByte":                "go2v.last_index_any($0, u8($1).ascii_str())",
	"path.Base":                            "go2v_path_base($0)",
	"strings.NewReplacer":                  "go2v.new_replacer($*)",
	"errors.New":                           "error($0)",
	"sort.Ints":                            "$0.sort()",
	"sort.Strings":                         "$0.sort()",
	"sort.Float64s":                        "$0.sort()",
	"unicode.IsUpper":                      "go2v_is_upper($0)",
	"unicode.IsLower":                      "go2v_is_lower($0)",
	"unicode.IsDigit":                      "($0 >= `0` && $0 <= `9`)",
	"unicode.IsSpace":                      "($0 == ` ` || $0 == `\\t` || $0 == `\\n` || $0 == `\\r` || $0 == `\\v` || $0 == `\\f`)",
	"unicode.IsLetter":                     "go2v_is_letter($0)",
	"unicode.ToUpper":                      "go2v_to_upper_rune($0)",
	"unicode.ToLower":                      "go2v_to_lower_rune($0)",
	"utf8.RuneCountInString":               "$0.runes().len",
	"unicode/utf8.RuneCountInString":       "$0.runes().len",
	"internal/bytealg.IndexByteString":     "$0.index_u8($1)",
	"internal/bytealg.LastIndexByteString": "$0.last_index_u8($1)",
}

var stdHelpers = map[string]string{
	"go2v_cut_prefix":    "fn go2v_cut_prefix(s string, p string) (string, bool) {\n\tif s.starts_with(p) {\n\t\treturn s[p.len..], true\n\t}\n\treturn s, false\n}\n",
	"go2v_cut_suffix":    "fn go2v_cut_suffix(s string, p string) (string, bool) {\n\tif s.ends_with(p) {\n\t\treturn s[..s.len - p.len], true\n\t}\n\treturn s, false\n}\n",
	"go2v_unquote":       go2vUnquote,
	"go2v_index":         "fn go2v_index(s string, sub string) int {\n\treturn s.index(sub) or { -1 }\n}\n",
	"go2v_last_index":    "fn go2v_last_index(s string, sub string) int {\n\treturn s.last_index(sub) or { -1 }\n}\n",
	"go2v_err_is":        "fn go2v_err_is(e IError, target IError) bool {\n\tif e is none || target is none {\n\t\treturn e is none && target is none\n\t}\n\treturn e.msg() == target.msg()\n}\n",
	"go2v_put_u32_be":    "fn go2v_put_u32_be(b []u8, v u32) {\n\tmut r := unsafe { b }\n\tr[0] = u8(v >> 24)\n\tr[1] = u8(v >> 16)\n\tr[2] = u8(v >> 8)\n\tr[3] = u8(v)\n}\n",
	"go2v_put_u64_be":    "fn go2v_put_u64_be(b []u8, v u64) {\n\tmut r := unsafe { b }\n\tr[0] = u8(v >> 56)\n\tr[1] = u8(v >> 48)\n\tr[2] = u8(v >> 40)\n\tr[3] = u8(v >> 32)\n\tr[4] = u8(v >> 24)\n\tr[5] = u8(v >> 16)\n\tr[6] = u8(v >> 8)\n\tr[7] = u8(v)\n}\n",
	"go2v_put_u32_le":    "fn go2v_put_u32_le(b []u8, v u32) {\n\tmut r := unsafe { b }\n\tr[0] = u8(v)\n\tr[1] = u8(v >> 8)\n\tr[2] = u8(v >> 16)\n\tr[3] = u8(v >> 24)\n}\n",
	"go2v_put_u64_le":    "fn go2v_put_u64_le(b []u8, v u64) {\n\tmut r := unsafe { b }\n\tr[0] = u8(v)\n\tr[1] = u8(v >> 8)\n\tr[2] = u8(v >> 16)\n\tr[3] = u8(v >> 24)\n\tr[4] = u8(v >> 32)\n\tr[5] = u8(v >> 40)\n\tr[6] = u8(v >> 48)\n\tr[7] = u8(v >> 56)\n}\n",
	"go2v_split":         "fn go2v_split(s string, sep string) []string {\n\tif sep == '' {\n\t\treturn s.runes().map(it.str())\n\t}\n\treturn s.split(sep)\n}\n",
	"go2v_is_upper":      "fn go2v_is_upper(r rune) bool {\n\ts := r.str()\n\treturn s.to_lower() != s\n}\n",
	"go2v_is_lower":      "fn go2v_is_lower(r rune) bool {\n\ts := r.str()\n\treturn s.to_upper() != s\n}\n",
	"go2v_is_letter":     "fn go2v_is_letter(r rune) bool {\n\ts := r.str()\n\treturn s.to_upper() != s.to_lower() || (r >= `a` && r <= `z`) || (r >= `A` && r <= `Z`)\n}\n",
	"go2v_to_upper_rune": "fn go2v_to_upper_rune(r rune) rune {\n\treturn r.str().to_upper().runes()[0]\n}\n",
	"go2v_to_lower_rune": "fn go2v_to_lower_rune(r rune) rune {\n\treturn r.str().to_lower().runes()[0]\n}\n",
	// go2v_path_base is path.Base on slash paths.
	"go2v_path_base": "fn go2v_path_base(p string) string {\n\tif p == '' {\n\t\treturn '.'\n\t}\n\tmut s := p\n\tfor s.len > 0 && s[s.len - 1] == `/` {\n\t\ts = s[..s.len - 1]\n\t}\n\tif s == '' {\n\t\treturn '/'\n\t}\n\tif x := s.last_index('/') {\n\t\treturn s[x + 1..]\n\t}\n\treturn s\n}\n",
}

// stdCall translates calls into stdlib packages.
func (t *pkgT) stdCall(path, name string, c *ast.CallExpr) (string, bool) {
	key := path + "." + name
	if path == jsonPkg {
		if s, ok := t.jsonCall(name, c); ok {
			return s, true
		}
	}
	if s, ok := t.errStdCall(key, c); ok {
		return s, true
	}
	if key == "unsafe.Sizeof" && len(c.Args) == 1 {
		if _, lit := ast.Unparen(c.Args[0]).(*ast.CompositeLit); lit {
			// unsafe.Sizeof(T{}): V's sizeof takes the type
			return "usize(sizeof(" + t.vType(t.typeOf(c.Args[0])) + "))", true
		}
	}
	if key == "strconv.FormatComplex" {
		// V has no complex numbers (go2v keeps the real part)
		t.imports["go_strconv"] = true
		return "go_strconv.format_float(f64(" + t.expr(c.Args[0]) + "), " + t.expr(c.Args[1]) + ", " + t.expr(c.Args[2]) + ", 64)", true
	}
	if t.isTranslated(path) {
		return "", false
	}
	switch key {
	case "reflect.TypeOf":
		if cv, ok := ast.Unparen(c.Args[0]).(*ast.CallExpr); ok && len(cv.Args) == 1 && t.info.Types[cv.Args[0]].IsNil() {
			// reflect.TypeOf((*T)(nil)): V boxes a nil &T into an interface
			// as T (and T may be a type parameter): build the pointer type
			if pt, ok := t.typeOf(cv).(*types.Pointer); ok && t.info.Types[cv.Fun].IsType() {
				if _, isTP := pt.Elem().(*types.TypeParam); isTP || !types.IsInterface(pt.Elem()) || isEmptyIface(pt.Elem()) || isErrorType(pt.Elem()) {
					t.imports["go_reflect"] = true
					return "go_reflect.pointer_to(go_reflect.type_of_idx(" + t.fieldIdx(pt.Elem()) + "))", true
				}
			}
		}
		if st := t.typeOf(c.Args[0]); st != nil && !types.IsInterface(st) && t.reflectable(st) {
			if _, isNil := st.(*types.Basic); !isNil || st.(*types.Basic).Kind() != types.UntypedNil {
				return t.reflectStaticType(types.Default(st)), true
			}
		}
	case "maps.Clone":
		if _, pm := t.isPMap(t.typeOf(c.Args[0])); pm {
			t.imports["go2v"] = true
			return "go2v.pmap_clone(" + t.expr(c.Args[0]) + ")", true
		}
		if tp, ok := t.typeOf(c.Args[0]).(*types.TypeParam); ok {
			if mt := tpMapCore(tp); mt != nil {
				t.imports["go2v"] = true
				return "go2v.map_clone_t[" + t.vType(tp) + "](" + t.expr(c.Args[0]) + ")", true
			}
		}
	case "maps.Copy":
		if _, pm := t.isPMap(t.typeOf(c.Args[0])); pm {
			if _, pm2 := t.isPMap(t.typeOf(c.Args[1])); pm2 {
				t.imports["go2v"] = true
				return "go2v.pmap_copy(mut " + t.expr(c.Args[0]) + ", " + t.expr(c.Args[1]) + ")", true
			}
		}
	case "reflect.ValueOf":
		// &x of a non-struct: V boxes a pointer to an interface or basic
		// as the pointee's type, losing *T: build the pointer Value
		// explicitly
		if u, ok := ast.Unparen(c.Args[0]).(*ast.UnaryExpr); ok && u.Op == token.AND {
			it := t.typeOf(u.X)
			_, isTP := it.(*types.TypeParam)
			_, isSt := it.Underlying().(*types.Struct)
			if it != nil && !isSt && (isTP || t.reflectable(it)) {
				return "go_reflect.new_at(" + t.reflectStaticType(it) + ", unsafe { voidptr(&" + t.expr(u.X) + ") })", true
			}
		}
	case "fmt.Println":
		return "println(" + t.sprintC(c, c.Args, true) + ")", true
	case "fmt.Print":
		return "print(" + t.sprintC(c, c.Args, false) + ")", true
	case "fmt.Printf":
		return "print(" + t.sprintf(c, c.Args[0], c.Args[1:]) + ")", true
	case "fmt.Sprintf":
		return t.sprintf(c, c.Args[0], c.Args[1:]), true
	case "fmt.Appendf":
		t.imports["go2v"] = true
		return "go2v.append_str(" + t.valueExpr(c.Args[0], types.NewSlice(types.Typ[types.Byte]), false) + ", " + t.sprintf(c, c.Args[1], c.Args[2:]) + ")", true
	case "fmt.Append":
		t.imports["go2v"] = true
		return "go2v.append_str(" + t.valueExpr(c.Args[0], types.NewSlice(types.Typ[types.Byte]), false) + ", " + t.sprintC(c, c.Args[1:], false) + ")", true
	case "fmt.Appendln":
		t.imports["go2v"] = true
		return "go2v.append_str(" + t.valueExpr(c.Args[0], types.NewSlice(types.Typ[types.Byte]), false) + ", " + t.sprintC(c, c.Args[1:], true) + " + '\\n')", true
	case "log.Printf", "log.Fatalf", "log.Panicf":
		return t.logCall(key, t.sprintf(c, c.Args[0], c.Args[1:])), true
	case "log.Println", "log.Fatalln", "log.Panicln":
		return t.logCall(key, t.sprintC(c, c.Args, true)), true
	case "log.Print", "log.Fatal", "log.Panic":
		return t.logCall(key, t.sprintC(c, c.Args, false)), true
	case "fmt.Sprint":
		return t.sprintC(c, c.Args, false), true
	case "fmt.Sprintln":
		return t.sprintC(c, c.Args, true) + " + '\\n'", true
	case "fmt.Errorf":
		// %w builds a traversal-capable wrapper (errs8_wrapchain); dynamic
		// formats and %-verb-less formats keep the plain error(...) shape
		if wa := t.errorfWrapArgs(c); len(wa) > 0 {
			msg := t.sprintf(c, c.Args[0], c.Args[1:])
			if len(wa) == 1 {
				t.addHelper("go2v_wrap_err1", go2vWrapErr1Helper)
				return "go2v_wrap_err1(" + msg + ", " + t.valueExpr(c.Args[1+wa[0]], errNamedType, false) + ")", true
			}
			t.addHelper("go2v_wrap_err", go2vWrapErrHelper)
			var parts []string
			for _, ai := range wa {
				parts = append(parts, t.valueExpr(c.Args[1+ai], errNamedType, false))
			}
			return "go2v_wrap_err(" + msg + ", [" + strings.Join(parts, ", ") + "])", true
		}
		return "error(" + t.sprintf(c, c.Args[0], c.Args[1:]) + ")", true
	case "fmt.Fprintf", "fmt.Fprintln", "fmt.Fprint":
		w := types.ExprString(c.Args[0])
		var s string
		switch key {
		case "fmt.Fprintf":
			s = t.sprintf(c, c.Args[1], c.Args[2:])
		case "fmt.Fprintln":
			s = t.sprintC(c, c.Args[1:], true) + " + '\\n'"
		default:
			s = t.sprintC(c, c.Args[1:], false)
		}
		switch w {
		case "os.Stdout":
			return "print(" + s + ")", true
		case "os.Stderr":
			return "eprint(" + s + ")", true
		}
		if wt := t.typeOf(c.Args[0]); wt != nil {
			if named, ok := derefType(wt).(*types.Named); ok && named.Obj().Pkg() != nil {
				switch named.Obj().Pkg().Path() + "." + named.Obj().Name() {
				case "strings.Builder", "bytes.Buffer":
					target := c.Args[0]
					if u, ok := ast.Unparen(target).(*ast.UnaryExpr); ok && u.Op == token.AND {
						target = u.X
					}
					tv := t.expr(target)
					if _, isCall := ast.Unparen(target).(*ast.CallExpr); isCall {
						// a temporary (bytes.NewBuffer(b)): V needs a mut variable
						tmp := t.tmp("wb")
						t.pre = append(t.pre, "mut "+tmp+" := "+tv)
						tv = tmp
					}
					return tv + ".write_string(" + s + ")", true
				}
			}
		}
		if path := t.promotedBuilderPath(t.typeOf(c.Args[0])); path != "" {
			// Write promoted from an embedded strings.Builder
			w0 := c.Args[0]
			if u, ok := ast.Unparen(w0).(*ast.UnaryExpr); ok && u.Op == token.AND {
				w0 = u.X
			}
			return t.expr(w0) + path + ".write_string(" + s + ")", true
		}
		// any other io.Writer (an *os.File, a shim or translated type, an
		// interface value): call its Write
		if _, isCall := ast.Unparen(c.Args[0]).(*ast.CallExpr); isCall {
			// a call result cannot be a mut receiver: write via a local
			t.imports["go2v"] = true
			return "go2v.fwrite(" + t.expr(c.Args[0]) + ", (" + s + ").bytes())", true
		}
		w0 := c.Args[0]
		if u, ok := ast.Unparen(w0).(*ast.UnaryExpr); ok && u.Op == token.AND {
			w0 = u.X // Fprintf(&b, ...): V auto-references the receiver
		}
		return t.expr(w0) + ".write((" + s + ").bytes()) or { 0 }", true
	case "errors.AsType":
		if tu, ok := t.typeOf(c).(*types.Tuple); ok && tu.Len() == 2 {
			if n, ok := tu.At(0).Type().(*types.Named); ok && t.needsErrBox(n) {
				if box, ok := t.errBoxOf(n); ok {
					t.imports["go_errors"] = true
					return "go_errors.as_type_box[" + box + ", " + t.vType(n) + "](" + t.expr(c.Args[0]) + ")", true
				}
			}
		}
	case "maps.Equal":
		if _, pm := t.isPMap(t.typeOf(c.Args[0])); pm {
			t.imports["go2v"] = true
			return "go2v.pmaps_equal(" + t.expr(c.Args[0]) + ", " + t.expr(c.Args[1]) + ")", true
		}
	case "slices.Contains", "slices.Index":
		// identity semantics for pointers and interfaces (V == compares pointees)
		st, _ := t.typeOf(c.Args[0]).Underlying().(*types.Slice)
		if st != nil {
			_, isPtr := st.Elem().Underlying().(*types.Pointer)
			isIface := types.IsInterface(st.Elem()) && !isErrorType(st.Elem())
			if isPtr || isIface {
				ev := t.vType(st.Elem())
				h := "go2v_slices_index_" + mangle(ev)
				eq := "voidptr(x) == voidptr(v)"
				if isIface {
					eq = t.ifaceEqHelper(st.Elem()) + "(x, v)"
				}
				t.addHelper(h, "fn "+h+"(s []"+ev+", v "+ev+") int {\n\tfor i, x in s {\n\t\tif "+eq+" {\n\t\t\treturn i\n\t\t}\n\t}\n\treturn -1\n}\n")
				call := h + "(" + t.expr(c.Args[0]) + ", " + t.valueExpr(c.Args[1], st.Elem(), false) + ")"
				if name == "Contains" {
					return "(" + call + " >= 0)", true
				}
				return call, true
			}
		}
	case "slices.Grow":
		// V has no capacity: grow extends the slice length. The follow-up
		// X[len(X):][:n] and X[:len(X)+n] idiom slices render as views of
		// the appended cells (see SliceExpr lowering).
		if st, ok := t.typeOf(c.Args[0]).Underlying().(*types.Slice); ok {
			elem := t.vType(st.Elem())
			t.addHelper("grow_"+mangle(elem), fmt.Sprintf("fn go2v_grow_%s(mut s []%s, n int) []%s {\n\tif n > 0 {\n\t\ts << []%s{len: n}\n\t}\n\treturn s\n}\n", mangle(elem), elem, elem, elem))
			return "go2v_grow_" + mangle(elem) + "(mut " + t.expr(c.Args[0]) + ", " + t.expr(c.Args[1]) + ")", true
		}
	case "sort.Sort", "sort.Stable":
		if ic, ok := ast.Unparen(c.Args[0]).(*ast.CallExpr); ok && len(ic.Args) == 1 {
			if fn := calleeFunc(t.info, ic); fn != nil && fn.Pkg() != nil && fn.Pkg().Path() == "sort" && fn.Name() == "Reverse" {
				// sort.Sort(sort.Reverse(x)): insertion sort with swapped less
				t.addHelper("sortsortrev", "fn go2v_sort_sort_rev[T](mut x T) {\n\tn := x.len()\n\tfor i in 1 .. n {\n\t\tfor j := i; j > 0 && x.less(j - 1, j); j-- {\n\t\t\tx.swap(j, j - 1)\n\t\t}\n\t}\n}\n")
				a := t.expr(ic.Args[0])
				if n, ok := types.Unalias(t.typeOf(ic.Args[0])).(*types.Named); ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "sort" {
					switch n.Obj().Name() {
					case "StringSlice", "IntSlice", "Float64Slice":
						// plain V arrays: sort descending in place
						tmp := t.tmp("rev")
						t.pre = append(t.pre, "mut "+tmp+" := unsafe { "+a+" }")
						return tmp + ".sort(a > b)", true
					}
				}
				tmp := t.tmp("rev")
				t.pre = append(t.pre, "mut "+tmp+" := "+a)
				return "go2v_sort_sort_rev(mut " + tmp + ")", true
			}
		}
		t.addHelper("sortsort", "fn go2v_sort_sort[T](mut x T) {\n\tn := x.len()\n\tfor i in 1 .. n {\n\t\tfor j := i; j > 0 && x.less(j, j - 1); j-- {\n\t\t\tx.swap(j, j - 1)\n\t\t}\n\t}\n}\n")
		switch ast.Unparen(c.Args[0]).(type) {
		case *ast.CompositeLit, *ast.CallExpr:
			// V passes only variables as mut; the value shares its data anyway
			t.addHelper("sortsortval", "fn go2v_sort_sort_val[T](x T) {\n\tmut y := x\n\tgo2v_sort_sort(mut y)\n}\n")
			return "go2v_sort_sort_val(" + t.expr(c.Args[0]) + ")", true
		}
		return "go2v_sort_sort(mut " + t.expr(c.Args[0]) + ")", true
	case "strings.Replace":
		if n, ok := constInt(t.info.Types[c.Args[3]]); ok && n < 0 {
			return t.expr(c.Args[0]) + ".replace(" + t.expr(c.Args[1]) + ", " + t.expr(c.Args[2]) + ")", true
		} else if ok && n == 1 {
			return t.expr(c.Args[0]) + ".replace_once(" + t.expr(c.Args[1]) + ", " + t.expr(c.Args[2]) + ")", true
		}
	case "strings.NewReplacer":
		if c.Ellipsis.IsValid() && len(c.Args) == 1 {
			t.imports["go2v"] = true
			return "go2v.new_replacer(..." + t.expr(c.Args[0]) + ")", true
		}
	case "sort.IsSorted":
		if n, ok := types.Unalias(t.typeOf(c.Args[0])).(*types.Named); ok && n.Obj().Pkg() != nil && n.Obj().Pkg().Path() == "sort" {
			switch n.Obj().Name() {
			case "StringSlice", "IntSlice", "Float64Slice":
				t.addHelper("arrissorted", "fn go2v_arr_is_sorted[T](a []T) bool {\n\tfor i := a.len - 1; i > 0; i-- {\n\t\tif a[i] < a[i - 1] {\n\t\t\treturn false\n\t\t}\n\t}\n\treturn true\n}\n")
				return "go2v_arr_is_sorted(" + t.expr(c.Args[0]) + ")", true
			}
		}
		t.addHelper("sortissorted", "fn go2v_sort_is_sorted[T](x T) bool {\n\tfor i := x.len() - 1; i > 0; i-- {\n\t\tif x.less(i, i - 1) {\n\t\t\treturn false\n\t\t}\n\t}\n\treturn true\n}\n")
		return "go2v_sort_is_sorted(" + t.expr(c.Args[0]) + ")", true
	case "sort.SliceIsSorted":
		t.addHelper("sliceissorted", "fn go2v_slice_is_sorted(n int, less fn (int, int) bool) bool {\n\tfor i := n - 1; i > 0; i-- {\n\t\tif less(i, i - 1) {\n\t\t\treturn false\n\t\t}\n\t}\n\treturn true\n}\n")
		return "go2v_slice_is_sorted(" + t.expr(c.Args[0]) + ".len, " + t.expr(c.Args[1]) + ")", true
	case "sort.Slice", "sort.SliceStable":
		st := t.typeOf(c.Args[0]).Underlying().(*types.Slice)
		elem := t.vType(st.Elem())
		tps := ""
		if hasTypeParam(st.Elem()) {
			tps = "[" + strings.Join(typeParamNames(st.Elem()), ", ") + "]"
		}
		t.addHelper("sortslice_"+elem, fmt.Sprintf(`fn go2v_sort_slice_%s%s(mut s []%s, less fn (int, int) bool) {
	// insertion sort driven by index comparisons (stable)
	for i in 1 .. s.len {
		mut j := i
		for j > 0 && less(j, j - 1) {
			s[j], s[j - 1] = s[j - 1], s[j]
			j--
		}
	}
}
`, mangle(elem), tps, elem))
		return "go2v_sort_slice_" + mangle(elem) + "(mut " + t.expr(c.Args[0]) + ", " + t.expr(c.Args[1]) + ")", true
	case "strings.Cut":
		t.addHelper("cut", "fn go2v_cut(s string, sep string) (string, string, bool) {\n\tif i := s.index(sep) {\n\t\treturn s[..i], s[i + sep.len..], true\n\t}\n\treturn s, '', false\n}\n")
		return "go2v_cut(" + t.expr(c.Args[0]) + ", " + t.expr(c.Args[1]) + ")", true
	case "strconv.Quote":
		t.ensureQuoteHelper()
	case "fmt.Scanln", "fmt.Scan":
		// fmt.Scanln(&s, &n): split one stdin line into the targets
		var tgts []string
		for _, a := range c.Args {
			u, ok := ast.Unparen(a).(*ast.UnaryExpr)
			if !ok || u.Op != token.AND {
				tgts = nil
				break
			}
			switch b, _ := t.typeOf(u.X).Underlying().(*types.Basic); {
			case b != nil && b.Info()&types.IsString != 0:
				tgts = append(tgts, t.expr(u.X)+" = %s or { '' }")
			case b != nil && b.Info()&types.IsInteger != 0:
				tgts = append(tgts, t.expr(u.X)+" = "+t.vType(t.typeOf(u.X))+"((%s or { '0' }).i64())")
			default:
				tgts = nil
			}
			if tgts == nil {
				break
			}
		}
		if tgts != nil {
			t.imports["go2v"] = true
			w := t.tmp("scw")
			t.pre = append(t.pre, w+" := go2v.scan_words()")
			for i, tg := range tgts {
				t.pre = append(t.pre, fmt.Sprintf(tg, fmt.Sprintf("%s[%d]", w, i)))
			}
			return "go2v.scan_n(" + w + ", " + strconv.Itoa(len(tgts)) + ")", true
		}
	case "fmt.Fscanln":
		// fmt.Fscanln(r, &s...): string targets only
		var ps []string
		for _, a := range c.Args[1:] {
			u, ok := ast.Unparen(a).(*ast.UnaryExpr)
			if !ok || u.Op != token.AND || !isStringBasic(t.typeOf(u.X)) {
				ps = nil
				break
			}
			ps = append(ps, "&"+t.expr(u.X))
		}
		if ps != nil {
			t.imports["go2v"] = true
			return "go2v.fscanln_strs(" + t.expr(c.Args[0]) + ", " + strings.Join(ps, ", ") + ")", true
		}
	case "io/fs.WalkDir":
		if isEmbedFSType(t.typeOf(c.Args[0])) {
			return "(" + t.expr(c.Args[0]) + ").walk_dir(" + t.expr(c.Args[1]) + ", " + t.expr(c.Args[2]) + ")", true
		}
	case "io/fs.Stat", "io/fs.ReadFile", "io/fs.ReadDir":
		// go:embed: route through the generated Go2vEmbedFS methods; the
		// first argument is the embed.FS value itself, so no fs.FS interface
		// conversion is rendered.
		var m string
		switch key {
		case "io/fs.Stat":
			m = "stat"
		case "io/fs.ReadFile":
			m = "read_file"
		default:
			m = "read_dir"
		}
		return "(" + t.expr(c.Args[0]) + ")." + m + "(" + t.expr(c.Args[1]) + ")", true
	case "strconv.FormatFloat":
		t.ensureFloatHelper()
		if b, ok := t.info.Types[c.Args[1]].Value, true; ok && b != nil {
			vi, _ := constant.Int64Val(constant.ToInt(b))
			verb := rune(vi)
			prec, _ := constInt(t.info.Types[c.Args[2]])
			x := "f64(" + t.expr(c.Args[0]) + ")"
			switch {
			case verb == 'f' && prec >= 0:
				return fmt.Sprintf("'${%s:.%df}'", x, prec), true
			case verb == 'g' && prec < 0:
				return "go2v_fmt_f64(" + x + ")", true
			}
		}
	}
	if (key == "maps.Keys" || key == "maps.Values") && len(c.Args) == 1 {
		if _, pm := t.isPMap(t.typeOf(c.Args[0])); pm {
			// synthesized PMap (map stored inside another map)
			if key == "maps.Keys" {
				return t.expr(c.Args[0]) + ".key_list()", true
			}
			return t.expr(c.Args[0]) + ".rvals().values()", true
		}
	}
	tmpl, ok := stdFuncs[key]
	if !ok {
		if t.isMapped(path) {
			t.warn(c, "unmapped stdlib function %s", key)
		}
		return "", false
	}
	sig, _ := t.info.Types[c.Fun].Type.(*types.Signature)
	// Only render arguments the template references: unused Go parameters
	// (e.g. os.FileMode perms, an alias of fs.FileMode) would otherwise
	// render a type from the unmapped fs package.
	maxRef := len(c.Args) - 1
	if !strings.Contains(tmpl, "$*") {
		for i := len(c.Args) - 1; i >= 0; i-- {
			if strings.Contains(tmpl, fmt.Sprintf("$%d", i)) {
				maxRef = i
				break
			}
		}
	}
	var args []string
	for i, a := range c.Args {
		if i > maxRef {
			break
		}
		var pt types.Type
		if sig != nil {
			n := sig.Params().Len()
			if sig.Variadic() && i >= n-1 {
				pt = sig.Params().At(n - 1).Type().(*types.Slice).Elem()
			} else if i < n {
				pt = sig.Params().At(i).Type()
			}
		}
		args = append(args, t.valueExpr(a, pt, false))
	}
	return t.applyTemplate(tmpl, args), true
}

// applyTemplate fills a std→V rewrite template. Substitution is single-pass
// over the template text: argument text may itself contain "$0" or "$*"
// (self-hosted code renders go2v's own templates) and must never be
// re-substituted.
func (t *pkgT) applyTemplate(tmpl string, args []string) string {
	wrap := func(a string) string {
		if atom(a) != a && !(strings.HasPrefix(a, "'") && strings.HasSuffix(a, "'") && !strings.Contains(a[1:len(a)-1], "'")) {
			a = "(" + a + ")"
		}
		return a
	}
	var b strings.Builder
	for i := 0; i < len(tmpl); i++ {
		if tmpl[i] != '$' || i+1 >= len(tmpl) {
			b.WriteByte(tmpl[i])
			continue
		}
		rest := tmpl[i+1:]
		switch {
		case rest[0] == '*':
			b.WriteString(strings.Join(args, ", "))
			i++
		case rest[0] >= '0' && rest[0] <= '9':
			j := 0
			for j < len(rest) && rest[j] >= '0' && rest[j] <= '9' {
				j++
			}
			if n, err := strconv.Atoi(rest[:j]); err == nil && n < len(args) {
				b.WriteString(wrap(args[n]))
				i += j
				continue
			}
			b.WriteByte('$')
		default:
			b.WriteByte('$')
		}
	}
	out := b.String()
	t.needImportsFor(out)
	for name, h := range stdHelpers {
		if strings.Contains(out, name+"(") {
			t.addHelper(name, h)
		}
	}
	if strings.Contains(out, "go2v_quote(") {
		t.ensureQuoteHelper()
	}
	return out
}

// stdMethods maps methods on stdlib types: "pkg.Type.Method" -> template,
// $r is the receiver.
var stdMethods = map[string]string{
	"encoding/binary.bigEndian.PutUint32":    "go2v_put_u32_be($0, $1)",
	"encoding/binary.bigEndian.PutUint64":    "go2v_put_u64_be($0, $1)",
	"encoding/binary.littleEndian.PutUint32": "go2v_put_u32_le($0, $1)",
	"encoding/binary.littleEndian.PutUint64": "go2v_put_u64_le($0, $1)",
	"sort.StringSlice.Sort":                  "$r.sort()",
	"sort.IntSlice.Sort":                     "$r.sort()",
	"sort.Float64Slice.Sort":                 "$r.sort()",
	"strings.Reader.ReadByte":                "$r.read_byte()",
	"strings.Reader.UnreadByte":              "$r.unread_byte()",
	"strings.Reader.ReadRune":                "$r.read_rune()",
	"strings.Reader.UnreadRune":              "$r.unread_rune()",
	"strings.Reader.Len":                     "$r.len()",
	"strings.Builder.WriteString":            "$r.write_string($0)",
	"strings.Builder.Grow":                   "$r.ensure_cap($0)",
	"strings.Builder.WriteByte":              "$r.write_u8($0)",
	"strings.Builder.WriteRune":              "$r.write_rune($0)",
	"strings.Builder.String":                 "$r.bytestr()",
	"strings.Builder.Len":                    "$r.len",
	"strings.Builder.Reset":                  "$r.clear()",
	"bytes.Buffer.WriteString":               "$r.write_string($0)",
	"bytes.Buffer.WriteByte":                 "go2v.buf_write_u8(mut $v, $0)",
	"bytes.Buffer.String":                    "$r.bytestr()",
	"bytes.Buffer.Len":                       "$r.len",
	"bytes.Buffer.WriteRune":                 "$r.write_rune($0)",
	"bytes.Buffer.Write":                     "$r.write($0) or { 0 }",
	"bytes.Buffer.Available":                 "($r.cap - $r.len)",
	"bytes.Buffer.Next":                      "go_bytes.builder_next(mut $v, $0)",
	"bytes.Buffer.Truncate":                  "$r.go_back_to($0)",
	"bytes.Buffer.Bytes":                     "$v[0..$v.len]",
	"bytes.Buffer.Reset":                     "$r.clear()",
	"bytes.Buffer.Cap":                       "$r.cap",
	"strings.Builder.Cap":                    "$r.cap",
	"bytes.Buffer.AvailableBuffer":           "[]u8{}",
	"bytes.Buffer.Grow":                      "$r.ensure_cap($r.len + $0)",
	"log.Logger.Output":                      "$r.output($0, $1)",
	"log.Logger.SetOutput":                   "$r.set_output($0)",
	"log.Logger.SetPrefix":                   "$r.set_prefix($0)",
	"log.Logger.SetFlags":                    "$r.set_flags($0)",
	"log.Logger.Writer":                      "$r.writer()",
	"log.Logger.Prefix":                      "$r.prefix()",
	"log.Logger.Flags":                       "$r.flags()",
	"runtime.Func.Name":                      "$r.name",
	"runtime.Frames.Next":                    "$r.next()",
	"bytes.Buffer.WriteTo":                   "go_bytes.builder_write_to(mut $v, $0)",
	"bytes.Buffer.ReadFrom":                  "go_bytes.builder_read_from(mut $v, $0)",
	"bytes.Buffer.ReadString":                "go_bytes.builder_read_string(mut $v, $0)",
	"bytes.Buffer.ReadBytes":                 "go_bytes.builder_read_bytes(mut $v, $0)",
	"bytes.Buffer.Read":                      "go_bytes.builder_read(mut $v, mut $0)",
	"bytes.Buffer.ReadByte":                  "go_bytes.builder_read_byte(mut $v)",
	// os.ReadDir/os.Stat and the embed fs helpers return go2v.DirEntry and
	// go2v.FileInfo structs (vlib/go2v).
	"io/fs.DirEntry.Name":      "$r.name",
	"io/fs.DirEntry.IsDir":     "$r.is_dir()",
	"io/fs.DirEntry.Type":      "$r.mode",
	"io/fs.DirEntry.Info":      "$r.info()",
	"io/fs.FileInfo.Name":      "$r.name",
	"io/fs.FileInfo.Mode":      "$r.mode",
	"io/fs.FileInfo.ModTime":   "go_time.unix($r.mtime_sec, $r.mtime_nsec)",
	"io/fs.FileInfo.Sys":       "$r.sys()",
	"io/fs.FileMode.IsDir":     "($r & go2v.mode_dir != 0)",
	"io/fs.FileMode.IsRegular": "($r & go2v.mode_type == 0)",
	"io/fs.FileMode.Perm":      "($r & 0o777)",
	"io/fs.FileMode.Type":      "($r & go2v.mode_type)",
	"io/fs.FileMode.String":    "go2v.file_mode_str($r)",
	"os.File.Stat":             "$r.stat()",
	"os.Root.Open":             "$r.open($0)",
	"os.Root.Create":           "$r.create($0)",
	"os.Root.OpenFile":         "$r.open_file($0, $1, u32($2))",
	"os.Root.Mkdir":            "$r.mkdir($0, u32($1))",
	"os.Root.MkdirAll":         "$r.mkdir_all($0, u32($1))",
	"os.Root.Remove":           "$r.remove($0)",
	"os.Root.Rename":           "$r.rename($0, $1)",
	"os.Root.ReadFile":         "$r.read_file($0)",
	"os.Root.WriteFile":        "$r.write_file($0, $1, u32($2))",
	"os.Root.Stat":             "$r.stat($0)",
	"os.Root.Lstat":            "$r.lstat($0)",
	"os.Root.Close":            "$r.close()",
	"os.Root.Name":             "$r.name()",
	"os.Root.FS":               "$r",
	"io/fs.File.Stat":          "$r.stat()",
	"io/fs.File.Close":         "$r.close()",
	"io/fs.File.Read":          "$r.read(mut $0)",
	"os.Process.Signal":        "go_syscall.process_signal($r.pid, $0.go2v_signal_num())",
	"os.Process.Kill":          "$r.kill()",
	"os.Process.Release":       "$r.release()",
	// (Go 1.24's os.FileInfo is an alias of io/fs.FileInfo)
	"io/fs.FileInfo.IsDir":         "$r.is_dir()",
	"io/fs.FileInfo.Size":          "$r.size",
	"strings.Replacer.Replace":     "$r.replace($0)",
	"strings.Replacer.WriteString": "go_io.write_string($0, $r.replace($1)) or { 0 }",
	"os.File.Name":                 "$r.name()",
	"os.File.ReadFrom":             "go_io.copy_(go_io.Writer($r), $0)",
	"os.File.Fd":                   "$r.fd()",
	"fmt.Stringer.String":          "$r.str()",
	"fmt.GoStringer.GoString":      "$r.go_string()",
	"fmt.Formatter.Format":         "$r.format($0, $1)",
	"fmt.State.Write":              "$r.write($0)",
	"fmt.State.Width":              "$r.width()",
	"fmt.State.Precision":          "$r.precision()",
	"fmt.State.Flag":               "$r.flag_($0)",
	"os.File.Close":                "$r.close()",
	"os.File.Sync":                 "$r.sync()",
	"os.File.Chmod":                "$r.chmod(u32($0))",
	"os.File.Write":                "$r.write($0)",
	"os.File.WriteString":          "$r.write_string($0)",
	"os.File.Read":                 "$r.read(mut $0)",
	"os.File.Seek":                 "$r.seek($0, $1)",
	"os.File.ReadAt":               "$r.read_at(mut $0, $1)",
	"os.File.ReadDir":              "$r.read_dir($0)",
	"os.File.WriteAt":              "$r.write_at($0, $1)",
	"os.File.Truncate":             "$r.truncate($0)",
	"embed.FS.ReadFile":            "$r.read_file($0)",
}

func (t *pkgT) stdMethodCall(s *types.Selection, sel *ast.SelectorExpr, c *ast.CallExpr) (string, bool) {
	m := s.Obj().(*types.Func)
	sig := m.Type().(*types.Signature)
	rt := derefType(sig.Recv().Type())
	named, ok := rt.(*types.Named)
	if !ok || named.Obj().Pkg() == nil || named.Obj().Pkg() == t.pkg || t.isTranslated(named.Obj().Pkg().Path()) {
		return "", false
	}
	if named.Obj().Pkg().Path() == jsonPkg {
		if r, ok := t.jsonMethodCall(named, m, sel, c); ok {
			return r, true
		}
	}
	key := named.Obj().Pkg().Path() + "." + named.Obj().Name() + "." + m.Name()
	if named.Obj().Pkg().Path() == "log" && named.Obj().Name() == "Logger" && len(s.Index()) == 1 {
		// (*log.Logger).Printf & co: format here, print through the logger
		recv := t.expr(sel.X)
		var msg string
		switch m.Name() {
		case "Printf", "Fatalf", "Panicf":
			msg = t.sprintf(c, c.Args[0], c.Args[1:])
		case "Println", "Fatalln", "Panicln":
			msg = t.sprintC(c, c.Args, true)
		case "Print", "Fatal", "Panic":
			msg = t.sprintC(c, c.Args, false)
		}
		if msg != "" {
			switch {
			case strings.HasPrefix(m.Name(), "Fatal"):
				t.imports["go_io"] = true
				return "go_io.logger_fatal(" + recv + ", " + msg + ")", true
			case strings.HasPrefix(m.Name(), "Panic"):
				t.imports["go_io"] = true
				return "go_io.logger_panic(" + recv + ", " + msg + ")", true
			}
			return recv + ".print(" + msg + ")", true
		}
	}
	tmpl, ok := stdMethods[key]
	if !ok {
		if t.isMapped(named.Obj().Pkg().Path()) {
			t.warn(c, "unmapped stdlib method %s", key)
		}
		return "", false
	}
	var args []string
	for i, a := range c.Args {
		var pt types.Type
		if i < sig.Params().Len() {
			pt = sig.Params().At(i).Type()
		}
		args = append(args, t.valueExpr(a, pt, false))
	}
	recv := t.expr(sel.X)
	val := recv
	if _, isPtr := t.typeOf(sel.X).(*types.Pointer); isPtr {
		val = "(*" + recv + ")"
	}
	if idx := s.Index(); len(idx) > 1 {
		// promoted through embedded fields: the template applies to the
		// embedded value (e.Builder for a bytes.Buffer embed)
		path := recv
		var cur types.Type = t.typeOf(sel.X)
		okPath := true
		for _, d := range idx[:len(idx)-1] {
			st, ok := derefType(cur).Underlying().(*types.Struct)
			if !ok || d >= st.NumFields() {
				okPath = false
				break
			}
			f := st.Field(d)
			path += "." + t.objName(f)
			cur = f.Type()
		}
		if okPath {
			recv, val = path, path
			if _, isPtr := cur.(*types.Pointer); isPtr {
				val = "(*" + path + ")"
			}
		}
	}
	out := strings.ReplaceAll(strings.ReplaceAll(tmpl, "$r", recv), "$v", val)
	return t.applyTemplate(out, args), true
}

// stdResultFuncs lists Go stdlib functions returning error whose V mapping
// is a V result (!T) expression. Others (like fmt.Println) ignore errors.
var stdResultFuncs = map[string]bool{
	"fmt.State.Write":              true,
	"runtime/debug.SetCrashOutput": true, "os/user.Current": true, "os.Pipe": true,
	"os.FindProcess": true, "os.Process.Signal": true, "os.Process.Kill": true, "os.Process.Release": true,
	"strconv.Atoi": true, "strconv.ParseInt": true, "strconv.ParseFloat": true,
	"strconv.ParseBool": true, "strconv.ParseUint": true, "strconv.Unquote": true,
	"os.ReadFile": true, "os.WriteFile": true, "os.Remove": true, "os.MkdirAll": true,
	"bytes.Buffer.WriteTo": true, "bytes.Buffer.ReadFrom": true, "bytes.Buffer.ReadString": true, "bytes.Buffer.ReadBytes": true, "bytes.Buffer.Read": true, "bytes.Buffer.ReadByte": true, "crypto/rand.Read": true, "strconv.UnquoteChar": true, "strings.Reader.ReadByte": true, "strings.Reader.UnreadByte": true,
	"strings.Reader.ReadRune": true, "strings.Reader.UnreadRune": true,
	"os.Mkdir": true, "os.Chdir": true, "os.Getwd": true, "os.ReadDir": true,
	// go:embed support (mapped to Go2vEmbedFS methods)
	"io/fs.Stat": true, "io/fs.ReadFile": true, "io/fs.ReadDir": true, "io/fs.WalkDir": true, "fmt.Fscanln": true, "embed.FS.ReadFile": true,
	"os.Open": true, "os.Create": true, "os.OpenFile": true, "os.CreateTemp": true, "os.Rename": true, "os.Chmod": true, "os.Executable": true,
	"os.UserHomeDir": true, "os.UserCacheDir": true, "os.UserConfigDir": true, "log.Logger.Output": true, "net/http/httputil.DumpRequestOut": true, "net/http/httputil.DumpRequest": true, "net/http/httputil.DumpResponse": true, "fmt.Sscanf": true, "encoding/xml.Unmarshal": true, "encoding/xml.Marshal": true, "fmt.Sscan": true, "fmt.Sscanln": true, "os.File.Close": true, "os.OpenRoot": true, "os.Root.Open": true, "os.Root.Create": true, "os.Root.OpenFile": true, "os.Root.Mkdir": true, "os.Root.MkdirAll": true, "os.Root.Remove": true, "os.Root.Rename": true, "os.Root.ReadFile": true, "os.Root.WriteFile": true, "os.Root.Stat": true, "os.Root.OpenRoot": true, "os.Root.Chmod": true, "os.Root.RemoveAll": true, "os.Root.Lstat": true, "os.Root.Close": true, "io/fs.File.Stat": true, "io/fs.File.Close": true, "io/fs.File.Read": true, "os.File.Sync": true, "os.File.Chmod": true,
	"os.File.Write": true, "os.File.WriteString": true, "os.File.Read": true, "os.File.Seek": true, "os.File.ReadAt": true, "os.File.ReadDir": true, "os.Truncate": true, "os.Chtimes": true, "io/fs.Glob": true, "os.File.WriteAt": true, "os.File.Truncate": true,
	"os.Stat": true, "os.Lstat": true, "os.File.Stat": true, "io/fs.DirEntry.Info": true, "os.MkdirTemp": true, "os.RemoveAll": true, "os.Setenv": true, "os.Unsetenv": true,
}

// stdZero gives zero values for stdlib types.
var stdZero = map[string]string{
	"strings.Builder": "strings.new_builder(0)",
	"bytes.Buffer":    "strings.new_builder(0)",
	"io/fs.FileInfo":  "go2v.FileInfo{}",
	"io/fs.DirEntry":  "go2v.DirEntry{}",
}

func hasTemplate(key string) bool {
	if _, ok := stdFuncs[key]; ok {
		return true
	}
	if _, ok := errStdFuncs[key]; ok {
		return true
	}
	switch key {
	case "sort.Sort", "sort.Stable", "sort.Slice", "sort.SliceStable", "strings.Cut", "strings.Replace":
		return true
	}
	return strings.HasPrefix(key, "fmt.") || strings.HasPrefix(key, "log.P") || strings.HasPrefix(key, "log.F")
}

// logCall renders the standard logger: a timestamped line on stderr, then
// exit(1) for Fatal* or a panic for Panic*.
func (t *pkgT) logCall(key, msg string) string {
	switch {
	case strings.HasPrefix(key, "log.Fatal"):
		return "go2v.log_fatal(" + msg + ")"
	case strings.HasPrefix(key, "log.Panic"):
		return "go2v.log_panic(" + msg + ")"
	}
	return "go2v.log_print(" + msg + ")"
}

// go2vUnquote is a V port of strconv.Unquote.
const go2vUnquote = `fn go2v_unquote_hex(c u8) int {
	if c >= ` + "`0`" + ` && c <= ` + "`9`" + ` {
		return int(c - ` + "`0`" + `)
	}
	if c >= ` + "`a`" + ` && c <= ` + "`f`" + ` {
		return int(c - ` + "`a`" + `) + 10
	}
	if c >= ` + "`A`" + ` && c <= ` + "`F`" + ` {
		return int(c - ` + "`A`" + `) + 10
	}
	return -1
}

fn go2v_unquote(s string) !string {
	if s.len < 2 {
		return error('invalid syntax')
	}
	q := s[0]
	if q != s[s.len - 1] {
		return error('invalid syntax')
	}
	body := s[1..s.len - 1]
	if q == 96 {
		if body.contains('` + "`" + `') {
			return error('invalid syntax')
		}
		return body.replace('\r', '')
	}
	if q != 34 && q != 39 {
		return error('invalid syntax')
	}
	mut out := []u8{}
	mut i := 0
	for i < body.len {
		c := body[i]
		if c == q || c == 10 {
			return error('invalid syntax')
		}
		if c != 92 {
			out << c
			i++
			continue
		}
		if i + 1 >= body.len {
			return error('invalid syntax')
		}
		e := body[i + 1]
		i += 2
		match e {
			97 { out << 7 }
			98 { out << 8 }
			102 { out << 12 }
			110 { out << 10 }
			114 { out << 13 }
			116 { out << 9 }
			118 { out << 11 }
			92 { out << 92 }
			39, 34 {
				if e != q {
					return error('invalid syntax')
				}
				out << e
			}
			120, 117, 85 {
				n := if e == 120 { 2 } else if e == 117 { 4 } else { 8 }
				if i + n > body.len {
					return error('invalid syntax')
				}
				mut v := 0
				for j in 0 .. n {
					d := go2v_unquote_hex(body[i + j])
					if d < 0 {
						return error('invalid syntax')
					}
					v = v * 16 + d
				}
				i += n
				if e == 120 {
					out << u8(v)
				} else {
					out << rune(v).bytes()
				}
			}
			48, 49, 50, 51, 52, 53, 54, 55 {
				if i + 2 > body.len {
					return error('invalid syntax')
				}
				v := int(e - 48) * 64 + int(body[i] - 48) * 8 + int(body[i + 1] - 48)
				i += 2
				out << u8(v)
			}
			else {
				return error('invalid syntax')
			}
		}
	}
	if q == 39 && out.bytestr().runes().len != 1 {
		return error('invalid syntax')
	}
	return out.bytestr()
}
`

// ---- errors package (go_errors shim) ----
//
// The errors package is a shim (transpiler/vlib/go_errors), so its call
// sites render as go_errors.is_ / go_errors.join_ / go_errors.new via the
// standard names.go mapping. This section exists because three things need
// special handling:
//   - errors.As: the generic parameter comes from the target argument's
//     type, so the call must be rendered with codegen (errStdCall below);
//   - errors.New: the identity fix (fresh go_errors.NewErr instances) must
//     take precedence over the legacy "errors.New": "error($0)" entry in
//     stdFuncs above, which stays in place untouched;
//   - errors.Join: isResultCall must not wrap it in an `or {}` block (its
//     value IS the error), which errStdFuncs achieves via hasTemplate.

// errStdFuncs is never rendered; it only answers hasTemplate so that
// errors.Join call sites are treated as plain calls.
var errStdFuncs = map[string]string{
	"errors.Join":   "go_errors.join($*)",
	"errors.Unwrap": "go_errors.unwrap($0)",
}

// errStdCall renders errors.* call sites against the go_errors shim.
func (t *pkgT) errStdCall(key string, c *ast.CallExpr) (string, bool) {
	if key != "errors.New" && key != "errors.Is" && key != "errors.As" && key != "errors.Join" && key != "errors.Unwrap" {
		return "", false
	}
	t.imports["go_errors"] = true
	sig, _ := t.info.Types[c.Fun].Type.(*types.Signature)
	// errArg renders argument i converted to the Go parameter type, so
	// untyped nil becomes IError(none) rather than a bare V nil.
	errArg := func(i int) string {
		var pt types.Type
		if sig != nil {
			n := sig.Params().Len()
			if sig.Variadic() && i >= n-1 {
				pt = sig.Params().At(n - 1).Type().(*types.Slice).Elem()
			} else if i < n {
				pt = sig.Params().At(i).Type()
			}
		}
		return t.valueExpr(c.Args[i], pt, false)
	}
	switch key {
	case "errors.New":
		if len(c.Args) != 1 {
			return "", false
		}
		return "go_errors.new(" + errArg(0) + ")", true
	case "errors.Is":
		if len(c.Args) != 2 {
			return "", false
		}
		if sel, ok := ast.Unparen(c.Args[1]).(*ast.SelectorExpr); ok {
			if v, ok := t.info.Uses[sel.Sel].(*types.Var); ok && v.Pkg() != nil && v.Name() == "ErrNotExist" && (v.Pkg().Path() == "os" || v.Pkg().Path() == "io/fs") {
				// V file errors carry no sentinel: match by message
				t.imports["go2v"] = true
				return "go2v.is_not_exist(" + errArg(0) + ")", true
			}
		}
		return "go_errors.is_(" + errArg(0) + ", " + errArg(1) + ")", true
	case "errors.Join":
		var args []string
		for i := range c.Args {
			s := errArg(i)
			if c.Ellipsis.IsValid() && i == len(c.Args)-1 {
				s = "..." + t.expr(c.Args[i])
			}
			args = append(args, s)
		}
		return "go_errors.join(" + strings.Join(args, ", ") + ")", true
	case "errors.Unwrap":
		if len(c.Args) != 1 {
			return "", false
		}
		return "go_errors.unwrap(" + errArg(0) + ")", true
	case "errors.As":
		if len(c.Args) != 2 {
			return "", false
		}
		ptr, ok := ast.Unparen(c.Args[1]).(*ast.UnaryExpr)
		if !ok || ptr.Op != token.AND {
			if pt, isPtr := t.typeOf(c.Args[1]).(*types.Pointer); isPtr {
				if nc, ok := ast.Unparen(c.Args[1]).(*ast.CallExpr); ok {
					if id, ok := nc.Fun.(*ast.Ident); ok && id.Name == "new" && !types.IsInterface(pt.Elem()) {
						// errors.As(err, new(*T)): only the type test matters
						if ep, ok := pt.Elem().(*types.Pointer); ok {
							if _, ok := types.Unalias(ep.Elem()).(*types.Named); ok {
								return "(go_errors.as_[" + t.vType(pt.Elem()) + "](" + errArg(0) + ") != none)", true
							}
						}
					}
				}
				if n, isN := types.Unalias(pt.Elem()).(*types.Named); isN && !types.IsInterface(n) {
					if _, isSt := n.Underlying().(*types.Struct); isSt {
						// a *T target held in a variable: store through it
						v := t.tmp("asv")
						okv := t.tmp("asok")
						tp := t.tmp("ast")
						t.pre = append(t.pre,
							"mut "+tp+" := unsafe { "+t.expr(c.Args[1])+" }",
							v+" := go_errors.as_["+t.vType(n)+"]("+errArg(0)+")",
							okv+" := "+v+" != none",
							"if "+okv+" {",
							"	unsafe { *"+tp+" = "+v+" or { "+t.vType(n)+"{} } }",
							"}",
						)
						return okv, true
					}
				}
			}
			if types.IsInterface(t.typeOf(c.Args[1])) {
				// a dynamic target (forwarding As methods): the matching
				// needs runtime type info go2v does not keep
				t.warn(c, "errors.As with a dynamic target always reports false")
				return "go_errors.as_dyn(" + errArg(0) + ", " + t.expr(c.Args[1]) + ")", true
			}
			return "", false
		}
		// target is any addressable lvalue: a variable, struct field,
		// pointer-to-struct field, or slice/array element (&sl[i]).
		target := ast.Unparen(ptr.X)
		switch target.(type) {
		case *ast.Ident, *ast.SelectorExpr, *ast.IndexExpr, *ast.CompositeLit:
		default:
			t.warn(c, "errors.As target must be a variable, field or index expression")
			return "", false
		}
		tt := t.typeOf(target)
		if tt == nil {
			return "", false
		}
		tgtS := ""
		if _, lit := target.(*ast.CompositeLit); lit {
			// errors.As(err, &T{}): a type test into a throwaway value
			tgtS = t.tmp("ast")
			t.pre = append(t.pre, "mut "+tgtS+" := "+t.expr(target))
		} else {
			tgtS = t.expr(target)
		}
		v := t.tmp("asv")
		okv := t.tmp("asok")
		if types.IsInterface(tt) {
			if !isErrorType(tt) {
				// named interface target: implements-check per tree node
				nd := t.tmp("asn")
				t.pre = append(t.pre,
					"mut "+okv+" := false",
					"for "+nd+" in go_errors.tree("+errArg(0)+") {",
					"\tif "+t.ifaceTest(nd, errNamedType, tt)+" {",
					"\t\t"+tgtS+" = "+t.ifaceExtract(nd, errNamedType, tt),
					"\t\t"+okv+" = true",
					"\t\tbreak",
					"\t}",
					"}",
				)
				return okv, true
			}
			// plain `error` target: Go sets it to the error itself when
			// non-nil, and leaves it untouched otherwise
			t.pre = append(t.pre,
				v+" := "+errArg(0),
				okv+" := "+v+" !is none",
				"if "+okv+" {",
				tgtS+" = "+v,
				"}",
			)
			return okv, true
		}
		if _, named := t.typeOf(target).(*types.Named); named && t.needsErrBox(derefType(tt).(*types.Named)) {
			box, ok := t.errBoxOf(tt)
			if !ok {
				t.warn(c, "errors.As target of boxed non-struct error type not supported")
				return "", false
			}
			// non-struct error values travel in IError as <T>ErrBox{v}
			t.pre = append(t.pre,
				v+" := go_errors.as_["+box+"]("+errArg(0)+")",
				okv+" := "+v+" != none",
				"if "+okv+" {",
				tgtS+" = ("+v+" or { "+box+"{} }).v",
				"}",
			)
			return okv, true
		}
		if p, ok := tt.(*types.Pointer); ok {
			if n, ok := p.Elem().(*types.Named); ok && t.needsErrBox(n) {
				if box, ok := t.errBoxOf(p.Elem()); ok {
					// *T of a boxed non-struct error: V holds the value in
					// its ErrBox; point at a copy
					t.pre = append(t.pre,
						v+" := go_errors.as_["+box+"]("+errArg(0)+")",
						okv+" := "+v+" != none",
						"if "+okv+" {",
						tgtS+" = go2v.new_val["+t.vType(n)+"](("+v+" or { "+box+"{} }).v)",
						"}",
					)
					t.imports["go2v"] = true
					return okv, true
				}
			}
		}
		// pointer to struct error type: walk the tree for that dynamic type
		t.pre = append(t.pre,
			v+" := go_errors.as_["+t.vType(tt)+"]("+errArg(0)+")",
			okv+" := "+v+" != none",
			tgtS+" = "+v+" or { "+tgtS+" }",
		)
		return okv, true
	}
	return "", false
}

// errNamedType is Go's named `error` type; valueExpr conversions must
// target it (not the underlying interface) so operands render as
// IError(...) rather than V anonymous-interface wrappers.
var errNamedType = types.Universe.Lookup("error").Type()

// errorfWrapArgs lists the argument indexes of fmt.Errorf's %w verbs (0
// for errors.New-style messages, indexes into c.Args[1:] here), or nil
// when the format is dynamic or carries no %w - shapes that keep the
// plain error(...) rendering.
func (t *pkgT) errorfWrapArgs(c *ast.CallExpr) []int {
	tv := t.info.Types[c.Args[0]]
	if tv.Value == nil || tv.Value.Kind() != constant.String {
		return nil
	}
	pieces, ok := parseFormat(constant.StringVal(tv.Value))
	if !ok {
		return nil
	}
	var idx []int
	for _, p := range pieces {
		if p.verb == 'w' && p.arg < len(c.Args)-1 {
			idx = append(idx, p.arg)
		}
	}
	return idx
}

const go2vWrapErrHelper = `struct Go2vWrapErr {
	msg_  string
	parts []IError
}

fn (w &Go2vWrapErr) msg() string {
	return w.msg_
}

fn (w &Go2vWrapErr) code() int {
	return 0
}

// explicit str(): V 0.5.3 otherwise walks an implicit str() per IError
// implementer through the whole type graph (picoclaw OOM)
fn (w &Go2vWrapErr) str() string {
	return w.msg_
}

// unwrap feeds the go_errors shim's Go2vUnwrapper so errors.Is/As walk
// Errorf chains exactly like Go's Unwrap() []error form (multi-%w).
fn (w &Go2vWrapErr) unwrap() []IError {
	return w.parts
}

fn go2v_wrap_err(msg string, parts []IError) IError {
	return &Go2vWrapErr{msg_: msg, parts: parts}
}
`

const go2vWrapErr1Helper = `struct Go2vWrapErr1 {
	msg_  string
	part_ IError
}

fn (w &Go2vWrapErr1) msg() string {
	return w.msg_
}

fn (w &Go2vWrapErr1) code() int {
	return 0
}

fn (w &Go2vWrapErr1) str() string {
	return w.msg_
}

// unwrap feeds Go2vUnwrapper (errors.Is/As traversal).
fn (w &Go2vWrapErr1) unwrap() []IError {
	return [w.part_]
}

// unwrap1 feeds Go2vUnwrap1 (errors.Unwrap single form; Go's single-%w
// wrapError implements Unwrap() error, multi-%w only the slice form).
fn (w &Go2vWrapErr1) unwrap1() IError {
	return w.part_
}

fn go2v_wrap_err1(msg string, part IError) IError {
	return &Go2vWrapErr1{msg_: msg, part_: part}
}
`

func isStringBasic(tt types.Type) bool {
	b, ok := tt.Underlying().(*types.Basic)
	return ok && b.Info()&types.IsString != 0
}

// tpMapCore returns the map type a type parameter is constrained to (~map[K]V).
func tpMapCore(tp *types.TypeParam) *types.Map {
	it, ok := tp.Underlying().(*types.Interface)
	if !ok {
		return nil
	}
	for i := 0; i < it.NumEmbeddeds(); i++ {
		e := it.EmbeddedType(i)
		if u, ok := e.(*types.Union); ok && u.Len() == 1 {
			e = u.Term(0).Type()
		}
		if m, ok := e.Underlying().(*types.Map); ok {
			return m
		}
	}
	return nil
}

// promotedBuilderPath returns ".field.field" when type wt gets its Write
// method from an embedded strings.Builder or bytes.Buffer, else "".
func (t *pkgT) promotedBuilderPath(wt types.Type) string {
	if wt == nil {
		return ""
	}
	obj, idx, _ := types.LookupFieldOrMethod(wt, true, nil, "Write")
	m, ok := obj.(*types.Func)
	if !ok || len(idx) < 2 {
		return ""
	}
	rn, ok := derefType(m.Type().(*types.Signature).Recv().Type()).(*types.Named)
	if !ok || rn.Obj().Pkg() == nil {
		return ""
	}
	if k := rn.Obj().Pkg().Path() + "." + rn.Obj().Name(); k != "strings.Builder" && k != "bytes.Buffer" {
		return ""
	}
	path := ""
	cur := wt
	for _, d := range idx[:len(idx)-1] {
		st, ok := derefType(cur).Underlying().(*types.Struct)
		if !ok || d >= st.NumFields() {
			return ""
		}
		f := st.Field(d)
		path += "." + t.fieldVName(f)
		cur = f.Type()
	}
	return path
}
