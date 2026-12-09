package transpiler

import (
	"embed"
	"fmt"
	"go/ast"
	"go/build"
	"go/parser"
	"go/token"
	"go/types"
	"io/fs"
	"path"
	"path/filepath"
	"reflect"
	"sort"
	"strings"
	"sync"
)

// How a Go package reaches the V output.
type pkgMode int

const (
	// modeMapped: calls are rewritten to V builtins/modules through the
	// templates in stdlib.go (fmt, strings, strconv, ...).
	modeMapped pkgMode = iota
	// modeShim: a hand-written V module in vlib/ mirrors the Go API under
	// go2v's naming rules, so call sites translate like any other package.
	modeShim
	// modeTranslate: the package is translated from its Go source.
	modeTranslate
)

//go:embed vlib
var vlib embed.FS

// translateStd lists standard-library packages translated from source.
// Everything outside the standard library is always translated.
var translateStd = map[string]bool{
	"go/token":                 true,
	"go/scanner":               true,
	"unicode/utf8":             true,
	"go/ast":                   true,
	"go/parser":                true,
	"go/build/constraint":      true,
	"go/constant":              true,
	"math/bits":                true,
	"internal/byteorder":       true,
	"math/big":                 true,
	"go/types":                 true,
	"go/version":               true,
	"html":                     true,
	"internal/gover":           true,
	"internal/types/errors":    true,
	"internal/goversion":       true,
	"container/list":           true,
	"text/tabwriter":           true,
	"text/scanner":             true,
	"path":                     true,
	"container/ring":           true,
	"encoding/hex":             true,
	"bufio":                    true,
	"encoding/base64":          true,
	"encoding/base32":          true,
	"hash/fnv":                 true,
	"net/url":                  true,
	"internal/saferio":         true,
	"archive/zip":              true,
	"go/doc":                   true,
	"internal/lazyregexp":      true,
	"go/doc/comment":           true,
	"mime":                     true,
	"mime/multipart":           true,
	"mime/quotedprintable":     true,
	"net/textproto":            true,
	"hash/maphash":             true,
	"compress/flate":           true,
	"hash/crc32":               true,
	"regexp":                   true,
	"regexp/syntax":            true,
	"unicode":                  true,
	"strconv":                  true,
	"encoding":                 true,
	"encoding/asn1":            true,
	"unicode/utf16":            true,
	"math/rand/v2":             true,
	"math/rand":                true,
	"encoding/pem":             true,
	"encoding/binary":          true,
	"internal/chacha8rand":     true,
	"database/sql":             true,
	"database/sql/driver":      true,
	"flag":                     true,
	"internal/strconv":         true, // Go 1.26 strconv delegates to it
	"go/internal/scannerhooks": true,
	"compress/lzw":             true,
	"compress/gzip":            true,
	"compress/zlib":            true,
	"hash/adler32":             true,
	"encoding/xml":             true,
	"net/mail":                 true,
	"archive/tar":              true,
	"encoding/csv":             true,
	"image/color":              true,
	"image":                    true,
	"image/draw":               true,
	"image/png":                true,
	"image/jpeg":               true,
	"image/gif":                true,
	"image/color/palette":      true,
	"image/internal/imageutil": true,
	"net/http/httptrace":       true,
	"internal/nettrace":        true,
	"net/http/cookiejar":       true,
}

// translateStdTree reports std packages translated from Go source as a
// whole tree: the crypto stack (pure-Go fallbacks via the purego tag).
// crypto/rand stays mapped onto V's crypto.rand.
func translateStdTree(path string) bool {
	return path == "crypto" || strings.HasPrefix(path, "crypto/") ||
		strings.HasPrefix(path, "vendor/golang.org/x/crypto/")
}

// skipFiles lists std source files left out of translation (debug helpers
// built on reflect). Nothing else in their packages depends on them.
var skipFiles = map[string]bool{
	"go/ast/print.go": true,
	// archive/tar's optional sys-stat hook (syscall.Stat_t, os/user)
	"archive/tar/stat_unix.go":    true,
	"archive/tar/stat_actime1.go": true,
	"archive/tar/stat_actime2.go": true,
	// math/rand and encoding support in math/big.
	"go/types/badlinkname.go": true,
	"math/big/floatmarsh.go":  true,
	"math/big/intmarsh.go":    true,
	"math/big/ratmarsh.go":    true,
}

// skipFuncs lists std functions, methods (pkg.Type.Method) and types left out of translation because they need
// OS facilities go2v does not map yet. Calling them from translated code
// fails at V compile time.
var skipFuncs = map[string]bool{
	// archive/tar's io/fs views (fs.FileInfo is a go2v struct here)
	"archive/tar.FileInfoHeader":         true,
	"archive/tar.FileInfoNames":          true,
	"archive/tar.Header.FileInfo":        true,
	"archive/tar.headerFileInfo":         true,
	"archive/tar.headerFileInfo.Size":    true,
	"archive/tar.headerFileInfo.IsDir":   true,
	"archive/tar.headerFileInfo.ModTime": true,
	"archive/tar.headerFileInfo.Mode":    true,
	"archive/tar.headerFileInfo.Name":    true,
	"archive/tar.headerFileInfo.Sys":     true,
	"archive/tar.headerFileInfo.String":  true,
	"archive/tar.Writer.AddFS":           true,
	"go/parser.ParseDir":                 true,
	// complex numbers (V has none): FormatComplex is rewritten in stdCall
	"strconv.convErr":       true,
	"strconv.ParseComplex":  true,
	"strconv.FormatComplex": true,
	// fnv's 128-bit variants: New128 returns a pointer to a stack fixed
	// array, which V cannot heap-allocate (dangles after return)
	"hash/fnv.New128":   true,
	"hash/fnv.New128a":  true,
	"encoding/hex.Dump": true, // bytes.Buffer lacks the Close a WriteCloser needs
	// fmt.Formatter / fmt.Scanner and math/rand support in math/big.
	"math/big.Float.Format":          true,
	"math/big.Float.Scan":            true,
	"math/big.Int.Format":            true,
	"math/big.Int.Scan":              true,
	"math/big.Rat.Scan":              true,
	"math/big.writeMultiple":         true,
	"math/big.byteReader":            true,
	"math/big.byteReader.ReadByte":   true,
	"math/big.byteReader.UnreadByte": true,
	// archive/zip's fs.FS view (fs.File is not mapped)
	"archive/zip.Reader.Open":           true,
	"archive/zip.openDir":               true,
	"archive/zip.openDir.Close":         true,
	"archive/zip.openDir.Stat":          true,
	"archive/zip.openDir.Read":          true,
	"archive/zip.openDir.ReadDir":       true,
	"archive/zip.fileInfoDirEntry":      true,
	"archive/zip.fileListEntry.stat":    true,
	"archive/zip.Writer.AddFS":          true,
	"archive/zip.fileListEntry.String":  true,
	"archive/zip.headerFileInfo.String": true,
}

// Package is one Go package of a program.
type Package struct {
	Path  string
	Dir   string
	Mode  pkgMode
	VMod  string // V module name ("main" for the root command)
	Files []*ast.File
	Types *types.Package
	Info  *types.Info // only for translated packages
}

// Program is a type-checked Go package together with its dependencies.
type Program struct {
	Fset             *token.FileSet
	Root             *Package
	Pkgs             []*Package // translated + shim packages, dependencies first
	byPath           map[string]*Package
	dupTypeNames     map[string]int  // V type name -> translated packages declaring it
	genericTypeNames map[string]bool // V names of generic translated types
	// shimMutIfaces: method name -> shim interfaces whose method of that
	// name mutates the receiver (built lazily by shimIfaceMutParam).
	shimMutIfaces map[string][]*types.Interface
	shimMutImpl   map[*types.Func]bool // ifaceMethodMut: a shim implementer has a mut receiver
	shimIfaces    map[string][]*types.Interface
	// foreignFuncValues: funcs used as values outside their package
	foreignFuncValues map[*types.Func]bool
	shimIfMu          sync.Mutex
	// fieldClash: unexported struct fields renamed because an exported
	// sibling snake-cases to the same V name (cobra's Args and args)
	fieldClash map[*types.Var]string
	promoCache map[promoKey]bool
	// jsonDyn: pointee types of pointers passed (through interface-typed
	// params) to json.Unmarshal / Decoder.Decode with an interface target
	jsonDyn     []types.Type
	jsonDynAnon map[string][]types.Type // &struct{...} json targets per calling package
	jsonDynDone bool
	// partialFuncs: translated (T, error) funcs with a partial return.
	partialFuncs map[*types.Func]bool
	// erasedFields: generic struct fields stored as voidptr (see erased.go)
	erasedFields map[*types.Var]bool
	errBoxFields map[*types.Var]bool
	mono         *monoIndex
	flow         map[string]bool // ifaceFlow cache
	ctxt         build.Context
	vmods        map[string]string // V module name -> import path
	errs         []error

	// state shared by all package translations (keyed by globally unique objects)
	names          map[types.Object]string
	tOf            map[*types.Package]*pkgT // translator of each translated package (wrapper injection)
	mutRecv        map[*types.Func]bool
	mutParam       map[types.Object]bool
	copyParm       map[types.Object]bool
	heapTypes      map[types.Object]bool
	pruned         map[types.Object]bool // third-party declarations dropped by prune
	anonOwners     map[*types.Struct]*types.Package
	anonOwnerList  []*types.Struct
	ifaceOwners    map[*types.Interface]*types.Package
	ifaceOwnerList []*types.Interface
	erasedTP       map[string]bool
	boxed          map[*types.TypeName]uint8 // boxedTypes: 1 value, 2 pointer converted to an interface
	mbnNames       map[string]bool           // methodByNameNames
	mbnAll         bool
	prunedSpecs    map[ast.Node]bool
	rootMod        string                  // module path of the root package (prune)
	globalFns      map[types.Object]bool   // exported __global vars: cross-module reads go through a pub fn accessor
	selSendElems   map[string]bool         // channel element types sent in select arms (pmap.go)
	refMaps        map[string]bool         // map types stored as elements of other maps (pmap.go)
	ifaceMethods   map[string]bool         // interface method names in the program (pmap.go)
	anyKeyStructs  map[string]*types.Named // struct types used as map[any]V key expressions (pmap.go)
	anyKeyIfaces   map[string]types.Type   // non-empty interface types of those key expressions (pmap.go)
	initCounter    int                     // synthesized go2v_init_N names
	slicedArrays   map[string]bool         // Go fixed arrays sliced anywhere in the program (lowered to V slices)
	extAssigned    map[types.Object]bool   // package vars assigned from other packages
	globalVarNames map[string]bool         // V names of package vars (program-wide: __global C names)
	reflectState   int                     // 0 unknown, 1 off, 2 a translated package imports reflect
}

// Load type-checks the package in dir and everything it imports, from source.
func Load(dir string) (*Program, error) {
	abs, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	p := &Program{Fset: token.NewFileSet(), byPath: map[string]*Package{}, vmods: map[string]string{},
		names: map[types.Object]string{}, tOf: map[*types.Package]*pkgT{}, mutRecv: map[*types.Func]bool{}, mutParam: map[types.Object]bool{}, copyParm: map[types.Object]bool{},
		heapTypes: map[types.Object]bool{}, pruned: map[types.Object]bool{}, prunedSpecs: map[ast.Node]bool{}, globalFns: map[types.Object]bool{},
		refMaps: map[string]bool{}, ifaceMethods: map[string]bool{},
		anyKeyStructs: map[string]*types.Named{}, anyKeyIfaces: map[string]types.Type{}}
	p.ctxt = build.Default
	p.ctxt.CgoEnabled = false
	// Pure-Go variants of std packages that otherwise use assembly.
	p.ctxt.BuildTags = append(p.ctxt.BuildTags, "purego", "math_big_pure_go", "noasm")
	p.ctxt.BuildTags = append(p.ctxt.BuildTags, BuildTags...)
	bp, err := p.ctxt.ImportDir(abs, 0)
	if err != nil {
		return nil, err
	}
	root, err := p.load(bp, abs)
	if err != nil {
		return nil, err
	}
	p.Root = root
	if len(p.errs) > 0 {
		return nil, p.errs[0]
	}
	p.prune()
	return p, nil
}

func isStdPath(path string) bool {
	return !strings.Contains(strings.SplitN(path, "/", 2)[0], ".")
}

// tOf returns the translator of a translated package (nil otherwise), so
// helpers can be injected into their owning package's output.
func (p *Program) pkgTOf(tp *types.Package) *pkgT {
	return p.tOf[tp]
}

// extShims maps non-std import paths that have a hand-written V module in
// vlib/ to that module's name (translating them needs OS facilities).
var extShims = map[string]string{
	"golang.org/x/sys/unix":  "x_sys_unix",
	"modernc.org/sqlite/lib": "sqlite3_native",
}

func (p *Program) modeOf(bp *build.Package) pkgMode {
	if extShims[bp.ImportPath] != "" {
		return modeShim
	}
	if !bp.Goroot || translateStd[bp.ImportPath] || (translateStdTree(bp.ImportPath) && !hasShim(stdVMod(bp.ImportPath))) {
		return modeTranslate
	}
	if hasShim(stdVMod(bp.ImportPath)) {
		return modeShim
	}
	return modeMapped
}

// shimHasFn reports whether the shim module defines `pub fn name(`.
func shimHasFn(vmod, name string) bool {
	ents, err := fs.ReadDir(vlib, "vlib/"+vmod)
	if err != nil {
		return false
	}
	for _, e := range ents {
		b, err := fs.ReadFile(vlib, "vlib/"+vmod+"/"+e.Name())
		if err == nil && strings.Contains(string(b), "pub fn "+name+"(") {
			return true
		}
	}
	return false
}

var shimTypeCache = map[string]bool{}

// shimHasType reports whether the shim module declares type name.
func shimHasType(vmod, name string) bool {
	key := vmod + "." + name
	if v, ok := shimTypeCache[key]; ok {
		return v
	}
	found := false
	ents, _ := fs.ReadDir(vlib, "vlib/"+vmod)
	for _, e := range ents {
		b, err := fs.ReadFile(vlib, "vlib/"+vmod+"/"+e.Name())
		if err != nil {
			continue
		}
		for _, kw := range []string{"struct ", "interface ", "type ", "enum "} {
			for _, suf := range []string{" ", "[", "\n"} {
				if strings.Contains(string(b), kw+name+suf) {
					found = true
				}
			}
		}
	}
	shimTypeCache[key] = found
	return found
}

func hasShim(vmod string) bool {
	_, err := fs.Stat(vlib, "vlib/"+vmod)
	return err == nil
}

// stdVMod names the V module for a standard-library import path:
// go/token -> go_token, sync/atomic -> go_sync_atomic.
func stdVMod(path string) string {
	// vendored std deps: vendor/golang.org/x/crypto/... -> go_x_crypto_...
	path = strings.TrimPrefix(path, "vendor/golang.org/")
	path = strings.TrimPrefix(path, "vendor/")
	s := strings.NewReplacer("/", "_", ".", "_", "-", "_").Replace(path)
	if !strings.HasPrefix(s, "go_") {
		s = "go_" + s
	}
	return s
}

func (p *Program) vmodFor(bp *build.Package, isRoot bool) string {
	if isRoot && bp.Name == "main" {
		return "main"
	}
	var base string
	if m := extShims[bp.ImportPath]; m != "" {
		base = m
	} else if bp.Goroot {
		base = stdVMod(bp.ImportPath)
	} else {
		name := path.Base(bp.ImportPath)
		if name == "." || name == "/" || name == "" {
			// ImportDir reports the root package as ImportPath "."; name the
			// module after its directory instead.
			name = path.Base(bp.Dir)
		}
		base = safeIdent(snake(strings.NewReplacer("-", "_", ".", "_").Replace(name))) // gopkg.in/yaml.v3
		if base == "main" || strings.HasPrefix(base, "go_") || base == "go2v" {
			base = "pkg_" + base
		}
		if vlibModules[base] {
			// a local module would shadow V's own (vlib/log imports term)
			base += "_"
		}
	}
	name := base
	for i := 2; p.vmods[name] != "" && p.vmods[name] != bp.ImportPath; i++ {
		name = fmt.Sprintf("%s%d", base, i)
	}
	p.vmods[name] = bp.ImportPath
	return name
}

// Import implements types.ImporterFrom.
func (p *Program) Import(path string) (*types.Package, error) {
	return p.ImportFrom(path, "", 0)
}

func (p *Program) ImportFrom(ipath, dir string, _ types.ImportMode) (*types.Package, error) {
	if ipath == "unsafe" {
		return types.Unsafe, nil
	}
	if ipath == "C" {
		return nil, fmt.Errorf("cgo is not supported")
	}
	bp, err := p.ctxt.Import(ipath, dir, 0)
	if err != nil {
		return nil, err
	}
	if pk := p.byPath[bp.ImportPath]; pk != nil {
		if pk.Types == nil {
			return nil, fmt.Errorf("import cycle through %s", bp.ImportPath)
		}
		return pk.Types, nil
	}
	pk, err := p.load(bp, bp.Dir)
	if err != nil {
		return nil, err
	}
	return pk.Types, nil
}

func (p *Program) load(bp *build.Package, dir string) (*Package, error) {
	isRoot := p.Root == nil && len(p.byPath) == 0
	pk := &Package{Path: bp.ImportPath, Dir: dir, Mode: p.modeOf(bp)}
	if isRoot {
		pk.Mode = modeTranslate
	}
	p.byPath[bp.ImportPath] = pk
	var names []string
	for _, n := range bp.GoFiles {
		if pk.Mode == modeTranslate && skipFiles[bp.ImportPath+"/"+n] {
			continue
		}
		names = append(names, n)
	}
	sort.Strings(names)
	mode := parser.ParseComments
	if pk.Mode != modeTranslate {
		mode = parser.SkipObjectResolution
	}
	src, ok := srcOverlays[bp.ImportPath]
	if f := overlayFiles[bp.ImportPath]; f != "" {
		b, err := fs.ReadFile(vlib, "vlib/go2v_overlays/"+f)
		if err != nil {
			return nil, err
		}
		src, ok = string(b), true
	}
	if ok {
		// replaced by a small Go source (see srcOverlays)
		names = nil
		f, err := parser.ParseFile(p.Fset, filepath.Join(dir, "go2v_overlay.go"), src, mode)
		if err != nil {
			return nil, err
		}
		pk.Files = append(pk.Files, f)
	}
	for _, n := range names {
		var fsrc any
		if fo := fileOverlays[bp.ImportPath+"/"+n]; fo != "" && pk.Mode == modeTranslate {
			b, err := fs.ReadFile(vlib, "vlib/go2v_overlays/"+fo)
			if err != nil {
				return nil, err
			}
			fsrc = b
		}
		f, err := parser.ParseFile(p.Fset, filepath.Join(dir, n), fsrc, mode)
		if err != nil {
			return nil, err
		}
		if pk.Mode == modeTranslate {
			dropBlankImports(f)
			p.wrapJSONFuncValues(f)
		}
		pk.Files = append(pk.Files, f)
	}
	conf := types.Config{Importer: p, Sizes: types.SizesFor("gc", "amd64")}
	if pk.Mode == modeTranslate {
		pk.Info = &types.Info{
			Types:      map[ast.Expr]types.TypeAndValue{},
			Defs:       map[*ast.Ident]types.Object{},
			Uses:       map[*ast.Ident]types.Object{},
			Implicits:  map[ast.Node]types.Object{},
			Selections: map[*ast.SelectorExpr]*types.Selection{},
			Scopes:     map[ast.Node]*types.Scope{},
			Instances:  map[*ast.Ident]types.Instance{},
		}
	} else {
		conf.IgnoreFuncBodies = true
		// std internals may use features the default Go version disallows
		conf.Error = func(error) {}
	}
	// NewChecker + Files rather than conf.Check: the package must survive
	// a (tolerated) type error even in the self-hosted build, whose
	// result-or-error calls drop partial results
	tp := types.NewPackage(bp.ImportPath, bp.Name)
	err := types.NewChecker(&conf, p.Fset, tp, pk.Info).Files(pk.Files)
	if err != nil && pk.Mode == modeTranslate {
		return nil, err
	}
	pk.Types = tp
	if pk.Mode != modeMapped {
		pk.VMod = p.vmodFor(bp, isRoot)
		p.Pkgs = append(p.Pkgs, pk)
	}
	return pk, nil
}

// BuildTags are extra build tags (go2v -tags), like go build -tags.
var BuildTags []string

// DropBlankImports lists import path prefixes whose blank imports
// (`import _ "path"`, used for registration side effects) are removed
// from translated packages, e.g. to leave optional plugins out of a build.
var DropBlankImports []string

func dropBlankImports(f *ast.File) {
	if len(DropBlankImports) == 0 {
		return
	}
	drop := func(s *ast.ImportSpec) bool {
		if s.Name == nil || s.Name.Name != "_" {
			return false
		}
		ip := strings.Trim(s.Path.Value, "\"`")
		for _, pre := range DropBlankImports {
			if ip == pre || strings.HasPrefix(ip, pre+"/") {
				return true
			}
		}
		return false
	}
	var imps []*ast.ImportSpec
	for _, s := range f.Imports {
		if !drop(s) {
			imps = append(imps, s)
		}
	}
	f.Imports = imps
	for _, d := range f.Decls {
		g, ok := d.(*ast.GenDecl)
		if !ok || g.Tok != token.IMPORT {
			continue
		}
		var specs []ast.Spec
		for _, sp := range g.Specs {
			if !drop(sp.(*ast.ImportSpec)) {
				specs = append(specs, sp)
			}
		}
		g.Specs = specs
	}
}

// pkgOf returns the program package for a types.Package (nil for unsafe etc).
func (p *Program) pkgOf(tp *types.Package) *Package {
	if tp == nil {
		return nil
	}
	return p.byPath[tp.Path()]
}

// vlibModules are V standard modules that a translated module must not
// shadow (V resolves local modules first, also inside vlib).
var vlibModules = map[string]bool{}

func init() {
	for _, m := range strings.Fields("archive arrays benchmark bitfield build builtin cli clipboard compress context coroutines crypto datatypes db dl dlmalloc encoding eventbus fasthttp flag fontstash gg goroutines gx hash i18n image io ios js json log macos maps math mcp ncurses net orm os pico_http_parser picoev picohttpparser pool rand readline regex runtime semver sokol stbi strconv strings sync term time toml v v2 v3 veb wasm x yaml") {
		vlibModules[m] = true
	}
}

// srcOverlays replaces third-party packages by Go source written against
// the standard library: drop-in reimplementations whose real code is
// beyond V (unsafe/reflect-driven codecs).
// overlayFiles are srcOverlays kept as files under vlib/go2v_overlays.
// fileOverlays replace one source file of a translated package (import
// path + "/" + file name) by a file under vlib/go2v_overlays.
var fileOverlays = map[string]string{
	// generic *[]T pool handles: V cannot return &[]T for a type parameter
	"github.com/dlclark/regexp2/v2/bufferpool.go": "regexp2_bufferpool.go.txt",
	// generic constraint sets/interfaces V cannot instantiate (Go 1.26);
	// passes Go's own crypto/x509 Constraint/Verify tests
	"crypto/x509/constraints.go": "x509_constraints.go.txt",
	// boolToUint8 is a Go compiler intrinsic (its body panics)
	"crypto/internal/constanttime/constant_time.go": "constanttime_constant_time.go.txt",
}

var overlayFiles = map[string]string{
	// a database/sql driver over the system SQLite instead of the
	// C-to-Go translated SQLite + libc (too large for V)
	"modernc.org/sqlite":     "modernc_sqlite.go.txt",
	"modernc.org/sqlite/lib": "modernc_sqlite_lib.go.txt",
}

var srcOverlays = map[string]string{
	// a jar that stores nothing: the go_net_http shim client never
	// consults Client.Jar
	"net/http/cookiejar": `package cookiejar

import (
	"net/http"
	"net/url"
)

type PublicSuffixList interface {
	PublicSuffix(domain string) string
	String() string
}

type Options struct {
	PublicSuffixList PublicSuffixList
}

type Jar struct{ psList PublicSuffixList }

func New(o *Options) (*Jar, error) {
	j := &Jar{}
	if o != nil {
		j.psList = o.PublicSuffixList
	}
	return j, nil
}

func (j *Jar) Cookies(u *url.URL) []*http.Cookie { return nil }

func (j *Jar) SetCookies(u *url.URL, cookies []*http.Cookie) {}
`,
	// telego's json switch: function variables set from json.Marshal in an
	// init; go2v lowers json.Marshal per call site, so wrap the calls
	"github.com/mymmrac/telego/internal/json": `package json

import (
	"encoding/json"

	"github.com/valyala/fastjson"
)

type RawMessage = json.RawMessage

var ParserPoll *fastjson.ParserPool

func init() { ParserPoll = &fastjson.ParserPool{} }

var (
	Marshal   func(v any) ([]byte, error) = func(v any) ([]byte, error) { return json.Marshal(v) }
	Unmarshal func(data []byte, v any) error = func(data []byte, v any) error { return json.Unmarshal(data, v) }
)
`,
	// goroutine ids come from assembly (getg); V threads have none to read
	"github.com/petermattis/goid": `package goid

// Get returns the id of the calling goroutine (unavailable: always 1).
func Get() int64 { return 1 }
`,
	// segmentio/encoding/json is an API-compatible fast encoding/json
	"github.com/segmentio/encoding/json": `package json

import (
	std "encoding/json"
	"io"
)

type Decoder struct{ d *std.Decoder }

func NewDecoder(r io.Reader) *Decoder { return &Decoder{d: std.NewDecoder(r)} }

func (dec *Decoder) Decode(v any) error { return dec.d.Decode(v) }

func (dec *Decoder) UseNumber() { dec.d.UseNumber() }

func (dec *Decoder) DisallowUnknownFields() { dec.d.DisallowUnknownFields() }

// DontMatchCaseInsensitiveStructFields: encoding/json always matches
// case-insensitively.
func (dec *Decoder) DontMatchCaseInsensitiveStructFields() {}

func Marshal(v any) ([]byte, error) { return std.Marshal(v) }

func Unmarshal(data []byte, v any) error { return std.Unmarshal(data, v) }
`,
}

// jsonFuncLits are encoding/json functions as closures: go2v lowers json
// calls per call site, so a function value (resty's `JSONMarshal:
// json.Marshal`) becomes a literal that calls it.
var jsonFuncLits = map[string]string{
	"Marshal":       "func(v any) ([]byte, error) { return %s.Marshal(v) }",
	"Unmarshal":     "func(data []byte, v any) error { return %s.Unmarshal(data, v) }",
	"MarshalIndent": "func(v any, prefix, indent string) ([]byte, error) { return %s.MarshalIndent(v, prefix, indent) }",
}

func (p *Program) wrapJSONFuncValues(f *ast.File) {
	local := ""
	for _, im := range f.Imports {
		if strings.Trim(im.Path.Value, "\"`") == "encoding/json" {
			local = "json"
			if im.Name != nil {
				local = im.Name.Name
			}
		}
	}
	if local == "" || local == "_" || local == "." {
		return
	}
	callee := map[ast.Expr]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok {
			callee[ast.Unparen(c.Fun)] = true
		}
		return true
	})
	repl := func(e ast.Expr) ast.Expr {
		sel, ok := e.(*ast.SelectorExpr)
		if !ok || callee[sel] {
			return nil
		}
		x, ok := sel.X.(*ast.Ident)
		if !ok || x.Name != local || jsonFuncLits[sel.Sel.Name] == "" {
			return nil
		}
		lit, err := parser.ParseExprFrom(p.Fset, "go2v_jsonfn.go", fmt.Sprintf(jsonFuncLits[sel.Sel.Name], local), 0)
		if err != nil {
			return nil
		}
		return lit
	}
	var walk func(v reflect.Value)
	walk = func(v reflect.Value) {
		switch v.Kind() {
		case reflect.Ptr:
			if !v.IsNil() && v.Elem().Kind() == reflect.Struct {
				walk(v.Elem())
			}
		case reflect.Interface:
			if !v.IsNil() {
				walk(v.Elem())
			}
		case reflect.Slice:
			for i := 0; i < v.Len(); i++ {
				el := v.Index(i)
				if el.Type() == exprType && !el.IsNil() {
					if r := repl(el.Interface().(ast.Expr)); r != nil {
						el.Set(reflect.ValueOf(r))
						continue
					}
				}
				walk(el)
			}
		case reflect.Struct:
			for i := 0; i < v.NumField(); i++ {
				fv := v.Field(i)
				if !fv.CanSet() {
					continue
				}
				if fv.Type() == exprType && !fv.IsNil() {
					if r := repl(fv.Interface().(ast.Expr)); r != nil {
						fv.Set(reflect.ValueOf(r))
						continue
					}
				}
				if _, isObj := fv.Interface().(*ast.Object); isObj {
					continue
				}
				if _, isScope := fv.Interface().(*ast.Scope); isScope {
					continue
				}
				walk(fv)
			}
		}
	}
	for _, d := range f.Decls {
		walk(reflect.ValueOf(d))
	}
}

var exprType = reflect.TypeOf((*ast.Expr)(nil)).Elem()
