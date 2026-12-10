// Package transpiler translates type-checked Go packages into V source code.
package transpiler

import (
	"bytes"
	"fmt"
	"go/ast"
	"go/token"
	"go/types"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
)

var errorIface = types.Universe.Lookup("error").Type().Underlying().(*types.Interface)

// pkgT holds the state for translating one Go package.
type pkgT struct {
	inSigType int                     // >0 while rendering a fn type (vType)
	deps      map[*types.Package]bool // this package and its transitive imports (mono.go)
	prog      *Program
	// structGeneric: emitting the fields of a generic struct
	structGeneric bool
	litDepth      int  // composite literal nesting (compositeLit)
	globalCtx     bool // rendering a module-init global's initializer
	vpkg          *Package
	fset          *token.FileSet
	pkg           *types.Package
	info          *types.Info
	files         []*ast.File
	nm            *namer

	localTypeUsed map[string]bool
	fnUsed        map[string]bool

	mut      map[types.Object]bool // locals/params that need `mut`
	mutParam map[types.Object]bool // params that become V `mut` params
	copyParm map[types.Object]bool // params reassigned in body -> copied to a local
	globals  map[types.Object]bool // package vars that need __global

	errVar   map[types.Object]bool // error locals that need a real V variable
	consumed map[ast.Node]bool     // statements folded into error patterns

	imports         map[string]bool // V imports of the current file
	helpers         map[string]string
	helperNm        []string
	keepCasts       []string                // see keepCast
	hoisted         []string                // hoisted local type declarations
	rtFnN           int                     // lifted descriptor fns (liftRTFn)
	rtFields        []string                // descriptor field of each lifted fn
	fwdLastPtr      bool                    // fwdCall: the embedded field reached is a pointer
	derefStructCopy bool                    // emitting the RHS of *p = *q
	impVMods        map[string]bool         // V module names of the imports (importedVMods)
	inlineConsts    bool                    // render named constants as literals (fixed-array globals)
	callMNames      map[string]bool         // calledMethodNames
	eraseTP         bool                    // render type-param params as voidptr (erasedTPParam)
	retAddr         map[*ast.UnaryExpr]bool // `return &f` in closures (emitReturn)
	derefCopy       bool                    // rendering x := *recv (see StarExpr)
	structNames     map[string]bool         // "mod.Name" of every emitted struct (inlineCells)
	gcloN           int                     // hoisted generic closure bodies
	skippedSpans    []posSpan               // dropped top-level specs and funcs: their expressions need no helpers
	spansSorted     bool
	duckLetters     map[types.Object]string   // duck params -> their type parameter (isDuckParam)
	genTypes        []string                  // generic type declarations (emitted in a file V parses first)
	globalInit      map[types.Object][]string // init statements of __global vars
	initFns         []string                  // translated Go init functions, in order

	embedData map[string]string // go:embed files, embed.FS-relative name -> content
	embedRoot string            // output directory the embedded tree is written to

	// per-function state
	fn    *funcCtx
	out   *bytes.Buffer
	ind   int
	warns []string

	anon           map[string]string
	anonTpl        []*ifaceTemplate // hoisted generic anon interfaces (ifacehelpers.go)
	fileBody       map[*ast.File]string
	fileImps       map[*ast.File][]string
	mutRecvMethods map[*types.Func]bool
	patterns       map[ast.Stmt]*errPattern
	ifaceSig       bool // rendering an interface method signature
	hoistingTP     bool // valueExpr: rendering a type-param call to hoist // generic funcs holding closures (V checker bugs)
	swBreak        string
	jsonTmp        int
	jsonHelpers    map[string]string
	compDepth      int                   // nesting of composite literals being rendered
	closureCaps    map[types.Object]bool // objects captured by closures/defers of the function being emitted
	swCont         string                // flag set by an unlabeled continue inside a break wrapper
	argOverride    []string
	raw            ast.Expr
	boxed          map[types.Object]bool
	paramSet       map[types.Object]bool
	assigned       map[types.Object]bool
	heapTypes      map[types.Object]bool
	boxDeclared    map[types.Object]bool
	pre            []string
	lvalue         bool // rendering an assignment target
	visible        map[*types.Package]bool
	ifaceHooks     []ifaceHook           // interface-assertion implementers registered with upstream helpers
	derefd         map[types.Object]bool // pointer params/receivers declared as V `mut x T`
	localUsed      map[string]bool       // V names used in the current function
	funcValues     map[*types.Func]bool  // package funcs referenced as values
	callFun        ast.Expr              // the Fun of the call being rendered
	recSelf        *types.Named          // recursive func type being declared (isRecFn)
	redoVLabel     string                // V loop name standing in for a backward goto label
	redoWrapped    bool                  // a backward-goto wrapper loop was emitted in this body
	shimMutParm    map[types.Object]bool // params forced mut by a shim interface declaration
	sigMut0        bool                  // sigString2: render the first param mut
	promShimMut    map[*types.Func]bool  // promotedShimMut cache
	sigNoNames     bool                  // sigString2: name params p<i>_ (unused; avoids import clashes)
	derefdVal      map[types.Object]bool // receivers emitted as V mut values (not pointers)
}

func (t *pkgT) markDerefd(o types.Object) {
	if t.derefd == nil {
		t.derefd = map[types.Object]bool{}
	}
	t.derefd[o] = true
}

// derefdIdent reports whether e names a pointer variable that V sees as the
// pointee itself (so Go's *e is just e).
func (t *pkgT) derefdIdent(e ast.Expr) bool {
	id, ok := ast.Unparen(e).(*ast.Ident)
	if !ok {
		return false
	}
	return t.derefd[t.info.Uses[id]]
}

type funcCtx struct {
	sig        *types.Signature
	result     bool // V result function (last Go result is error)
	named      []*types.Var
	errRename  map[types.Object]string // error object -> V name override (inside or-blocks)
	deferStack string
	parent     *funcCtx

	defersBeforeReturn bool // named results + defer: run the stack before returning
	inDeferReturn      bool
}

// Result is a translated package.
type Result struct {
	Files     map[string]string // file name -> V source
	DataFiles map[string]string // go:embed tree: written to the output root
	Warnings  []string
}

// transpileMu serializes whole-program transpilations. Since the
// per-program state moved onto Program (refMaps, ifaceMethods,
// initCounter, names, ...) TranspileDir is reentrant and the lock is
// conservative belt-and-braces; kept until the harness decides on
// parallel golden runs.
var transpileMu sync.Mutex

// TranspileDir loads the Go package in dir with its dependencies and returns
// V sources. Translated and shimmed dependencies become V modules in
// subdirectories named after their V module.
func TranspileDir(dir string) (*Result, error) {
	transpileMu.Lock()
	defer transpileMu.Unlock()
	prog, err := Load(dir)
	if err != nil {
		return nil, err
	}
	res := &Result{Files: map[string]string{}}
	// addShim copies a vlib module, plus the vlib modules it imports (a
	// shim may build on another, e.g. net/netip on go_net), once each.
	shimAdded := map[string]bool{}
	var addShim func(vmod string) error
	addShim = func(vmod string) error {
		if shimAdded[vmod] {
			return nil
		}
		shimAdded[vmod] = true
		ents, err := fs.ReadDir(vlib, "vlib/"+vmod)
		if err != nil {
			return err
		}
		for _, e := range ents {
			b, err := fs.ReadFile(vlib, "vlib/"+vmod+"/"+e.Name())
			if err != nil {
				return err
			}
			res.Files[vmod+"/"+e.Name()] = string(b)
			for _, ln := range strings.Split(string(b), "\n") {
				f := strings.Fields(ln)
				if len(f) >= 2 && f[0] == "import" && f[1] != vmod && hasShim(f[1]) {
					if err := addShim(f[1]); err != nil {
						return err
					}
				}
			}
		}
		return nil
	}
	if err := addShim("go2v"); err != nil {
		return nil, err
	}
	prog.markRefMaps()
	ts := map[*Package]*pkgT{}
	// V 0.5.3 qualifies the concrete type of an interface boxing against the
	// wrong module when another module has a type of the same name, adding
	// that type to the interface's dispatch: a str() dispatch then expands its
	// implicit printer (go/ast.Package beside go/types.Package blew cgen past
	// 10 GB). Types with a String method get a program-unique V name.
	typeNameCount := map[string]int{}
	genericTypeNames := map[string]bool{}
	for _, pk := range prog.Pkgs {
		if pk.Mode == modeTranslate {
			for _, nm := range pk.Types.Scope().Names() {
				if tn, ok := pk.Types.Scope().Lookup(nm).(*types.TypeName); ok {
					typeNameCount[pascal(nm)]++
					if n, ok := tn.Type().(*types.Named); ok && n.TypeParams().Len() > 0 {
						genericTypeNames[pascal(nm)] = true
					}
				}
			}
		}
	}
	// go2v's own exported types collide the same way (a main `File`
	// interface was taken for go2v.File): count them as a second package
	for n := range go2vTypeNames() {
		if typeNameCount[n] > 0 {
			typeNameCount[n] += 2
		}
	}
	prog.dupTypeNames = typeNameCount
	prog.genericTypeNames = genericTypeNames
	for _, pk := range prog.Pkgs {
		if pk.Mode == modeTranslate {
			ts[pk] = newPkgT(prog, pk)
			ts[pk].findSlicedArrays() // program-wide, before any analysis
		}
	}
	for _, pk := range prog.Pkgs {
		if pk.Mode == modeTranslate {
			ts[pk].analyze()
		}
	}
	// Second mutability pass: mut inference depends on the implementers of
	// an interface (mut receivers put interface methods into `mut:`), and a
	// package analyzed earlier cannot see implementers found later. The
	// shared mutRecv map is complete only after every package ran once.
	for _, pk := range prog.Pkgs {
		if pk.Mode == modeTranslate {
			ts[pk].analyzeMut()
		}
	}
	for _, pk := range prog.Pkgs {
		if pk.Mode == modeTranslate {
			ts[pk].globalizeDependents()
		}
	}
	// Exported package variables become V `__global`s, which V cannot make
	// pub: cross-module reads go through pub accessor functions.
	for _, pk := range prog.Pkgs {
		if pk.Mode == modeShim {
			// shims opt in by defining the getter (e.g. http.DefaultClient)
			scope := pk.Types.Scope()
			for _, nm := range scope.Names() {
				if v, ok := scope.Lookup(nm).(*types.Var); ok && ast.IsExported(nm) && shimHasFn(pk.VMod, "go2v_g_"+safeIdent(snake(nm))) {
					prog.globalFns[v] = true
				}
			}
			continue
		}
		if pk.Mode != modeTranslate {
			continue
		}
		scope := pk.Types.Scope()
		for _, nm := range scope.Names() {
			if v, ok := scope.Lookup(nm).(*types.Var); ok && v.Parent() == scope && ast.IsExported(nm) && ts[pk].globals[v] {
				prog.globalFns[v] = true
			}
		}
	}
	// Pass 1 emits every translated package; wrappers and other deferred
	// helpers registered by later packages can still reach earlier owners.
	for _, pk := range prog.Pkgs {
		switch pk.Mode {
		case modeShim:
			if err := addShim(pk.VMod); err != nil {
				return nil, err
			}
		case modeTranslate:
			ts[pk].emitAll()
		}
	}
	// struct types by V name, for direct pointer casts in inlineCells
	structs := map[string]bool{}
	for _, pk := range prog.Pkgs {
		if pk.Mode == modeTranslate {
			ts[pk].collectStructs(structs)
		}
	}
	// Pass 2 assembles the outputs once all helpers exist.
	for _, pk := range prog.Pkgs {
		if pk.Mode == modeTranslate {
			ts[pk].structNames = structs
		}
	}
	for _, pk := range prog.Pkgs {
		if pk.Mode != modeTranslate {
			continue
		}
		r := ts[pk].assemble()
		prefix := ""
		if pk.VMod != "main" {
			prefix = pk.VMod + "/"
		}
		for name, src := range r.Files {
			// V reads `[]u8` inside `go2v.Any(...)` as go2v.u8
			res.Files[prefix+name] = strings.ReplaceAll(src, "go2v.Any([]", "go2v.pany([]")
		}
		for name, src := range r.DataFiles {
			res.Files[name] = src // go:embed tree: never module-prefixed
		}
		res.Warnings = append(res.Warnings, r.Warnings...)
	}
	if _, ok := res.Files["go_encoding_json/json.v"]; ok {
		// decoded JSON objects take the program's map[string]any form
		res.Files["go_encoding_json/go2v_cfg.v"] = fmt.Sprintf("module go_encoding_json\n\nconst any_pmap = %v\n", prog.refMaps["map[string]interface{}"])
	}
	return res, nil
}

func newPkgT(prog *Program, pk *Package) *pkgT {
	t := &pkgT{prog: prog, vpkg: pk, fset: prog.Fset, pkg: pk.Types, info: pk.Info, files: pk.Files,
		nm: &namer{names: prog.names, pkgUsed: map[string]bool{}}, localTypeUsed: map[string]bool{}, helpers: map[string]string{},
		fileBody: map[*ast.File]string{}, fileImps: map[*ast.File][]string{}}
	prog.tOf[pk.Types] = t
	if pk.VMod != "" && pk.Types.Name() != "main" {
		// V rejects locals named like the enclosing module
		t.nm.pkgUsed[pk.VMod] = true
	}
	for _, f := range pk.Files {
		for _, is := range f.Imports {
			{
				// V rejects any name that shadows an imported module (a
				// dot import has no Go name in scope at all)
				if im := pk.Info.PkgNameOf(is); im != nil {
					if ipk := prog.pkgOf(im.Imported()); ipk != nil && ipk.Mode != modeMapped {
						t.nm.pkgUsed[ipk.VMod] = true
					}
				}
			}
		}
	}
	return t
}

// mappedVModules lists mapped std packages whose Go name is a real V
// module; only these get an `import` when a reference falls through to the
// plain module qualifier. Other mapped packages (path, go/build, io/fs,
// embed, ...) have no V module: their references fail at V compile time by
// design, without a bogus import line.
var mappedVModules = map[string]bool{
	"os": true, "strings": true, "strconv": true, "math": true,
	"time": true, "sync": true, "utf8": true, "log": true,
}

// isEmbedFSType reports whether ty is embed.FS (go:embed).
func isEmbedFSType(ty types.Type) bool {
	named, ok := derefType(ty).(*types.Named)
	return ok && named.Obj().Pkg() != nil && named.Obj().Pkg().Path() == "embed" && named.Obj().Name() == "FS"
}

// modRef returns the V module qualifier for objects of package tp and
// records the import.
func (t *pkgT) modRef(tp *types.Package) string {
	if pk := t.prog.pkgOf(tp); pk != nil && pk.Mode != modeMapped {
		t.imports[pk.VMod] = true
		return pk.VMod
	}
	// Mapped packages rewrite to the V module named after the Go package
	// (os, strings, strconv, math, ...). Import names are not shadowable
	// identifiers, so no `safeIdent` suffix; templates reference them bare.
	mod := snake(tp.Name())
	if mappedVModules[mod] {
		t.imports[mod] = true
	}
	return mod
}

func (t *pkgT) isTranslated(path string) bool {
	pk := t.prog.byPath[path]
	return pk != nil && pk.Mode == modeTranslate
}

func (t *pkgT) isShim(path string) bool {
	pk := t.prog.byPath[path]
	return pk != nil && pk.Mode == modeShim
}

// isMapped reports whether package path is translated through stdlib.go
// templates rather than as a V module.
func (t *pkgT) isMapped(path string) bool {
	pk := t.prog.byPath[path]
	return pk == nil || pk.Mode == modeMapped
}

// analyze names objects and infers mutability and error handling. All
// packages are analyzed before any is emitted, so facts found in a later
// package (an implementer's mutable receiver) reach earlier ones.
// findSlicedArrays records anonymous fixed-array types that the package
// slices anywhere. V cannot slice into a fixed array without copying, but
// Go slices alias the original storage (e.g. buf[b:e] handed to a reader),
// so those arrays are lowered to V slices of the same length.
func (t *pkgT) findSlicedArrays() {
	// pointers to anonymous arrays alias their pointee too, and V handles
	// &[N]T poorly (no nil field init, no typeof): lower those arrays as well
	for _, tv := range t.info.Types {
		if p, ok := tv.Type.(*types.Pointer); ok {
			if at, isArr := p.Elem().Underlying().(*types.Array); isArr {
				if t.prog.slicedArrays == nil {
					t.prog.slicedArrays = map[string]bool{}
				}
				t.prog.slicedArrays[types.TypeString(at, nil)] = true
			}
		}
	}
	// fixed arrays as type arguments: V generics mishandle them (indexing
	// a T = [3]int value calls array_get, zero values are memcpy'd rvalues)
	for _, inst := range t.info.Instances {
		for i := 0; i < inst.TypeArgs.Len(); i++ {
			if at, isArr := inst.TypeArgs.At(i).(*types.Array); isArr {
				if t.prog.slicedArrays == nil {
					t.prog.slicedArrays = map[string]bool{}
				}
				t.prog.slicedArrays[types.TypeString(at, nil)] = true
			}
		}
	}
	for _, f := range t.files {
		ast.Inspect(f, func(n ast.Node) bool {
			sl, ok := n.(*ast.SliceExpr)
			if !ok {
				return true
			}
			at, ok := t.typeOf(sl.X).(*types.Array)
			if !ok {
				return true
			}
			if t.prog.slicedArrays == nil {
				t.prog.slicedArrays = map[string]bool{}
			}
			t.prog.slicedArrays[types.TypeString(at, nil)] = true
			return true
		})
	}
}

// loweredArray reports whether this anonymous fixed array must become a
// V slice (see findSlicedArrays).
func (t *pkgT) loweredArray(x *types.Array) bool {
	// program-wide: a struct field's V type must agree in every package
	return x.Len() == 0 || t.prog.slicedArrays[types.TypeString(x, nil)]
}

func (t *pkgT) analyze() {
	t.assignPackage()
	for _, f := range t.files {
		for _, d := range f.Decls {
			if fd, ok := d.(*ast.FuncDecl); ok {
				t.assignLocals(fd)
			} else if gd, ok := d.(*ast.GenDecl); ok && gd.Tok == token.VAR {
				// func literals in package var initializers name their
				// locals too (V rejects a nested redeclaration that Go's
				// if-init scoping allows)
				for _, sp := range gd.Specs {
					for _, v := range sp.(*ast.ValueSpec).Values {
						ast.Inspect(v, func(n ast.Node) bool {
							if fl, ok := n.(*ast.FuncLit); ok {
								t.assignLocals(fl)
								return false
							}
							return true
						})
					}
				}
			}
		}
	}
	t.analyzeMut()
	t.analyzeErrors()
}

// emitAll translates every source file into the internal buffers and
// collects helpers. Split from assemble so that wrappers (and other
// deferred helpers) registered while emitting a later package can still be
// injected into an earlier owning package before its output is assembled.
func (t *pkgT) emitAll() {
	for _, f := range t.files {
		t.imports = map[string]bool{}
		t.out = &bytes.Buffer{}
		t.ind = 0
		t.emitFile(f)
		var imps []string
		for k := range t.imports {
			imps = append(imps, k)
		}
		sort.Strings(imps)
		t.fileBody[f] = t.out.String()
		t.fileImps[f] = imps
	}
	t.emitTaggedJSONTypes()
	if pi := t.packageInit(); pi != "" {
		t.hoisted = append(t.hoisted, pi)
	}
}

// assemble renders the emitted files plus the helpers file.
func (t *pkgT) assemble() *Result {
	res := &Result{Files: map[string]string{}}
	modName := t.vpkg.VMod
	// imports any file of the package uses, for late-bound references
	pkgImps := []string{"go2v", "strings", "strconv", "math"}
	seenImp := map[string]bool{"go2v": true, "strings": true, "strconv": true, "math": true}
	for _, f := range t.files {
		for _, k := range t.fileImps[f] {
			// (go_* modules only: a plain module name may also be a local)
			if !seenImp[k] && strings.HasPrefix(k, "go_") {
				seenImp[k] = true
				pkgImps = append(pkgImps, k)
			}
		}
	}
	for _, f := range t.files {
		var hdr bytes.Buffer
		fmt.Fprintf(&hdr, "// Code generated by go2v from %s. DO NOT EDIT.\nmodule %s\n\n", filepath.Base(t.fset.File(f.Pos()).Name()), modName)
		imps := map[string]bool{}
		for _, k := range t.fileImps[f] {
			imps[k] = true
		}
		// late-bound references (global initializers rendered during
		// analysis) may miss the per-file import set
		for _, k := range pkgImps {
			if !imps[k] && strings.Contains(t.fileBody[f], k+".") && importUsed(k, t.fileBody[f]) {
				t.fileImps[f] = append(t.fileImps[f], k)
				imps[k] = true
			}
		}
		t.fileBody[f] = bucketHot(t.fileBody[f])
		for _, k := range t.fileImps[f] {
			if importUsed(k, t.fileBody[f]) {
				fmt.Fprintf(&hdr, "import %s\n", k)
			}
		}
		for _, is := range f.Imports {
			// side-effect imports (`import _ "pkg"`): keep the module so
			// its init runs (database/sql drivers register there)
			if is.Name == nil || is.Name.Name != "_" {
				continue
			}
			ip, _ := strconv.Unquote(is.Path.Value)
			if pk := t.prog.byPath[ip]; pk != nil && pk.VMod != "" && !imps[pk.VMod] {
				imps[pk.VMod] = true
				fmt.Fprintf(&hdr, "import %s as _\n", pk.VMod)
			}
		}
		if len(t.fileImps[f]) > 0 {
			hdr.WriteString("\n")
		}
		name := strings.TrimSuffix(filepath.Base(t.fset.File(f.Pos()).Name()), ".go")
		res.Files[vFileName(name)] = hdr.String() + t.fileBody[f]
	}
	if len(t.genTypes) > 0 {
		body := strings.Join(t.genTypes, "\n")
		var hdr bytes.Buffer
		fmt.Fprintf(&hdr, "// Code generated by go2v. DO NOT EDIT.\nmodule %s\n\n", modName)
		for _, imp := range t.importsIn(body) {
			if importUsed(imp, body) {
				fmt.Fprintf(&hdr, "import %s\n", imp)
			}
		}
		hdr.WriteString("\n")
		res.Files["0_go2v_generic_types.v"] = hdr.String() + body
	}
	if t.prog.byPath["context"] != nil {
		t.regAnyEqs()
	}
	// helpers file
	if t.rtFnN > 0 {
		t.hoisted = append(t.hoisted, t.rtDispatcher())
	}
	if len(t.helperNm) > 0 || len(t.hoisted) > 0 {
		var b bytes.Buffer
		for _, h := range t.hoisted {
			b.WriteString(h)
			b.WriteString("\n")
		}
		for _, k := range t.helperNm {
			b.WriteString(anyTix(t.helpers[k]))
			b.WriteString("\n")
		}
		var hdr bytes.Buffer
		fmt.Fprintf(&hdr, "// Code generated by go2v. DO NOT EDIT.\nmodule %s\n\n", modName)
		body := bucketHot(inlineCells(b.String(), t.isStructV))
		for _, imp := range t.helperImports() {
			if importUsed(imp, body) {
				fmt.Fprintf(&hdr, "import %s\n", imp)
			}
		}
		hdr.WriteString("\n")
		res.Files["go2v_helpers.v"] = hdr.String() + body
	}
	// go:embed data: the embedded tree is written under .go2v_data (V
	// ignores dot-directories) and the generated embed FS reads it from
	// disk relative to the working directory. Data files bypass the module
	// prefix TranspileDir applies to Files.
	res.DataFiles = map[string]string{}
	for name, content := range t.embedData {
		res.DataFiles[filepath.ToSlash(filepath.Join(t.embedRoot, name))] = content
	}
	res.Warnings = t.warns
	return res
}

func (t *pkgT) run() (*Result, error) {
	t.emitAll()
	return t.assemble(), nil
}

func (t *pkgT) helperImports() []string {
	var jb strings.Builder
	jb.WriteString(strings.Join(t.hoisted, "\n"))
	for _, k := range t.helperNm {
		jb.WriteString(t.helpers[k])
	}
	return t.importsIn(jb.String())
}

// importsIn lists the modules whose qualifier appears in body.
func (t *pkgT) importsIn(joined string) []string {
	var all []string
	cands := []string{"strings", "strconv", "math", "os", "go2v"}
	for _, pk := range t.prog.Pkgs {
		if pk.VMod != "main" && pk != t.vpkg {
			cands = append(cands, pk.VMod)
		}
	}
	for _, m := range cands {
		if strings.Contains(joined, m+".") {
			all = append(all, m)
		}
	}
	return all
}

// V treats some file suffixes specially; avoid accidental test/platform files.
func vFileName(name string) string {
	if strings.HasSuffix(name, "_test") {
		name += "_"
	}
	// Go has already applied its build constraints; V would drop files by
	// these name parts again (backend_native.go, x_bsd.go, a_d_b.go)
	name = strings.ReplaceAll(name, "_notd_", "_notdd_")
	name = strings.ReplaceAll(name, "_d_", "_dd_")
	for _, sfx := range vSpecialSuffixes {
		if strings.HasSuffix(name, "_"+sfx) {
			name += "_"
			break
		}
	}
	return name + ".v"
}

var vSpecialSuffixes = []string{"native", "nix", "bsd", "default", "darwin", "macos", "ios", "windows",
	"freebsd", "openbsd", "netbsd", "dragonfly", "solaris", "android", "termux", "serenity", "qnx",
	"plan9", "vinix", "haiku", "emscripten", "js", "wasm",
	// V 0.5.3 arch suffixes (cpu_x86.go is amd64 code in Go, 32-bit x86 in V)
	"amd64", "x64", "x86_64", "arm64", "aarch64", "x86", "i386", "i486", "i586", "i686", "x32",
	"x86_32", "ia32", "arm32", "aarch32", "arm", "armv7", "armv7l", "rv32", "riscv32", "rv64",
	"riscv", "riscv64", "ppc", "ppc32", "powerpc", "ppc64", "ppc64le", "s390x", "loongarch64",
	"sparc64", "wasm32"}

func (t *pkgT) warn(n ast.Node, format string, args ...any) {
	pos := ""
	if n != nil {
		pos = t.fset.Position(n.Pos()).String() + ": "
	}
	t.warns = append(t.warns, pos+fmt.Sprintf(format, args...))
}

// ---- output helpers ----

// stmtStartFix drops the parentheses of a leading `(v).Embedded` base:
// V cannot parse a statement that starts with `(` (elsewhere the parens
// keep `in v.Embedded` from reading as a module type).
func stmtStartFix(s string) string {
	if !strings.HasPrefix(s, "(") {
		return s
	}
	j := strings.IndexByte(s, ')')
	if j > 1 && j+1 < len(s) && s[j+1] == '.' && isIdentLike(s[1:j]) && !strings.Contains(s[1:j], ".") {
		return s[1:j] + s[j+1:]
	}
	if !strings.Contains(s, ":=") && !strings.Contains(s, "\n") && !strings.HasSuffix(s, "{") {
		// otherwise V continues the previous line as a call: `x.f\n(y)...`
		return "{ " + s + " }"
	}
	return s
}

func (t *pkgT) p(format string, args ...any) {
	line := flattenUnsafe(stmtStartFix(fmt.Sprintf(format, args...)))
	for _, pre := range t.pre {
		t.out.WriteString(strings.Repeat("\t", t.ind))
		t.out.WriteString(flattenUnsafe(stmtStartFix(pre)))
		t.out.WriteString("\n")
	}
	t.pre = nil
	if line == "{" {
		// V parses `x = name` + newline + `{` as a struct literal `name{`:
		// separate a bare block from a line ending in an identifier
		b := bytes.TrimRight(t.out.Bytes(), "\n")
		if n := len(b); n > 0 && (b[n-1] == '_' || b[n-1] >= 'a' && b[n-1] <= 'z' || b[n-1] >= 'A' && b[n-1] <= 'Z' || b[n-1] >= '0' && b[n-1] <= '9') {
			t.out.WriteString(strings.Repeat("\t", t.ind))
			t.out.WriteString("_ = 0\n")
		}
	}
	t.out.WriteString(strings.Repeat("\t", t.ind))
	t.out.WriteString(line)
	t.out.WriteString("\n")
}

// keepCast records an explicit cast of a value to interface iface in a
// never-called function that a const references: V 0.5.3 dispatches an
// interface's methods only to types that some reachable code casts to it,
// so go2v's own dynamic checks (`a is go2v.Stringer`, then `as`) would
// panic with "interface method not implemented" for other types.
func (t *pkgT) keepCast(iface, v string) {
	t.imports["go2v"] = true
	t.keepCasts = append(t.keepCasts, "\t_ = "+iface+"("+v+")")
	code := "fn go2v_keep_casts() {\n" + strings.Join(t.keepCasts, "\n") + "\n}\n\nconst go2v_keep_casts_ref = voidptr(go2v_keep_casts)\n"
	if _, ok := t.helpers["keepcasts"]; !ok {
		t.addHelper("keepcasts", code)
	}
	t.helpers["keepcasts"] = code
}

func (t *pkgT) addHelper(key, code string) {
	if _, ok := t.helpers[key]; ok {
		return
	}
	t.helpers[key] = code
	t.helperNm = append(t.helperNm, key)
}

// ---- declarations ----

func (t *pkgT) emitFile(f *ast.File) {
	// Package-level declarations in source order.
	var inits []string
	for _, d := range f.Decls {
		switch d := d.(type) {
		case *ast.GenDecl:
			t.emitGenDecl(d, true)
		case *ast.FuncDecl:
			if t.skippedFunc(d) || d.Name.Name == "_" {
				t.skippedSpans = append(t.skippedSpans, posSpan{d.Pos(), d.End()})
				t.spansSorted = false
				continue
			}
			if d.Recv == nil && d.Name.Name == "init" {
				nm := t.tmpInit()
				inits = append(inits, nm)
				t.emitFunc(d, nm)
				continue
			}
			t.emitFunc(d, "")
		}
	}
	t.initFns = append(t.initFns, inits...)
}

// packageInit renders the module's single V init function: package vars in
// Go initialization order, then Go init functions.
func (t *pkgT) packageInit() string {
	var b strings.Builder
	for _, l := range t.reflectInits() {
		b.WriteString("\t" + l + "\n")
	}
	for _, l := range t.ifaceHookInits() {
		b.WriteString("\t" + l + "\n")
	}
	for _, l := range t.genericMethodKeepAlive() {
		b.WriteString("\t" + l + "\n")
	}
	for _, l := range t.fmtTabInits() {
		b.WriteString("\t" + l + "\n")
	}
	for _, l := range t.anyCastKeepAlive() {
		b.WriteString("\t" + l + "\n")
	}
	done := map[types.Object]bool{}
	emit := func(o types.Object) {
		if lines, ok := t.globalInit[o]; ok && !done[o] {
			done[o] = true
			for _, l := range lines {
				b.WriteString("\t" + l + "\n")
			}
		}
	}
	for _, in := range t.info.InitOrder {
		for _, v := range in.Lhs {
			emit(v)
		}
	}
	var rest []types.Object
	for o := range t.globalInit {
		if !done[o] {
			rest = append(rest, o)
		}
	}
	sort.Slice(rest, func(i, j int) bool { return rest[i].Pos() < rest[j].Pos() })
	for _, o := range rest {
		emit(o)
	}
	for _, n := range t.initFns {
		b.WriteString("\t" + n + "()\n")
	}
	if b.Len() == 0 {
		return ""
	}
	return "fn init() {\n" + b.String() + "}\n"
}

func (t *pkgT) tmpInit() string {
	t.prog.initCounter++
	return fmt.Sprintf("go2v_init_%d", t.prog.initCounter)
}

func (t *pkgT) emitGenDecl(d *ast.GenDecl, top bool) {
	switch d.Tok {
	case token.IMPORT:
		return
	case token.TYPE:
		for _, s := range d.Specs {
			ts := s.(*ast.TypeSpec)
			if top && ts.TypeParams != nil {
				// V resolves methods of a generic struct only when the
				// struct was parsed before them: give these a file of
				// their own that sorts first
				saved := t.out
				t.out = &bytes.Buffer{}
				t.emitTypeSpec(ts)
				t.genTypes = append(t.genTypes, t.out.String())
				t.out = saved
			} else if top {
				t.emitTypeSpec(ts)
			} else {
				saved := t.out
				savedInd := t.ind
				t.out = &bytes.Buffer{}
				t.ind = 0
				t.emitTypeSpec(ts)
				t.hoisted = append(t.hoisted, t.out.String())
				t.out = saved
				t.ind = savedInd
			}
		}
	case token.CONST:
		for _, s := range d.Specs {
			vs := s.(*ast.ValueSpec)
			for _, id := range vs.Names {
				if id.Name == "_" {
					continue
				}
				obj := t.info.Defs[id].(*types.Const)
				if t.prog.pruned[obj] {
					continue
				}
				val := t.constLit(obj.Val(), obj.Type())
				if top {
					t.p("%sconst %s = %s", pubIf(id.Name), t.objName(obj), val)
				} else {
					t.p("%s := %s", t.objName(obj), val)
				}
			}
		}
		if top {
			t.p("")
		}
	case token.VAR:
		for _, s := range d.Specs {
			vs := s.(*ast.ValueSpec)
			if top && (t.prog.prunedSpecs[vs] || t.blankTypeCheck(vs)) {
				t.skippedSpans = append(t.skippedSpans, posSpan{vs.Pos(), vs.End()})
				t.spansSorted = false
				continue
			}
			if top {
				t.emitGlobalVar(vs, d.Doc)
			} else {
				t.emitLocalVarSpec(vs)
			}
		}
	}
}

func pubIf(name string) string {
	if ast.IsExported(name) {
		return "pub "
	}
	return ""
}

func (t *pkgT) emitTypeSpec(ts *ast.TypeSpec) {
	obj := t.info.Defs[ts.Name].(*types.TypeName)
	if t.fn == nil && skipFuncs[t.pkg.Path()+"."+ts.Name.Name] {
		return
	}
	if n, ok := obj.Type().(*types.Named); ok && (genericNonStructRecv(n) || plainChanNamed(n)) {
		return // spelled out at every use (see vType)
	}
	if _, isCh := types.Unalias(obj.Type()).Underlying().(*types.Chan); isCh && ts.Assign != 0 {
		return
	}
	name := t.objName(obj)
	pub := "pub " // all types are pub (function-local ones too): generic go2v helpers must be able to name them
	tparams := ""
	if ts.TypeParams != nil {
		var ps []string
		for _, f := range ts.TypeParams.List {
			for _, n := range f.Names {
				ps = append(ps, tpName(t.info.Defs[n].Type().(*types.TypeParam)))
			}
		}
		tparams = "[" + strings.Join(ps, ", ") + "]"
	} else if tps := localTParams(obj); len(tps) > 0 {
		var ps []string
		for _, tp := range tps {
			ps = append(ps, tpName(tp))
		}
		tparams = "[" + strings.Join(ps, ", ") + "]"
	}
	if ts.Assign != 0 {
		at := types.Unalias(obj.Type())
		if _, isSig := at.Underlying().(*types.Signature); isSig {
			at = at.Underlying() // V refuses an alias of a fn-type alias
		}
		t.p("%stype %s = %s", pub, name, t.vType(at))
		t.p("")
		return
	}
	switch u := obj.Type().Underlying().(type) {
	case *types.Struct:
		// hoisted local structs are heap-allocated: V refuses to store or
		// pass fields of a stack struct through interfaces (V: "might be
		// stored on stack"), and Go escapes such locals to the heap anyway
		heap := t.heapTypes[obj] || t.fn != nil
		if heap {
			t.p("@[heap]")
		}
		t.p("%sstruct %s%s {", pub, name, tparams)
		t.structGeneric = tparams != ""
		t.emitStructFields(u)
		t.structGeneric = false
		t.p("}")
		if named, ok := obj.Type().(*types.Named); ok {
			t.emitEmbedForwarders(named)
			if hasDoublePtrField(u) && !hasVStrMethod(named) {
				// V's auto str() emits invalid C for &&T fields; go2v
				// formats values itself, so a stub is enough
				t.p("")
				t.p("%sfn (x &%s%s) str() string {", pub, name, tparams)
				t.p("\treturn '%s{...}'", name)
				t.p("}")
			}
		}
	case *types.Interface:
		if !u.IsMethodSet() {
			// a constraint with a type set (~int | ~float64): V generics
			// are unconstrained, so it has no V counterpart
			return
		}
		if isNamedAny(obj.Type()) {
			return // spelled go2v.Any everywhere (see vType)
		}
		t.p("%sinterface %s%s {", pub, name, tparams)
		t.ind++
		if tparams != "" {
			t.eraseTP = true
			defer func() { t.eraseTP = false }()
		}
		var own []*types.Func
		seenM := map[string]bool{}
		for i := 0; i < u.NumExplicitMethods(); i++ {
			own = append(own, u.ExplicitMethod(i))
			seenM[u.ExplicitMethod(i).Name()] = true
		}
		for i := 0; i < u.NumEmbeddeds(); i++ {
			if eu, ok := t.unmappedStdIface(types.Unalias(u.EmbeddedType(i))); ok {
				// no V declaration (io/fs.ReadFileFS): repeat its methods
				for j := 0; j < eu.NumMethods(); j++ {
					if m := eu.Method(j); !seenM[m.Name()] {
						seenM[m.Name()] = true
						own = append(own, m)
					}
				}
				continue
			}
			t.p("%s", t.vType(u.EmbeddedType(i)))
		}
		for _, e := range t.shimIOEmbeds(u) {
			t.p("%s", e)
		}
		var mutMs, plain []string
		for _, m := range own {
			t.sigMut0 = t.shimIfaceMutParam(m, 0)
			t.ifaceSig = true
			line := t.objName(m) + t.sigString(m.Type().(*types.Signature), false)
			t.ifaceSig = false
			t.sigMut0 = false
			if t.ifaceMethodMut(m) {
				mutMs = append(mutMs, line)
			} else {
				plain = append(plain, line)
			}
		}
		if len(own) == 0 && u.NumEmbeddeds() > 0 && !u.Empty() {
			// V treats an interface without own methods as empty: every
			// struct of the program implements it (huge C, OOM). Repeat
			// one embedded method.
			if l, mut, ok := t.repeatedEmbedMethod(u); ok {
				if mut {
					mutMs = append(mutMs, l)
				} else {
					plain = append(plain, l)
				}
			}
		}
		for _, l := range plain {
			t.p("%s", l)
		}
		if stringerOnly(u) {
			t.p("go2v_stringer()")
		}
		if len(mutMs) > 0 {
			t.ind--
			t.p("mut:")
			t.ind++
			for _, l := range mutMs {
				t.p("%s", l)
			}
		}
		t.ind--
		t.p("}")
		if !u.Empty() {
			t.p("")
			t.emitNilStruct(pub, name, u)
		}
	case *types.Signature:
		if n, ok := obj.Type().(*types.Named); ok && isRecFn(n) {
			t.recSelf = n
		}
		t.p("%stype %s%s = %s", pub, name, tparams, t.vType(u))
		t.recSelf = nil
	default:
		vt := t.vType(u)
		if _, isPtr := u.(*types.Pointer); isPtr && !obj.Exported() && !t.namedPtrDeref(obj.Type()) {
			// only converted (unsafe), never dereferenced: a voidptr alias
			// keeps V's any == from calling the pointee's struct eq on
			// pointers (otel telemetry sliceptr/mapptr)
			vt = "voidptr"
		}
		t.p("%stype %s = %s", pub, name, vt)
	}
	t.p("")
	// error implementers need code()
	named, _ := obj.Type().(*types.Named)
	if _, pm := t.isPMap(obj.Type()); pm && named != nil && named.NumMethods() > 0 && named.TypeParams().Len() == 0 {
		// PMap-lowered named maps cannot implement interfaces (their
		// methods are free functions): box them
		box := name + "IBox"
		t.p("%sstruct %s {", pub, box)
		t.p("pub:")
		t.p("\tv %s", name)
		t.p("}")
		t.p("")
		// identity ==: V's generated eq would call the PMap struct eq on
		// the &PMap alias (invalid C) when the box sits in an any
		t.p("%sfn (a %s) == (b %s) bool {", pub, box, box)
		t.p("\treturn voidptr(a.v) == voidptr(b.v)")
		t.p("}")
		t.p("")
		for i := 0; i < named.NumMethods(); i++ {
			m := named.Method(i)
			fn, ok := t.pmapMethodFunc(m)
			if !ok || t.prog.pruned[m] {
				continue
			}
			msig := m.Type().(*types.Signature)
			args := []string{"b.v"}
			var ps, pre []string
			for j := 0; j < msig.Params().Len(); j++ {
				a := fmt.Sprintf("a%d", j)
				ps = append(ps, a+" "+t.vType(msig.Params().At(j).Type()))
				if pv := msig.Params().At(j); t.mutParam[pv] && !t.copyParm[pv] {
					// the free function mutates it (a map): pass a mut alias
					pre = append(pre, "mut m"+a+" := unsafe { "+a+" }")
					a = "mut m" + a
				}
				args = append(args, a)
			}
			mn := t.objName(m)
			if mn == "keys_" || mn == "values_" || mn == "clone_" {
				// the map-only rename (V's builtin map methods) does not
				// apply to the box struct: interfaces name it keys()
				mn = strings.TrimSuffix(mn, "_")
			}
			t.p("%sfn (b %s) %s(%s)%s {", pub, box, mn, strings.Join(ps, ", "), t.resultString(msig))
			for _, l := range pre {
				t.p("	%s", l)
			}
			ret := "return "
			if msig.Results().Len() == 0 {
				ret = ""
			}
			t.p("\t%s%s(%s)", ret, fn, strings.Join(args, ", "))
			t.p("}")
			t.p("")
		}
	}
	if _, isFn := obj.Type().Underlying().(*types.Signature); isFn && named != nil && named.NumMethods() > 0 && named.TypeParams().Len() == 0 {
		// V function types cannot implement interfaces; box them.
		box := name + "IBox"
		t.p("%sstruct %s {", pub, box)
		t.p("pub:")
		t.p("\tv %s", name)
		t.p("}")
		t.p("")
		for i := 0; i < named.NumMethods(); i++ {
			m := named.Method(i)
			if t.prog.pruned[m] {
				continue
			}
			msig := m.Type().(*types.Signature)
			var args []string
			for j := 0; j < msig.Params().Len(); j++ {
				a := safeIdent(snake(msig.Params().At(j).Name()))
				if a == "" || a == "x_" || a == "b" || msig.Params().At(j).Name() == "_" {
					a = fmt.Sprintf("a%d", j) // (b is the receiver)
				}
				args = append(args, a)
			}
			var ps []string
			for j := 0; j < msig.Params().Len(); j++ {
				ps = append(ps, args[j]+" "+t.paramVType(msig.Params().At(j).Type()))
			}
			t.p("%sfn (b %s) %s(%s)%s {", pub, box, t.objName(m), strings.Join(ps, ", "), t.resultString(msig))
			ret := "return "
			if msig.Results().Len() == 0 {
				ret = ""
			}
			t.p("\t%sb.v.%s(%s)", ret, t.objName(m), strings.Join(args, ", "))
			t.p("}")
			t.p("")
		}
	}
	if named != nil && t.implementsError(named) && t.needsErrBox(named) {
		// V cannot store non-struct types in IError; box them.
		box := name + "ErrBox"
		t.p("%sstruct %s {", pub, box)
		t.p("pub:")
		t.p("\tv %s", name)
		t.p("}")
		t.p("")
		t.p("%sfn (b %s) msg() string {", pub, box)
		t.p("\treturn b.v.msg()")
		t.p("}")
		t.p("")
		t.p("%sfn (b %s) code() int {", pub, box)
		t.p("\treturn 0")
		t.p("}")
		t.p("")
		t.p("%sfn (b %s) str() string {", pub, box)
		t.p("\treturn b.v.msg()")
		t.p("}")
		t.p("")
	}
	if named != nil && t.implementsError(named) {
		// non-struct error types reach IError through their ErrBox: with
		// code() too V would list them among IError's variants (bad C)
		if !t.needsErrBox(named) {
			recv := "_"
			t.p("fn (%s %s%s) code() int {", recv, name, tparams)
			t.p("\treturn 0")
			t.p("}")
			t.p("")
			if st, ok := named.Underlying().(*types.Struct); ok && !hasGoString(types.NewPointer(named)) &&
				!(tparams == "" && hasIfaceField(st) && types.Implements(types.NewPointer(named), errorIface)) {
				// explicit str(): V 0.5.3 otherwise walks an implicit str()
				// per IError implementer through the whole type graph
				// (picoclaw OOM). Go prints an error value via Error().
				t.p("pub fn (e %s%s) str() string {", name, tparams)
				t.p("\treturn e.msg()")
				t.p("}")
				t.p("")
			}
		}
		if st, ok := named.Underlying().(*types.Struct); ok && tparams == "" && hasIfaceField(st) &&
			types.Implements(types.NewPointer(named), types.Universe.Lookup("error").Type().Underlying().(*types.Interface)) {
			if obj, _, _ := types.LookupFieldOrMethod(named, true, named.Obj().Pkg(), "String"); obj == nil {
				// V's auto str() of a struct with an interface field can
				// call an interface str it never generated: print as Go does
				t.p("pub fn (e %s) str() string {", name)
				t.p("\treturn e.msg()")
				t.p("}")
				t.p("")
			}
		}
	}
}

func hasIfaceField(st *types.Struct) bool {
	for i := 0; i < st.NumFields(); i++ {
		if types.IsInterface(st.Field(i).Type()) {
			return true
		}
	}
	return false
}

func (t *pkgT) implementsError(named *types.Named) bool {
	if _, ok := named.Underlying().(*types.Interface); ok {
		return false
	}
	return types.Implements(named, errorIface) || types.Implements(types.NewPointer(named), errorIface)
}

// ifaceMethodMut reports whether any implementer in this package uses a
// mutable receiver for this method.
func (t *pkgT) ifaceMethodMut(m *types.Func) bool {
	m = m.Origin() // a generic interface instance's method: decide on the declaration
	var iface *types.Interface
	if r := m.Type().(*types.Signature).Recv(); r != nil {
		iface, _ = r.Type().Underlying().(*types.Interface)
		if n, ok := r.Type().(*types.Named); ok && iface != nil && n.Obj().Pkg() != nil {
			// a hand-written shim interface fixes its methods' receivers
			if pk := t.prog.pkgOf(n.Obj().Pkg()); pk != nil && pk.Mode == modeShim {
				shimIfaceMethodMut(pk.VMod, t.objName(n.Obj()), "")
				if mut, found := shimIfaceMut[pk.VMod+"."+t.objName(n.Obj())][t.objName(m)]; found {
					return mut
				}
			}
		}
	}
	if iface != nil && t.shimImplMut(m, iface) {
		return true // time.Timer.stop is `mut t Timer` in the shim
	}
	if iface != nil && t.promotedShimMut(m, iface) {
		return true // RealTicker embeds *time.Ticker: its stop forwarder is mut
	}
	for obj := range t.mutRecvMethods {
		if obj.Name() != m.Name() {
			continue
		}
		if iface == nil {
			return true
		}
		// only implementers of m's interface matter
		rt := obj.Type().(*types.Signature).Recv().Type()
		if _, isPtr := rt.(*types.Pointer); !isPtr {
			rt = types.NewPointer(rt)
		}
		if types.Implements(rt, iface) || genericImplementsByName(rt, iface) {
			return true
		}
		// promoted into an implementer through embedding (forwarders keep
		// the mut receiver): same name and signature is enough, since an
		// immutable implementer still satisfies a mut interface method
		if m.Pkg() != nil && sameSigNoRecv(obj.Type().(*types.Signature), m.Type().(*types.Signature)) && t.prog.promotedImplementerAny(m.Pkg(), iface, obj) {
			return true
		}
	}
	return false
}

// genericImplementsByName: a generic implementer (*RowIterImpl[T]) of a
// generic interface (RowIter[T]) whose type parameters differ, so
// types.Implements cannot tell; matching method names is enough here.
func genericImplementsByName(rt types.Type, iface *types.Interface) bool {
	n, ok := derefType(rt).(*types.Named)
	if !ok || n.TypeParams().Len() == 0 || iface.NumMethods() == 0 {
		return false
	}
	tp := false
	for i := 0; i < iface.NumMethods(); i++ {
		tp = tp || hasTypeParam(iface.Method(i).Type())
	}
	if !tp {
		return false
	}
	ms := types.NewMethodSet(rt)
	for i := 0; i < iface.NumMethods(); i++ {
		if ms.Lookup(iface.Method(i).Pkg(), iface.Method(i).Name()) == nil {
			return false
		}
	}
	return true
}

func sameSigNoRecv(a, b *types.Signature) bool {
	return types.Identical(types.NewSignatureType(nil, nil, nil, a.Params(), a.Results(), a.Variadic()),
		types.NewSignatureType(nil, nil, nil, b.Params(), b.Results(), b.Variadic()))
}

func (t *pkgT) emitStructFields(st *types.Struct) {
	var embeds []*types.Var
	// embedded pointer fields become plain mutable reference fields (V
	// embeds always hold values, which would break Go's shared-mutation
	// semantics; emitEmbedForwarders generates the promoted methods)
	var fields []*types.Var
	var ptrEmbeds []*types.Var
	for i := 0; i < st.NumFields(); i++ {
		f := st.Field(i)
		if f.Embedded() {
			if isRefEmbed(f.Type()) {
				// (V cannot embed interfaces either)
				ptrEmbeds = append(ptrEmbeds, f)
			} else {
				embeds = append(embeds, f)
			}
		} else {
			fields = append(fields, f)
		}
	}
	t.ind++
	for _, f := range embeds {
		t.p("%s", t.vType(derefType(f.Type())))
	}
	if len(fields)+len(ptrEmbeds) > 0 {
		t.ind--
		t.p("pub mut:")
		t.ind++
	}
	for _, f := range ptrEmbeds {
		def := t.fieldDefault(f.Type())
		if def != "" {
			def = " = " + def
		}
		t.p("%s %s%s", t.objName(f), t.vType(f.Type()), def)
	}
	blanks := map[string]bool{}
	for _, f := range fields {
		def := t.fieldDefault(f.Type())
		if m := nilIfaceDefRe.FindStringSubmatch(def); m != nil && t.structGeneric {
			// generic struct instantiated from another module: V resolves
			// `I(Go2vNilI{})` there as InvalidType; the bare struct converts
			def = m[1]
		}
		if def != "" {
			def = " = " + def
		}
		fn := t.objName(f)
		if f.Name() == "_" {
			for blanks[fn] {
				fn += "_" // several blank (padding) fields
			}
			blanks[fn] = true
		}
		if t.prog.erasedField(f) {
			t.p("%s voidptr // %s", fn, t.vType(f.Type()))
			continue
		}
		if t.prog.errBoxField(f) {
			t.p("%s go2v.ErrBox", fn)
			continue
		}
		t.p("%s %s%s", fn, t.vType(f.Type()), def)
	}
	t.ind--
}

func derefType(tt types.Type) types.Type {
	if p, ok := tt.(*types.Pointer); ok {
		return p.Elem()
	}
	return tt
}

// fieldDefault gives a default for field types V cannot zero-initialise.
func (t *pkgT) fieldDefault(tt types.Type) string {
	if _, isTP := tt.(*types.TypeParam); isTP {
		return "" // V zero-initialises generic fields itself
	}
	if a, ok := tt.Underlying().(*types.Array); ok && t.loweredArray(a) {
		if _, isPtr := a.Elem().Underlying().(*types.Pointer); isPtr {
			// V's cgen recurses forever zero-filling a self-referential &T
			return "[]" + t.elemType(a.Elem()) + fmt.Sprintf("{len: %d, init: unsafe { nil }}", a.Len())
		}
		return "[]" + t.elemType(a.Elem()) + fmt.Sprintf("{len: %d}", a.Len())
	}
	if _, ok := t.isPMap(tt); ok {
		return "unsafe { nil }" // nil map
	}
	switch u := tt.Underlying().(type) {
	case *types.Pointer:
		return "unsafe { nil }"
	case *types.Interface:
		if isErrorType(tt) {
			return "none"
		}
		_ = u
		return t.nilIfaceValue(tt)
	case *types.Signature:
		return "unsafe { nil }"
	case *types.Chan:
		t.imports["go2v"] = true
		return t.nilChan(tt) // nil channel
	}
	return ""
}

// emitEmbedFS translates a go:embed variable. The //go:embed patterns are
// resolved against the package directory at transpile time; the files are
// copied into the output under t.embedRoot (a dot-directory, which V never
// scans) and the variable becomes a Go2vEmbedFS reading that tree through
// the mapped os module at run time.
func (t *pkgT) emitEmbedFS(vs *ast.ValueSpec, doc *ast.CommentGroup, obj types.Object) {
	pats := embedPatterns(doc, vs.Doc)
	if len(pats) == 0 && len(vs.Names) == 1 && len(vs.Values) == 1 {
		// var x = otherpkg.EmbeddedFS: the same tree (each module has its
		// own Go2vEmbedFS struct)
		t.imports["go2v"] = true
		t.p("%sconst %s = go2v.EmbedFS{root: %s.root}", pubIf(vs.Names[0].Name), t.objName(obj), t.expr(vs.Values[0]))
		t.p("")
		return
	}
	if len(pats) == 0 || len(vs.Names) != 1 {
		t.warn(vs, "go:embed variable %s: no //go:embed directive, skipped", vs.Names[0].Name)
		return
	}
	pkgDir := filepath.Dir(t.fset.Position(vs.Pos()).Filename)
	files, err := resolveEmbedPatterns(pkgDir, pats)
	if err != nil {
		t.warn(vs, "go:embed %s: %v", vs.Names[0].Name, err)
		return
	}
	if t.embedData == nil {
		t.embedData = map[string]string{}
		t.embedRoot = ".go2v_data"
		if t.vpkg.VMod != "main" {
			t.embedRoot += "/" + t.vpkg.VMod
		}
	}
	// one tree per variable: different patterns (all: vs not) must not see
	// each other's files
	sub := t.objName(obj)
	for name, content := range files {
		t.embedData[sub+"/"+name] = content
	}
	t.imports["go2v"] = true
	t.p("%sconst %s = go2v.EmbedFS{root: '%s/%s'}", pubIf(vs.Names[0].Name), t.objName(obj), t.embedRoot, sub)
	t.p("")
}

// embedLitValue bakes a go:embed variable of type string or []byte into a
// compile-time literal (single-file patterns only).
func (t *pkgT) embedLitValue(pats []string, vs *ast.ValueSpec, tt types.Type) (string, bool) {
	if len(pats) != 1 || len(vs.Names) != 1 {
		return "", false
	}
	pkgDir := filepath.Dir(t.fset.Position(vs.Pos()).Filename)
	files, err := resolveEmbedPatterns(pkgDir, pats)
	if err != nil || len(files) != 1 {
		return "", false
	}
	content := ""
	for _, v := range files {
		content = v
	}
	switch u := tt.Underlying().(type) {
	case *types.Basic:
		if u.Info()&types.IsString != 0 {
			return vQuote(content), true
		}
	case *types.Slice:
		if b, ok := u.Elem().(*types.Basic); ok && b.Kind() == types.Byte {
			return vQuote(content) + ".bytes()", true
		}
	}
	return "", false
}

// embedPatterns extracts the paths of //go:embed directives from the var's
// doc comments (go:embed accepts several lines, each with several patterns).
func embedPatterns(docs ...*ast.CommentGroup) []string {
	var pats []string
	for _, doc := range docs {
		if doc == nil {
			continue
		}
		for _, c := range doc.List {
			text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
			if !strings.HasPrefix(text, "go:embed") {
				continue
			}
			pats = append(pats, strings.Fields(strings.TrimPrefix(text, "go:embed"))...)
		}
	}
	return pats
}

// resolveEmbedPatterns reads the files matched by the patterns relative to
// pkgDir. Directory patterns walk recursively, skipping "_"- and "."
// -prefixed names unless the pattern carried the all: prefix, matching
// go:embed's rules for the subset go2v uses.
// resolveEmbedPatterns reads the files matched by the patterns relative to
// pkgDir. Directory patterns are walked with os.ReadDir recursion - kept
// off filepath.WalkDir/Rel and os.Stat so the self-hosted transpiler needs
// no V shims for them; the V-side tree is written by Result.DataFiles.
// "_"- and "."-prefixed names are skipped unless the pattern carried the
// all: prefix, matching go:embed's rules for the subset go2v uses. Glob
// patterns still use filepath.Glob (self-hosting needs a V glob shim then).
func resolveEmbedPatterns(pkgDir string, pats []string) (map[string]string, error) {
	files := map[string]bool{}
	keep := func(rel string, all bool) bool {
		if all {
			return true
		}
		for _, el := range strings.Split(rel, "/") {
			if strings.HasPrefix(el, ".") || strings.HasPrefix(el, "_") {
				return false
			}
		}
		return true
	}
	// isDir probes by listing: a directory lists, a file (or missing path)
	// does not.
	isDir := func(rel string) bool {
		_, err := os.ReadDir(filepath.Join(pkgDir, filepath.FromSlash(rel)))
		return err == nil
	}
	var walk func(relDir string, all bool) error
	walk = func(relDir string, all bool) error {
		ents, err := os.ReadDir(filepath.Join(pkgDir, filepath.FromSlash(relDir)))
		if err != nil {
			return err
		}
		for _, e := range ents {
			rel := e.Name()
			if relDir != "" {
				rel = relDir + "/" + e.Name()
			}
			if isDir(rel) {
				if all || keep(rel, false) {
					if err := walk(rel, all); err != nil {
						return err
					}
				}
				continue
			}
			if keep(rel, all) {
				files[rel] = true
			}
		}
		return nil
	}
	for _, p := range pats {
		all := strings.HasPrefix(p, "all:")
		if all {
			p = strings.TrimPrefix(p, "all:")
		}
		if strings.ContainsAny(p, "*?[") {
			ms, err := filepath.Glob(filepath.Join(pkgDir, filepath.FromSlash(p)))
			if err != nil {
				return nil, err
			}
			for _, m := range ms {
				rel, err := filepath.Rel(pkgDir, m)
				if err != nil {
					continue
				}
				rel = filepath.ToSlash(rel)
				if isDir(rel) {
					continue
				}
				if keep(rel, all) {
					files[rel] = true
				}
			}
			continue
		}
		if isDir(p) {
			// a pattern naming a hidden root embeds nothing, like Go
			if !keep(p, all) {
				continue
			}
			if err := walk(p, all); err != nil {
				return nil, err
			}
			continue
		}
		if keep(p, all) {
			files[p] = true
		}
	}
	out := map[string]string{}
	for _, name := range sortedNames(files) {
		b, err := os.ReadFile(filepath.Join(pkgDir, filepath.FromSlash(name)))
		if err != nil {
			return nil, err
		}
		out[name] = string(b)
	}
	return out, nil
}

func sortedNames(m map[string]bool) []string {
	var ns []string
	for n := range m {
		ns = append(ns, n)
	}
	sort.Strings(ns)
	return ns
}

func (t *pkgT) emitGlobalVar(vs *ast.ValueSpec, doc *ast.CommentGroup) {
	for i, id := range vs.Names {
		if id.Name == "_" {
			continue
		}
		obj := t.info.Defs[id]
		if isEmbedFSType(obj.Type()) {
			t.emitEmbedFS(vs, doc, obj)
			continue
		}
		var val string
		if v, ok := t.embedLitValue(embedPatterns(doc, vs.Doc), vs, obj.Type()); ok {
			// go:embed into string or []byte: content baked in at compile time
			val = v
		} else if len(vs.Values) == len(vs.Names) {
			t.globalCtx = t.globals[obj] // pre statements go to its init helper
			_, t.inlineConsts = obj.Type().Underlying().(*types.Array)
			val = t.exprTo(vs.Values[i], obj.Type())
			t.globalCtx = false
			t.inlineConsts = false
		} else if len(vs.Values) == 0 {
			val = t.zeroValue(obj.Type())
		} else if tu, ok := t.typeOf(vs.Values[0]).(*types.Tuple); ok && len(vs.Values) == 1 && tu.Len() == len(vs.Names) {
			// var a, b = f(): unpack the call (once per variable)
			var names, zeros []string
			for j := 0; j < tu.Len(); j++ {
				names = append(names, t.tmp("mv"))
				zeros = append(zeros, t.zeroValue(tu.At(j).Type()))
			}
			if t.isResultCall(vs.Values[0]) {
				if i == tu.Len()-1 {
					val = "IError(none)" // the error: Go's init would have to check it
				} else {
					raw := t.rawExpr(vs.Values[0])
					vn, vz := names[:len(names)-1], zeros[:len(zeros)-1]
					t.pre = append(t.pre, strings.Join(vn, ", ")+" := "+raw+" or { "+strings.Join(vz, ", ")+" }")
					val = names[i]
				}
			} else {
				t.pre = append(t.pre, strings.Join(names, ", ")+" := "+t.expr(vs.Values[0]))
				val = names[i]
			}
		} else {
			t.warn(id, "multi-value global initialisation not supported")
			val = t.zeroValue(obj.Type())
		}
		if t.globals[obj] {
			// V does not see inferred-type globals declared in later files:
			// declare with a type and initialize in the module init.
			if t.globalInit == nil {
				t.globalInit = map[types.Object][]string{}
			}
			if named, ok := obj.Type().(*types.Named); ok {
				switch named.Underlying().(type) {
				case *types.Map, *types.Slice:
					if _, pm := t.isPMap(named); !pm && !strings.HasPrefix(val, t.vType(named)+"(") {
						val = t.vType(named) + "(" + val + ")"
					}
				}
			}
			if _, isSl := obj.Type().Underlying().(*types.Slice); isSl && len(vs.Values) == len(vs.Names) {
				switch ast.Unparen(vs.Values[i]).(type) {
				case *ast.Ident, *ast.SelectorExpr:
					val = "unsafe { " + val + " }" // Go shares the backing array
				}
			}
			gt := t.vType(obj.Type())
			lines := []string{t.objName(obj) + " = " + t.castIfNeeded(val, obj.Type())}
			if pre := t.pre; len(pre) > 0 {
				// statements first: in a helper, so the temps of different
				// variables do not collide in the module init
				t.pre = nil
				fn := "go2v_init_" + t.objName(obj)
				t.p("fn %s() %s {", fn, gt)
				for _, l := range pre {
					t.p("\t%s", l)
				}
				t.p("\treturn %s", t.castIfNeeded(val, obj.Type()))
				t.p("}")
				t.p("")
				lines = []string{t.objName(obj) + " = " + fn + "()"}
			}
			t.globalInit[obj] = lines
			t.p("__global %s %s", t.objName(obj), gt)
			if t.prog.globalFns[obj] {
				// V forbids pub globals: give other modules a read accessor
				// and a setter (assignments go through globalStore).
				t.p("pub fn go2v_g_%s() %s {", t.objName(obj), gt)
				t.p("\treturn %s", t.objName(obj))
				t.p("}")
				t.p("")
				t.p("pub fn go2v_g_%s_ptr() voidptr {", t.objName(obj)) // V rejects &[]T results
				t.p("\treturn &%s", t.objName(obj))
				t.p("}")
				t.p("")
				t.p("pub fn go2v_g_%s_set(v %s) {", t.objName(obj), gt)
				_, isMap := obj.Type().Underlying().(*types.Map)
				_, isPtr := obj.Type().Underlying().(*types.Pointer)
				if _, isSl := obj.Type().Underlying().(*types.Slice); isSl || isMap || isPtr {
					// V rejects array = array; Go's assignment aliases the
					// source slice, which unsafe preserves (clone would not)
					t.p("\t%s = unsafe { v }", t.objName(obj))
				} else {
					t.p("\t%s = v", t.objName(obj))
				}
				t.p("}")
				t.p("")
			}
		} else if len(t.pre) > 0 || fixedOfDyn(obj.Type()) || strings.HasPrefix(val, "fn ") {
			// (V rejects a fn literal as a const initializer:
			// var splitFuncString = splitFunc[string])
			// (V emits a fixed-array const of slices as a static C
			// initializer with calls, which C rejects)
			// the initializer needs statements first (e.g. a mut receiver
			// temp): compute it in a helper the const calls
			fn := "go2v_init_" + t.objName(obj)
			pre := t.pre
			t.pre = nil
			t.p("%sconst %s = %s()", pubIf(id.Name), t.objName(obj), fn)
			t.p("")
			t.p("fn %s() %s {", fn, t.vType(obj.Type()))
			for _, l := range pre {
				t.p("\t%s", l)
			}
			t.p("\treturn %s", t.castIfNeeded(val, obj.Type()))
			t.p("}")
		} else {
			t.p("%sconst %s = %s", pubIf(id.Name), t.objName(obj), t.castIfNeeded(val, obj.Type()))
		}
	}
	t.p("")
}

// castIfNeeded wraps literal-ish initialisers so V infers the Go type.
func (t *pkgT) castIfNeeded(val string, tt types.Type) string {
	if !looksLiteral(val) {
		return val // typed expressions keep their type
	}
	if b, ok := tt.Underlying().(*types.Basic); ok {
		vt := t.vType(tt)
		if (b.Info()&types.IsInteger != 0 && vt != "int") || (b.Info()&types.IsFloat != 0 && vt != "f64") {
			if !strings.HasPrefix(val, vt+"(") {
				return vt + "(" + val + ")"
			}
		}
		if _, named := tt.(*types.Named); named && !strings.HasPrefix(val, vt+"(") {
			return vt + "(" + val + ")"
		}
	}
	return val
}

func (t *pkgT) emitLocalVarSpec(vs *ast.ValueSpec) {
	if len(vs.Values) == 1 && len(vs.Names) > 1 {
		// var a, b = f()
		var lhs []ast.Expr
		for _, n := range vs.Names {
			lhs = append(lhs, n)
		}
		t.emitAssign(&ast.AssignStmt{Lhs: lhs, Tok: token.DEFINE, Rhs: vs.Values, TokPos: vs.Pos()})
		return
	}
	for i, id := range vs.Names {
		obj := t.info.Defs[id]
		if id.Name == "_" {
			if len(vs.Values) > i {
				t.p("_ = %s", t.expr(vs.Values[i]))
			}
			continue
		}
		if isErrorType(obj.Type()) && !t.errVar[obj] && len(vs.Values) == 0 {
			continue
		}
		var val string
		if len(vs.Values) > i {
			if t.isResultCall(vs.Values[i]) {
				t.emitAssign(&ast.AssignStmt{Lhs: []ast.Expr{id}, Tok: token.DEFINE, Rhs: []ast.Expr{vs.Values[i]}, TokPos: vs.Pos()})
				continue
			}
			val = t.castIfNeeded(t.valueExpr(vs.Values[i], obj.Type(), t.mut[obj]), obj.Type())
		} else {
			val = t.zeroValue(obj.Type())
		}
		t.p("%s", t.defineLine(obj, val))
	}
}

// defineLine renders `x := val`, boxing variables shared with closures.
func (t *pkgT) defineLine(obj types.Object, val string) string {
	if t.boxed[obj] {
		t.boxDeclared[obj] = true
		tps := map[*types.TypeParam]bool{}
		tparamsIn(obj.Type(), tps)
		if len(tps) > 0 {
			// V instantiates a generic struct literal inside a generic
			// closure for its first instance only; a generic fn call
			// is instantiated for each
			t.imports["go2v"] = true
			return "mut " + t.objName(obj) + " := go2v.new_cell[" + t.elemType(obj.Type()) + "](" + val + ")"
		}
		if sl, ok := obj.Type().Underlying().(*types.Slice); ok && val == "[]"+t.elemType(sl.Elem())+"{}" {
			if _, isSig := sl.Elem().Underlying().(*types.Signature); isSig {
				// V types the generic field as the unaliased []fn: leave
				// the empty slice to the zero default
				return "mut " + t.objName(obj) + " := &" + t.boxType(obj.Type()) + "{}"
			}
		}
		if _, isPtr := obj.Type().Underlying().(*types.Pointer); isPtr && strings.HasPrefix(val, "&") && strings.HasSuffix(val, "}") && !strings.Contains(val, "\n") {
			// &Box[&T]{v: &T{f: x}}: V 0.5.2's checker recurses on the
			// nested literal (too many expr levels); assign in a second step
			nm := t.objName(obj)
			return "mut " + nm + " := &" + t.boxType(obj.Type()) + "{}\n" + nm + ".v = " + val
		}
		return "mut " + t.objName(obj) + " := &" + t.boxType(obj.Type()) + "{v: " + val + "}"
	}
	kw := t.mutKw(obj)
	if _, isSl := obj.Type().Underlying().(*types.Slice); isSl && kw == "mut " && strings.HasSuffix(val, ")") &&
		!strings.HasPrefix(val, "unsafe {") && !strings.Contains(val, "\n") && strings.Contains(val, "(") && !strings.HasPrefix(val, "[") {
		// a call result may alias an immutable argument (V: "clone it
		// first"); Go slices share their backing array anyway
		val = "unsafe { " + val + " }"
	}
	return kw + t.objName(obj) + " := " + val
}

var fixedArrRe = regexp.MustCompile(`\[[0-9]+\]`)

func (t *pkgT) boxType(tt types.Type) string {
	t.addHelper("box", "@[heap]\nstruct Go2vBox[T] {\nmut:\n\tv T\n}\n")
	et := t.elemType(tt)
	if fixedArrRe.MatchString(et) && !strings.HasPrefix(et, "[") {
		// `Go2vBox[map[K][2]V]{` does not parse: name the type argument
		alias := "Go2vBoxT_" + mangle(et)
		t.addHelper(alias, "type "+alias+" = "+et+"\n")
		et = alias
	}
	return "Go2vBox[" + et + "]"
}

// predeclareBoxed declares boxes for new boxed variables among lhs so that
// multi-value assignments can store into them.
func (t *pkgT) predeclareBoxed(lhs []ast.Expr) {
	for _, l := range lhs {
		id, ok := l.(*ast.Ident)
		if !ok {
			continue
		}
		obj := t.info.Defs[id]
		if obj != nil && t.boxed[obj] && !t.boxDeclared[obj] {
			t.p("%s", t.defineLine(obj, t.zeroValue(obj.Type())))
		}
	}
}

func (t *pkgT) mutKw(obj types.Object) string {
	if t.mut[obj] {
		return "mut "
	}
	return ""
}

// ---- functions ----

// funcBodyOverrides replaces the V body of std functions whose Go body
// cannot carry over (pkgpath.Func@file.go).
var funcBodyOverrides = map[string]string{
	// MCP pagination cursors are opaque gob tokens: encoding/gob is not
	// supported, any reversible encoding of the UID works
	"github.com/modelcontextprotocol/go-sdk/mcp.encodeCursor@server.go": "return go2v.opaque_encode(uid)",
	"github.com/modelcontextprotocol/go-sdk/mcp.decodeCursor@server.go": "return &PageToken{\n\tlast_uid: go2v.opaque_decode(cursor) or { return error('failed to decode cursor: ' + err.msg() + ', cursor: ' + cursor) }\n}",
	// Stainless SDKs' copy of reflect.TypeFor: boxing a zero T into any
	// fails for interface T in V; the type index is static anyway
	"github.com/anthropics/anthropic-sdk-go/internal/encoding/json/shims.TypeFor@shims.go": "return go_reflect.type_of_idx(typeof[T]().idx)",
	"github.com/openai/openai-go/v3/internal/encoding/json/shims.TypeFor@shims.go":         "return go_reflect.type_of_idx(typeof[T]().idx)",
	// p256GeneratorTables overlays *[43][32]p256AffinePoint on the embedded
	// little-endian table; go2v's lowered arrays are slices, so decode it
	"crypto/internal/fips140/nistec.init@p256.go": `mut tables := []P256AffineTable{len: 43}
for i in 0 .. 43 {
	mut tab := P256AffineTable([]P256AffinePoint{len: 32})
	for j in 0 .. 32 {
		base := (i * 32 + j) * 64
		mut x := []u64{len: 4}
		mut y := []u64{len: 4}
		for k in 0 .. 4 {
			x[k] = go_crypto_internal_fips140deps_byteorder.le_uint64(g_p256_precomputed_embed[base + k * 8..base + k * 8 + 8])
			y[k] = go_crypto_internal_fips140deps_byteorder.le_uint64(g_p256_precomputed_embed[base + 32 + k * 8..base + 32 + k * 8 + 8])
		}
		tab[j] = P256AffinePoint{
			x: go_crypto_internal_fips140_nistec_fiat.P256Element{x: x}
			y: go_crypto_internal_fips140_nistec_fiat.P256Element{x: y}
		}
	}
	tables[i] = tab
}
g_p256_generator_tables = go2v.new_val[Go2vSlicearr_p256_affine_table](Go2vSlicearr_p256_affine_table(tables))`,
}

// linknamePub lists unexported functions that another package reaches
// through go:linkname (see bodylessFuncs), so they must be pub in V.
var linknamePub = map[string]bool{
	"crypto/sha3.fips140hash_sha3Unwrap": true,
	"net/textproto.readMIMEHeader":       true,
}

// bodylessFuncs gives V bodies to std functions Go implements in the runtime
// (go:linkname) or assembly.
var bodylessFuncs = map[string]string{
	"mime/multipart.readMIMEHeader":             "fn read_mime_header(r &go_net_textproto.Reader, max_memory i64, max_headers i64) !go_net_textproto.MIMEHeader {\n\tmut rr := unsafe { r }\n\treturn go_net_textproto.read_mime_header(mut rr, max_memory, max_headers)\n}",
	"golang.org/x/sys/cpu.cpuid":                "fn cpuid(eax_arg u32, ecx_arg u32) (u32, u32, u32, u32) {\n\treturn 0, 0, 0, 0\n}", // asm: report no CPU features
	"golang.org/x/sys/cpu.xgetbv":               "fn xgetbv() (u32, u32) {\n\treturn 0, 0\n}",
	"golang.org/x/sys/cpu.runtime_getAuxv":      "fn runtime_get_auxv() []usize {\n\treturn []usize{}\n}",
	"crypto/internal/fips140.fatal":             "fn fatal(s string) {\n\tpanic(s)\n}",
	"crypto/rand.fatal":                         "fn fatal(s string) {\n\tpanic(s)\n}",
	"crypto/internal/fips140.getIndicator":      "fn get_indicator() u8 {\n\treturn 0\n}",
	"crypto/internal/fips140.setIndicator":      "fn set_indicator(_ u8) {}",
	"crypto/internal/fips140hash.sha3Unwrap":    "fn sha3_unwrap(s &go_crypto_sha3.SHA3) &go_crypto_internal_fips140_sha3.Digest {\n\tmut p := unsafe { s }\n\treturn go_crypto_sha3.fips140hash_sha3_unwrap(mut p)\n}",
	"crypto/internal/boring/sig.BoringCrypto":   "pub fn boring_crypto() {}",
	"math/rand.runtime_rand":                    "fn runtime_rand() u64 {\n\treturn go2v.rand_u64()\n}",
	"math/rand/v2.runtime_rand":                 "fn runtime_rand() u64 {\n\treturn go2v.rand_u64()\n}",
	"internal/chacha8rand.block":                "fn block(seed &Go2vSlicearr_u64, blocks &Go2vSlicearr_u64, counter u32) {\n\tblock_generic(seed, blocks, counter)\n}",
	"crypto/internal/boring/sig.FIPSOnly":       "pub fn fips_only() {}",
	"crypto/internal/boring/sig.StandardCrypto": "pub fn standard_crypto() {}",
	// Go 1.26 runtime hooks: no FIPS bypass, no DIT (data-independent timing)
	"crypto/fips140.setBypass":     "fn set_bypass() {}",
	"crypto/fips140.isBypassed":    "fn is_bypassed() bool {\n\treturn false\n}",
	"crypto/fips140.unsetBypass":   "fn unset_bypass() {}",
	"crypto/subtle.setDITEnabled":  "fn set_dit_enabled() bool {\n\treturn true\n}",
	"crypto/subtle.setDITDisabled": "fn set_dit_disabled() {}",
	// hash/crc32 amd64 assembly: unreachable, internal/cpu reports no SSE4.2/CLMUL
	"hash/crc32.castagnoliSSE42":       "fn castagnoli_sse42(crc u32, p []u8) u32 {\n\tpanic('go2v: no SSE4.2')\n}",
	"hash/crc32.castagnoliSSE42Triple": "fn castagnoli_sse42_triple(crc_a u32, crc_b u32, crc_c u32, a []u8, b []u8, c []u8, rounds u32) (u32, u32, u32) {\n\tpanic('go2v: no SSE4.2')\n}",
	"hash/crc32.ieeeCLMUL":             "fn ieee_clmul(crc u32, p []u8) u32 {\n\tpanic('go2v: no CLMUL')\n}",
}

func (t *pkgT) emitFunc(d *ast.FuncDecl, overrideName string) {
	if d.Body == nil {
		if body, ok := bodylessFuncs[t.pkg.Path()+"."+d.Name.Name]; ok {
			t.p("%s", body)
			t.p("")
			return
		}
		t.warn(d, "function without body: %s", d.Name.Name)
		return
	}
	obj := t.info.Defs[d.Name].(*types.Func)
	sig := obj.Type().(*types.Signature)
	t.assignLocals(d)
	name := t.objName(obj)
	if overrideName != "" {
		name = overrideName
	}
	recv := ""
	recvBase := ""
	var copies []string
	if sig.Recv() != nil {
		rv := sig.Recv()
		rname := "_"
		if len(d.Recv.List[0].Names) > 0 && d.Recv.List[0].Names[0].Name != "_" {
			rname = t.objName(rv)
		}
		rt := rv.Type()
		_, isPtr := rt.(*types.Pointer)
		base := t.vType(derefType(rt))
		// generic receiver type params
		if named, ok := derefType(rt).(*types.Named); ok && named.TypeParams().Len() > 0 && !genericNonStructRecv(named) {
			var ps []string
			for i := 0; i < named.TypeParams().Len(); i++ {
				ps = append(ps, tpName(named.TypeParams().At(i)))
			}
			base = t.objName(named.Obj()) + "[" + strings.Join(ps, ", ") + "]"
		}
		recvBase = base
		primRecv := false
		if named0, ok := derefType(rt).(*types.Named); ok {
			_, isBasic := named0.Underlying().(*types.Basic)
			primRecv = isBasic && named0.Obj().Pkg() != nil && t.isTranslated(named0.Obj().Pkg().Path())
		}
		switch {
		case isPtr && t.mutRecvMethods[obj] && !primRecv:
			recv = fmt.Sprintf("(mut %s %s) ", rname, base)
			t.markDerefd(rv)
			// V mut value: the receiver variable IS the value, so Go's *s
			// is a plain read and must not be wrapped in unsafe
			if t.derefdVal == nil {
				t.derefdVal = map[types.Object]bool{}
			}
			t.derefdVal[rv] = true
		case isPtr:
			recv = fmt.Sprintf("(%s &%s) ", rname, base)
		case t.mutRecvMethods[obj] && isMapType(rt):
			recv = fmt.Sprintf("(mut %s %s) ", rname, base)
		case t.copyParm[rv]:
			cp := t.copyName(rname)
			recv = fmt.Sprintf("(%s %s) ", cp, base)
			copies = append(copies, fmt.Sprintf("mut %s := %s", rname, t.aliasIfRef(cp, rt)))
		default:
			recv = fmt.Sprintf("(%s %s) ", rname, base)
		}
		if t.copyParm[rv] && isPtr {
			cp := t.copyName(rname)
			recv = strings.Replace(recv, rname+" ", cp+" ", 1)
			if t.derefd[rv] {
				// a `mut r T` receiver: V 0.5.3 copies the value on
				// `mut r2 := r`, so the local takes its address instead
				delete(t.derefd, rv)
				delete(t.derefdVal, rv)
				copies = append(copies, fmt.Sprintf("mut %s := unsafe { &%s }", rname, cp))
			} else {
				copies = append(copies, fmt.Sprintf("mut %s := unsafe { %s }", rname, cp))
			}
		}
	}
	tparams := ""
	if sig.TypeParams().Len() > 0 {
		var ps []string
		for i := 0; i < sig.TypeParams().Len(); i++ {
			ps = append(ps, tpName(sig.TypeParams().At(i)))
		}
		for i := 0; i < sig.Params().Len(); i++ {
			if isDuckParam(sig.Params().At(i)) {
				ps = append(ps, duckTP(sig, i))
			}
		}
		tparams = "[" + strings.Join(ps, ", ") + "]"
	}
	t.markShimIfaceMutParams(obj)
	t.closureCaps = closureCapturedObjs(t.info, d.Body)
	params, pcopies := t.paramList(sig, d.Type.Params)
	copies = append(copies, pcopies...)
	ret := t.resultString(sig)
	pub := ""
	if (ast.IsExported(d.Name.Name) || sig.Recv() != nil) && t.pkg.Name() != "main" {
		// methods are always pub: wrappers in other modules forward
		// promoted unexported ones (Go interfaces with unexported methods)
		pub = "pub "
	}
	if linknamePub[t.pkg.Path()+"."+d.Name.Name] {
		pub = "pub " // pushed to another package via go:linkname
	}
	if name == "main" && sig.Recv() == nil {
		pub = ""
		if t.pkg.Name() == "main" {
			// Go ends the process when main returns; V would wait in exit
			// handlers while goroutine threads still run on freed state
			t.imports["go2v"] = true
			// a const: V initializes consts before globals, so package-var
			// initializers already see main's type_idx table
			t.addHelper("tixhook", "const go2v_tix_hook_set = go2v.set_tix_hook(fn (x go2v.Any) int {\n\treturn x.type_idx()\n})\n")
			copies = append(copies, "defer { go2v.main_exit() }")
		}
	}
	if sig.Recv() != nil {
		if fname, ok := t.pmapMethodFunc(obj); ok {
			// V cannot attach methods to a PMap alias; emit a free function
			r := strings.TrimSuffix(strings.TrimPrefix(recv, "("), ") ")
			r = strings.TrimPrefix(r, "mut ")
			rn, _ := derefType(sig.Recv().Type()).(*types.Named)
			if rn != nil && genericNonStructRecv(rn) {
				var tps []string
				for i := 0; i < rn.TypeParams().Len(); i++ {
					tps = append(tps, tpName(rn.TypeParams().At(i)))
				}
				tparams = "[" + strings.Join(tps, ", ") + "]"
			}
			if _, isFnT := sig.Recv().Type().Underlying().(*types.Signature); isFnT {
				// a func value is read only: no receiver copy
			} else if _, isPtr := sig.Recv().Type().(*types.Pointer); isPtr {
				// *M receivers may replace the map (*s = make(M)): the caller's
				// variable is passed as a mut param
				// variable is passed by address and written back on return
				if f := strings.SplitN(r, " ", 2); len(f) == 2 && f[0] != "_" {
					nm := strings.TrimSuffix(f[0], "_")
					cp := t.copyName(nm)
					r = cp + " &" + f[1]
					copies = append(copies, "mut "+nm+" := unsafe { *"+cp+" }", "defer { unsafe { *"+cp+" = "+nm+" } }")
				}
			} else if f := strings.SplitN(r, " ", 2); len(f) == 2 && f[0] != "_" && !strings.HasSuffix(f[0], "_") {
				// PMap operations need a mut receiver variable
				cp := t.copyName(f[0])
				r = cp + " " + f[1]
				copies = append(copies, "mut "+f[0]+" := unsafe { "+cp+" }")
			}
			if params != "" {
				params = r + ", " + params
			} else {
				params = r
			}
			recv = ""
			name = fname
		}
	}
	if recv != "" && name == "str" && params == "" && ret == " string" {
		// V 0.5.3's recursive-str() checker is exponential in the control
		// flow of a str() body (go_regexp_syntax Regexp.String: >13 GB):
		// keep str() a one-line forwarder to a plain function
		r := strings.TrimSuffix(strings.TrimPrefix(recv, "("), ") ")
		f := strings.SplitN(r, " ", 3)
		mutKw := ""
		if f[0] == "mut" {
			mutKw = "mut "
			f = f[1:]
		} else {
			f = strings.SplitN(r, " ", 2)
		}
		rn, rty := f[0], f[len(f)-1]
		if rn == "_" {
			rn = "go2v_r"
		}
		bare := strings.TrimPrefix(recvBase, "&")
		tps := ""
		if i := strings.Index(bare, "["); i >= 0 {
			tps = bare[i:]
			bare = bare[:i]
		}
		fname := "go2v_strb_" + strings.ToLower(mangle(bare))
		t.p("%sfn %sstr() string {", pub, strings.Replace(recv, "(_ ", "("+rn+" ", 1))
		t.p("\treturn %s%s(%s%s)", fname, tps, mutKw, rn)
		t.p("}")
		t.p("")
		recv = ""
		name = fname
		tparams = tps
		params = mutKw + rn + " " + rty
		pub = ""
	}
	t.p("%sfn %s%s%s(%s)%s {", pub, recv, name, tparams, params, ret)
	if body, ok := funcBodyOverrides[t.pkg.Path()+"."+d.Name.Name+"@"+filepath.Base(t.fset.File(d.Pos()).Name())]; ok {
		for _, l := range strings.Split(body, "\n") {
			t.p("\t%s", l)
		}
		t.p("}")
		t.p("")
		return
	}
	bodyStart := t.out.Len()
	t.ind++
	ctx := &funcCtx{sig: sig, result: isResultSig(sig)}
	t.fn = ctx
	for _, c := range copies {
		t.p("%s", c)
	}
	// named results
	if sig.Results().Len() > 0 && sig.Results().At(0).Name() != "" {
		for i := 0; i < sig.Results().Len(); i++ {
			r := sig.Results().At(i)
			ctx.named = append(ctx.named, r)
			if r.Name() == "_" && t.objName(r) == "_" {
				continue
			}
			if t.boxed[r] {
				t.p("%s", t.defineLine(r, t.zeroValue(r.Type())))
				t.errVar[r] = isErrorType(r.Type())
				continue
			}
			if isErrorType(r.Type()) {
				t.p("mut %s := IError(none)", t.objName(r))
				t.errVar[r] = true
				continue
			}
			t.p("mut %s := %s", t.objName(r), t.zeroValue(r.Type()))
		}
	}
	t.emitDeferSetup(d.Body)
	savedRedo := t.redoVLabel // labels do not reach into other function bodies
	t.redoVLabel = ""
	t.redoWrapped = false
	t.stmtList(d.Body.List)
	t.redoVLabel = savedRedo
	if t.redoWrapped && (hasTopLabel(d.Body.List) || !endsInReturn(d.Body.List)) {
		// the wrapper is a breakable-looking `for {}`: V demands a terminator
		t.p("panic('go2v: unreachable')")
		t.redoWrapped = false
	}
	if len(ctx.named) > 0 && !terminates(d.Body.List) {
		t.emitReturn(&ast.ReturnStmt{})
	} else if sig.Results().Len() > 0 && (endsInfiniteFor(d.Body.List) || endsSelect(d.Body.List)) {
		// e.g. a final `for {}`: Go knows it never falls through, V does not
		t.p("panic('go2v: unreachable')")
	}
	t.ind--
	t.p("}")
	t.p("")
	if name == "msg" && sig.Recv() != nil && len(d.Recv.List) > 0 && len(d.Recv.List[0].Names) > 0 && !strings.Contains(recvBase, "[") {
		// V 0.5.3 reports `ce.str()` inside msg() as a recursive str()
		// call: call str()'s body function directly
		if rn, ok := derefType(sig.Recv().Type()).(*types.Named); ok {
			for i := 0; i < rn.NumMethods(); i++ {
				if m := rn.Method(i); isStringMethod(m) {
					if _, ptr := m.Type().(*types.Signature).Recv().Type().(*types.Pointer); ptr {
						break
					}
					rv := t.objName(t.info.Defs[d.Recv.List[0].Names[0]])
					fname := "go2v_strb_" + strings.ToLower(mangle(strings.TrimPrefix(recvBase, "&")))
					body := t.out.Bytes()[bodyStart:]
					nb := strings.ReplaceAll(string(body), " "+rv+".str()", " "+fname+"("+rv+")")
					t.out.Truncate(bodyStart)
					t.out.WriteString(nb)
					break
				}
			}
		}
	}
	if sig.Recv() != nil && (name == "str" || strings.HasPrefix(name, "go2v_strb_")) && isStringMethod(obj) {
		// marks implementers of String-only interfaces (see stringerOnly)
		mrecv := "_ " + recvBase
		if _, isPtr := sig.Recv().Type().(*types.Pointer); isPtr {
			mrecv = "_ &" + recvBase
		}
		t.p("pub fn (%s) go2v_stringer() {}", mrecv)
		t.p("")
		_, fnRecv := derefType(sig.Recv().Type()).Underlying().(*types.Signature)
		if !strings.Contains(recvBase, "[") && !t.mutRecvMethods[obj] && !fnRecv {
			if _, isPtr := sig.Recv().Type().(*types.Pointer); isPtr {
				t.keepCast("go2v.Stringer", "unsafe { &"+recvBase+"(nil) }")
			} else {
				t.keepCast("go2v.Stringer", t.zeroValue(sig.Recv().Type()))
			}
		}
	}
	t.fn = nil
}

// closureCapturedObjs lists the objects referenced inside function literals
// and defer statements of body.
func closureCapturedObjs(info *types.Info, body *ast.BlockStmt) map[types.Object]bool {
	res := map[types.Object]bool{}
	if body == nil {
		return res
	}
	ast.Inspect(body, func(n ast.Node) bool {
		switch n.(type) {
		case *ast.FuncLit, *ast.DeferStmt, *ast.GoStmt:
			ast.Inspect(n, func(m ast.Node) bool {
				if id, isID := m.(*ast.Ident); isID {
					if o := info.Uses[id]; o != nil {
						res[o] = true
					}
				}
				return true
			})
			return false
		}
		return true
	})
	return res
}

func (t *pkgT) paramList(sig *types.Signature, fl *ast.FieldList) (string, []string) {
	var parts, copies []string
	ps := sig.Params()
	for i := 0; i < ps.Len(); i++ {
		v := ps.At(i)
		name := t.objName(v)
		if v.Name() == "" || v.Name() == "_" {
			name = fmt.Sprintf("_p%d", i)
			name = fmt.Sprintf("arg%d_", i)
		}
		ty := v.Type()
		typ := t.vType(ty)
		if sig.Recv() != nil {
			// V fails to match an interface method whose implementation
			// takes a fn-type alias with a struct param; spell it inline.
			typ = t.paramVType(ty)
		}
		if sig.Variadic() && i == ps.Len()-1 {
			typ = "..." + t.variadicElemV(ty.(*types.Slice).Elem(), sig.Recv() != nil)
		}
		if sig.Recv() != nil && sig.Variadic() && i == ps.Len()-1 && !t.shimMutParm[v] {
			el := ty.(*types.Slice).Elem()
			if n, ok := types.Unalias(el).(*types.Named); ok && n.TypeParams().Len() == 0 {
				if fs, isSig := n.Underlying().(*types.Signature); isSig {
					// spelled-out variadic (variadicElemV): the body works
					// on the alias-typed slice like everywhere else
					cp := t.copyName(name)
					parts = append(parts, cp+" "+typ)
					copies = append(copies, fmt.Sprintf("%s%s := %s.map(fn (e %s) %s { return e })", t.mutKw(v), name, cp, t.vType(fs), t.vType(el)))
					continue
				}
			}
		}
		if isDuckParam(v) {
			// V cannot check generic interfaces: the parameter becomes an
			// extra type parameter (duck-typed method calls)
			cp := t.copyName(name)
			parts = append(parts, cp+" "+duckTP(sig, i))
			if t.duckLetters == nil {
				t.duckLetters = map[types.Object]string{}
			}
			t.duckLetters[v] = duckTP(sig, i)
			copies = append(copies, fmt.Sprintf("mut %s := %s", name, cp))
			continue
		}
		forced := t.shimMutParm[v]
		switch {
		case forced && t.copyParm[v]:
			// the interface wants a mut param; re-alias into a plain
			// mutable local: `mut p := unsafe { p_ }` would type p as
			// &[]u8 in V, breaking by-value uses
			cp := t.copyName(name)
			parts = append(parts, "mut "+cp+" "+typ)
			if types.IsInterface(ty) {
				copies = append(copies, fmt.Sprintf("mut %s := %s", name, cp)) // interfaces cannot be instantiated empty
			} else {
				copies = append(copies, fmt.Sprintf("mut %s := %s{}", name, typ))
				copies = append(copies, fmt.Sprintf("%s = unsafe { %s }", name, cp))
			}
		case forced:
			parts = append(parts, "mut "+name+" "+typ)
		case t.copyParm[v]:
			cp := t.copyName(name)
			parts = append(parts, cp+" "+typ)
			if sig.Variadic() && i == ps.Len()-1 {
				copies = append(copies, fmt.Sprintf("mut %s := unsafe { %s }", name, cp))
			} else {
				copies = append(copies, fmt.Sprintf("mut %s := %s", name, t.aliasIfRef(cp, ty)))
			}
		case t.mutParam[v]:
			if p, ok := ty.(*types.Pointer); ok {
				typ = t.vType(p.Elem())
				t.markDerefd(v)
				if typ == "strings.Builder" && t.closureCaps[v] {
					// V closures copy a captured mut array-backed param
					// (strings.Builder is []u8): capture a pointer instead
					cp := t.copyName(name)
					parts = append(parts, "mut "+cp+" "+typ)
					copies = append(copies, fmt.Sprintf("mut %s := unsafe { &%s }", name, cp))
					continue
				}
			}
			if strings.HasPrefix(typ, "&go2v.PMap[") {
				// V 0.5.3 passes &&PMap to a mut-receiver method called on a
				// `mut m &go2v.PMap[..]` param: go through a local
				cp := t.copyName(name)
				parts = append(parts, "mut "+cp+" "+typ)
				copies = append(copies, fmt.Sprintf("mut %s := unsafe { %s }", name, cp))
				continue
			}
			parts = append(parts, "mut "+name+" "+typ)
		default:
			parts = append(parts, name+" "+typ)
		}
	}
	return strings.Join(parts, ", "), copies
}

// markShimIfaceMutParams forces a V-mut first parameter on methods that
// implement a shim interface whose V signature declares it mut (recorded
// as "pkg.Iface.Method" in stdMutCalls, e.g. io.Reader.Read). V matches
// interfaces structurally, so the implementer's param mut-ness must equal
// the interface's.
// markShimIfaceMutParams forces a V-mut first parameter on methods that
// implement a shim interface whose V signature declares it mut.
func (t *pkgT) markShimIfaceMutParams(obj *types.Func) {
	if t.shimIfaceMutParam(obj, 0) {
		if t.shimMutParm == nil {
			t.shimMutParm = map[types.Object]bool{}
		}
		t.shimMutParm[obj.Type().(*types.Signature).Params().At(0)] = true
	}
}

// shimIfaceMutParam reports whether parameter idx of method m (which may be
// a promoted method) must be V-mut because m implements a shim interface
// whose V signature declares that param mut (stdMutCalls key
// "pkg.Iface.Method" marks the first parameter). V matches interfaces
// structurally, so the implementer's param mut-ness must equal the
// interface's.
func (t *pkgT) shimIfaceMutParam(m *types.Func, idx int) bool {
	sig := m.Type().(*types.Signature)
	if sig == nil || sig.Recv() == nil || idx != 0 {
		return false
	}
	// The receiver type as Go declares it already carries the right method
	// set (*T includes value-receiver methods); also try the pointer for
	// value-receiver implementers, which V always passes as references.
	if t.prog.shimMutIfaces == nil {
		t.prog.shimMutIfaces = t.prog.collectShimMutIfaces()
	}
	cands := t.prog.shimMutIfaces[m.Name()]
	if len(cands) == 0 {
		return false
	}
	recvT := sig.Recv().Type()
	ptrT := types.NewPointer(derefType(recvT))
	for _, iface := range cands {
		if types.Implements(recvT, iface) || types.Implements(ptrT, iface) {
			return true
		}
	}
	return false
}

// shimIfaceImpl reports whether method m implements a method of an
// exported shim interface (its V signature must match the shim's).
func (t *pkgT) shimIfaceImpl(m *types.Func) bool {
	sig := m.Type().(*types.Signature)
	if sig == nil || sig.Recv() == nil || !m.Exported() {
		return false
	}
	t.prog.shimIfMu.Lock()
	if t.prog.shimIfaces == nil {
		t.prog.shimIfaces = map[string][]*types.Interface{}
		for _, pk := range t.prog.Pkgs {
			if pk.Mode != modeShim || pk.Types == nil {
				continue
			}
			for _, tname := range pk.Types.Scope().Names() {
				tn, isTN := pk.Types.Scope().Lookup(tname).(*types.TypeName)
				if !isTN || !tn.Exported() {
					continue
				}
				if iface, ok := tn.Type().Underlying().(*types.Interface); ok {
					for i := 0; i < iface.NumMethods(); i++ {
						n := iface.Method(i).Name()
						t.prog.shimIfaces[n] = append(t.prog.shimIfaces[n], iface)
					}
				}
			}
		}
	}
	cands := t.prog.shimIfaces[m.Name()]
	t.prog.shimIfMu.Unlock()
	recvT := sig.Recv().Type()
	ptrT := types.NewPointer(derefType(recvT))
	for _, iface := range cands {
		if types.Implements(recvT, iface) || types.Implements(ptrT, iface) {
			return true
		}
	}
	return false
}

// collectShimMutIfaces indexes, by method name, the exported shim
// interfaces whose method of that name mutates its receiver
// (stdMutCalls), so shimIfaceMutParam need not rescan every shim scope.
func (p *Program) collectShimMutIfaces() map[string][]*types.Interface {
	res := map[string][]*types.Interface{}
	for _, pk := range p.Pkgs {
		if pk.Mode != modeShim || pk.Types == nil {
			continue
		}
		for _, tname := range pk.Types.Scope().Names() {
			tn, isTN := pk.Types.Scope().Lookup(tname).(*types.TypeName)
			if !isTN || !tn.Exported() {
				continue
			}
			iface, isIface := tn.Type().Underlying().(*types.Interface)
			if !isIface {
				continue
			}
			for i := 0; i < iface.NumMethods(); i++ {
				im := iface.Method(i)
				if stdMutCalls[pk.Path+"."+tn.Name()+"."+im.Name()] {
					res[im.Name()] = append(res[im.Name()], iface)
				}
			}
		}
	}
	return res
}

// skippedStdMethod reports whether m matches a skipFuncs entry
// ("pkg.Func" or "pkg.Type.Method"), including promoted methods whose base
// was skipped: their forwarders would call a function that was not emitted.
func (t *pkgT) skippedStdMethod(m *types.Func) bool {
	sig := m.Type().(*types.Signature)
	if sig == nil {
		return false
	}
	if sig.Recv() == nil {
		return skipFuncs[m.Pkg().Path()+"."+m.Name()]
	}
	recv := derefType(sig.Recv().Type())
	named, ok := recv.(*types.Named)
	if !ok || named.Obj().Pkg() == nil {
		return false
	}
	if skipFuncs[named.Obj().Pkg().Path()+"."+named.Obj().Name()+"."+m.Name()] {
		return true
	}
	// a shim struct type without the method (go_time.Time_.append_binary)
	if pk := t.prog.pkgOf(named.Obj().Pkg()); pk != nil && (pk.Mode == modeShim || pk.Mode == modeMapped) && !types.IsInterface(named) {
		key := named.Obj().Pkg().Path() + "." + named.Obj().Name()
		if vt, mapped := stdTypes[key]; !mapped {
			if pk.Mode == modeShim {
				return !shimHasMethod(pk.VMod, stripMod(t.vType(named)), t.objName(m))
			}
		} else if _, tmpl := stdMethods[key+"."+m.Name()]; !tmpl {
			// mapped onto a go2v type (os.File -> go2v.File) lacking it
			vt = strings.TrimPrefix(vt, "&")
			if i := strings.IndexByte(vt, '.'); i > 0 && vt[:i] == "go2v" && !strings.ContainsAny(vt, "[]") {
				return !shimHasMethod("go2v", vt[i+1:], t.objName(m))
			}
		}
	}
	return false
}

var shimMethodCache = map[string]map[string]bool{}

var shimMutMethodCache = map[string]map[string]bool{}

// shimImplMut reports whether a non-interface type of a hand-written shim
// package implements iface with a mut receiver for m.
func (t *pkgT) shimImplMut(m *types.Func, iface *types.Interface) bool {
	if t.prog.shimMutImpl == nil {
		t.prog.shimMutImpl = map[*types.Func]bool{}
	}
	if r, ok := t.prog.shimMutImpl[m]; ok {
		return r
	}
	res := false
	for _, pk := range t.prog.Pkgs {
		if pk.Mode != modeShim || pk.Types == nil || res {
			continue
		}
		ms := shimMutMethods(pk.VMod)
		if len(ms) == 0 {
			continue
		}
		sc := pk.Types.Scope()
		for _, n := range sc.Names() {
			tn, ok := sc.Lookup(n).(*types.TypeName)
			if !ok || types.IsInterface(tn.Type()) {
				continue
			}
			if !types.Implements(types.NewPointer(tn.Type()), iface) {
				continue
			}
			saved := t.imports
			t.imports = map[string]bool{} // (mut analysis runs before imports exist)
			vn := stripMod(t.vType(tn.Type()))
			t.imports = saved
			if ms[vn+"."+t.objName(m)] {
				res = true
				break
			}
		}
	}
	t.prog.shimMutImpl[m] = res
	return res
}

// shimHasMethod reports whether hand-written shim module vmod declares
// method name on type tn.
func shimHasMethod(vmod, tn, name string) bool {
	ms, ok := shimMethodCache[vmod]
	if !ok {
		ms = map[string]bool{}
		re := regexp.MustCompile(`(?m)^pub fn \((?:mut )?\w+ &?(\w+)\) (\w+)\(`)
		ents, _ := fs.ReadDir(vlib, "vlib/"+vmod)
		for _, e := range ents {
			b, err := fs.ReadFile(vlib, "vlib/"+vmod+"/"+e.Name())
			if err != nil {
				continue
			}
			for _, m := range re.FindAllStringSubmatch(string(b), -1) {
				ms[m[1]+"."+m[2]] = true
			}
		}
		shimMethodCache[vmod] = ms
	}
	if len(ms) == 0 {
		return true // unknown layout: assume present
	}
	return ms[tn+"."+name]
}

func (t *pkgT) aliasIfRef(v string, ty types.Type) string {
	if isTypeParam(ty) {
		return "unsafe { " + v + " }" // an instance may be a slice
	}
	switch ty.Underlying().(type) {
	case *types.Slice, *types.Map, *types.Pointer, *types.Struct:
		// (a struct copy is shallow in Go too: its slices keep sharing)
		return "unsafe { " + v + " }"
	}
	return v
}

func isResultSig(sig *types.Signature) bool {
	r := sig.Results()
	return r.Len() > 0 && isErrorType(r.At(r.Len()-1).Type())
}

func isErrorType(tt types.Type) bool {
	return types.Identical(tt, types.Universe.Lookup("error").Type())
}

func (t *pkgT) resultString(sig *types.Signature) string {
	r := sig.Results()
	n := r.Len()
	prefix := ""
	if isResultSig(sig) {
		prefix = "!"
		n--
	}
	var ts []string
	for i := 0; i < n; i++ {
		if n > 1 && isErrorType(r.At(i).Type()) {
			// V rejects IError inside a multi-return
			t.imports["go2v"] = true
			ts = append(ts, "go2v.ErrV")
			continue
		}
		rt := t.vType(r.At(i).Type())
		if n == 1 && headerRefSig(sig) {
			rt = "&" + rt // like go_net_http.ResponseWriter.header
		}
		if n, ok := types.Unalias(r.At(i).Type()).(*types.Named); ok && !t.ifaceSig && sig.Recv() != nil {
			if u, isFn := n.Underlying().(*types.Signature); isFn && !isIterSeq(n) {
				// V never matches an interface method returning a fn alias
				// against an implementation returning the same alias:
				// implementations spell the fn type inline
				rt = t.vType(u)
			}
		}
		if _, isFn := r.At(i).Type().(*types.Signature); isFn && (t.inSigType > 0 || n > 1) && !t.ifaceSig {
			// V cannot parse a fn type returning an inline fn type (and
			// V 0.5.3 does not match the alias against the inline spelling
			// of a func literal's multi-return)
			rt = t.elemType(r.At(i).Type())
		}
		if _, isFn := r.At(i).Type().(*types.Signature); isFn && t.ifaceSig {
			// V misparses `m() fn ()` in an interface (the method reads as
			// returning void): name the fn type
			al := "Go2vFnT" + mangleFn(rt)
			t.addHelper("fnt_"+al, "pub type "+al+" = "+rt+"\n")
			rt = al
		}
		ts = append(ts, rt)
	}
	switch len(ts) {
	case 0:
		if prefix == "" {
			return ""
		}
		return " " + prefix
	case 1:
		return " " + prefix + ts[0]
	}
	return " " + prefix + "(" + strings.Join(ts, ", ") + ")"
}

// paramVType renders a parameter type; named fn types are spelled inline
// (V fails to match interface methods whose implementation takes a fn-type
// alias), consistently in methods, interfaces, nil stubs and forwarders.
func (t *pkgT) paramVType(ty types.Type) string {
	if a, ok := ty.(*types.Alias); ok && !isIterSeq(ty) {
		if u, isSig := types.Unalias(a).(*types.Signature); isSig {
			return t.vType(u) // alias of a func type: spelled inline too
		}
	}
	if n, ok := types.Unalias(ty).(*types.Named); ok && !isIterSeq(n) {
		if _, isSig := n.Underlying().(*types.Signature); isSig {
			return t.vType(n.Underlying())
		}
	}
	return t.vType(ty)
}

func (t *pkgT) sigString(sig *types.Signature, withFn bool) string {
	return t.sigString2(sig, withFn, false)
}

// sigString2 renders sig; named gives unnamed parameters a name, which V
// requires on functions with bodies.
func (t *pkgT) sigString2(sig *types.Signature, withFn, named bool) string {
	mut0 := t.sigMut0
	t.sigMut0 = false // nested fn types render plainly
	defer func() { t.sigMut0 = mut0 }()
	erase := t.eraseTP
	t.eraseTP = false // nested fn types keep their types
	defer func() { t.eraseTP = erase }()
	var ps []string
	for i := 0; i < sig.Params().Len() && !named; i++ {
		// V cannot parse an unnamed `&T` parameter after the first one
		pt := t.vType(sig.Params().At(i).Type())
		// nor (in some contexts) `fn (T, U)` where T is declared later or
		// is IError: name every parameter of multi-parameter fn types
		if i > 0 {
			named = true
		}
		// V reads `fn (map[K]V)` as a parameter named map
		if strings.HasPrefix(pt, "map[") || strings.HasPrefix(pt, "chan ") {
			named = true
		}
	}
	for i := 0; i < sig.Params().Len(); i++ {
		v := sig.Params().At(i)
		ty := t.paramVType(v.Type())
		if sig.Variadic() && i == sig.Params().Len()-1 {
			ty = "..." + t.variadicElemV(v.Type().(*types.Slice).Elem(), sig.Recv() != nil || t.ifaceSig)
		}
		if erase && erasableTP(v.Type()) && !(sig.Variadic() && i == sig.Params().Len()-1) {
			ty = "voidptr" // see erasedTPParam
		}
		if strings.HasPrefix(ty, "map[") && strings.Contains(ty, "]&") {
			// V 0.5.3 misreads a `map[K]&T` parameter of a fn type as &T
			ty = t.mapAlias(ty)
		}
		if i == 0 && mut0 {
			ty = "mut " + ty // interface method implemented with a shim-forced mut param
		}
		if v.Name() != "" && v.Name() != "_" && !t.sigNoNames {
			pn := safeIdent(snake(v.Name()))
			if modPrefixed(ty, pn) {
				pn += "_" // `ast ast.Node`: the name would hide the module
			}
			ps = append(ps, pn+" "+ty)
		} else if named {
			ps = append(ps, fmt.Sprintf("p%d_ %s", i, ty))
		} else {
			ps = append(ps, ty)
		}
	}
	s := "(" + strings.Join(ps, ", ") + ")" + t.resultString(sig)
	if withFn {
		return "fn " + s
	}
	return s
}

// WriteDir writes a result into outDir.
func (r *Result) WriteDir(outDir string) error {
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		return err
	}
	for name, src := range r.Files {
		p := filepath.Join(outDir, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			return err
		}
		if err := os.WriteFile(p, []byte(src), 0o644); err != nil {
			return err
		}
	}
	return nil
}

// needsErrBox reports whether values of the named error type must be wrapped
// in a struct before conversion to IError (V only supports structs there).
func (t *pkgT) needsErrBox(named *types.Named) bool {
	_, isStruct := named.Underlying().(*types.Struct)
	_, isIface := named.Underlying().(*types.Interface)
	return !isStruct && !isIface
}

// errBoxOf returns the V box type for ty when ty is a non-struct error type.
func (t *pkgT) errBoxOf(ty types.Type) (string, bool) {
	named, ok := ty.(*types.Named)
	if !ok || !t.needsErrBox(named) || !t.implementsError(named) {
		return "", false
	}
	return t.vType(named) + "ErrBox", true
}

// toError converts a V expression of concrete Go type from to IError.
func (t *pkgT) toError(v string, from types.Type) string {
	if box, ok := t.errBoxOf(from); ok {
		return "IError(" + box + "{v: " + v + "})"
	}
	if p, ok := from.(*types.Pointer); ok {
		if box, ok := t.errBoxOf(p.Elem()); ok {
			// *T of a non-struct error type: box the value it points to
			return "IError(" + box + "{v: unsafe { *(" + v + ") }})"
		}
	}
	if _, isStruct := from.Underlying().(*types.Struct); isStruct && isIdentLike(v) && v != "err" {
		// a for-in value: V's escape check wants an rvalue copy
		t.imports["go2v"] = true
		return "IError(go2v.cp(" + v + "))"
	}
	return "IError(" + v + ")"
}

func endsInfiniteFor(list []ast.Stmt) bool {
	if len(list) == 0 {
		return false
	}
	last := list[len(list)-1]
	for {
		l, ok := last.(*ast.LabeledStmt)
		if !ok {
			break
		}
		last = l.Stmt
	}
	f, ok := last.(*ast.ForStmt)
	return ok && f.Cond == nil
}

// skippedFunc reports whether d is listed in skipFuncs ("pkg.Func" or
// "pkg.Type.Method").
func (t *pkgT) skippedFunc(d *ast.FuncDecl) bool {
	key := t.pkg.Path() + "."
	if d.Recv != nil && len(d.Recv.List) == 1 {
		rt := d.Recv.List[0].Type
		if st, ok := rt.(*ast.StarExpr); ok {
			rt = st.X
		}
		switch g := rt.(type) {
		case *ast.IndexExpr:
			rt = g.X
		case *ast.IndexListExpr:
			rt = g.X
		}
		id, ok := rt.(*ast.Ident)
		if !ok {
			return false
		}
		key += id.Name + "."
	}
	return skipFuncs[key+d.Name.Name]
}

// looksLiteral reports whether a rendered V expression is a bare literal,
// which V types by default (int, f64, string) instead of the Go type.
func looksLiteral(v string) bool {
	if v == "" {
		return false
	}
	switch c := v[0]; {
	case c == '\'' || c == '"':
		// one string literal (its bytes may contain parentheses)
		j := 1
		for ; j < len(v) && v[j] != c; j++ {
			if v[j] == '\\' {
				j++
			}
		}
		if j == len(v)-1 {
			return true
		}
		return !strings.ContainsAny(v[1:], "(")
	case c >= '0' && c <= '9', c == '-', c == '`':
		return !strings.ContainsAny(v[1:], "(")
	}
	return v == "true" || v == "false"
}

// globalizeDependents makes a package var a __global when its initializer
// reads a __global: V initializes consts before the module init that sets
// the __globals, so such a const would see the zero value.
func (t *pkgT) globalizeDependents() {
	for changed := true; changed; {
		changed = false
		for _, f := range t.files {
			for _, d := range f.Decls {
				gd, ok := d.(*ast.GenDecl)
				if !ok || gd.Tok != token.VAR {
					continue
				}
				for _, sp := range gd.Specs {
					vs := sp.(*ast.ValueSpec)
					for i, id := range vs.Names {
						obj := t.info.Defs[id]
						if obj == nil || t.globals[obj] || i >= len(vs.Values) {
							continue
						}
						ast.Inspect(vs.Values[i], func(n ast.Node) bool {
							if r, ok := n.(*ast.Ident); ok {
								if u, ok := t.info.Uses[r].(*types.Var); ok && t.globals[u] && !t.globals[obj] {
									t.globals[obj] = true
									changed = true
								}
							}
							return true
						})
					}
				}
			}
		}
	}
}

// endsSelect reports a final (possibly labeled) select: its V lowering is an
// if-chain or loop that V does not see as terminating.
func endsSelect(list []ast.Stmt) bool {
	if len(list) == 0 {
		return false
	}
	st := list[len(list)-1]
	if l, ok := st.(*ast.LabeledStmt); ok {
		st = l.Stmt
	}
	_, ok := st.(*ast.SelectStmt)
	return ok
}

// isStringMethod reports a `String() string` method.
func isStringMethod(f *types.Func) bool {
	sig, ok := f.Type().(*types.Signature)
	return ok && f.Name() == "String" && sig.Params().Len() == 0 && sig.Results().Len() == 1 &&
		types.Identical(sig.Results().At(0).Type(), types.Typ[types.String])
}

// stringerOnly reports an interface whose method set is just String() string.
// V counts builtin types (with their builtin str()) as implementers of such an
// interface and miscompiles their string conversions, so the V interface gets
// a marker method that only translated String methods provide.
func stringerOnly(u *types.Interface) bool {
	return u.NumMethods() == 1 && isStringMethod(u.Method(0))
}

func isMapType(tt types.Type) bool {
	_, ok := tt.Underlying().(*types.Map)
	return ok
}

// shimIOEmbeds lists the io shim interfaces (io.Reader, io.ReadWriter, ...)
// that Go interface u implements without embedding them: V converts one
// interface to another only along embedding, so they are embedded too
// (a duplicate of an explicit method is accepted).
func (t *pkgT) shimIOEmbeds(u *types.Interface) []string {
	pk := t.prog.byPath["io"]
	if pk == nil || pk.Mode != modeShim || u.Empty() {
		return nil
	}
	embedded := map[types.Type]bool{}
	for i := 0; i < u.NumEmbeddeds(); i++ {
		embedded[u.EmbeddedType(i)] = true
	}
	var out []string
	for _, n := range []string{"Reader", "Writer", "Closer", "ReadWriter", "ReadCloser", "WriteCloser", "ReadWriteCloser"} {
		tn, ok := pk.Types.Scope().Lookup(n).(*types.TypeName)
		if !ok || embedded[tn.Type()] {
			continue
		}
		it := tn.Type().Underlying().(*types.Interface)
		if !types.Implements(u, it) {
			continue
		}
		viaEmbed := false
		for j := 0; j < u.NumExplicitMethods(); j++ {
			// an own immutable method of the same name conflicts with the
			// shim's mut one once another interface embeds both
			if m := u.ExplicitMethod(j); it.NumMethods() > 0 && !t.ifaceMethodMut(m) {
				for k := 0; k < it.NumMethods(); k++ {
					if it.Method(k).Name() == m.Name() && shimIfaceMethodMut(pk.VMod, n, snake(m.Name())) {
						viaEmbed = true
					}
				}
			}
		}
		for e := range embedded {
			if eu, ok := e.Underlying().(*types.Interface); ok && types.Implements(eu, it) {
				viaEmbed = true // the embedded interface carries it already
			}
		}
		if !viaEmbed {
			out = append(out, t.vType(tn.Type()))
		}
	}
	return out
}

// promotedImplementerAny is promotedImplementer over m's package and every
// translated package (a channel type in another package embedding
// *BaseChannel implements channels.Channel through the promoted method).
func (p *Program) promotedImplementerAny(home *types.Package, iface *types.Interface, obj types.Object) bool {
	if promotedImplementer(home, iface, obj) {
		return true
	}
	key := promoKey{iface, obj}
	if r, ok := p.promoCache[key]; ok {
		return r
	}
	r := false
	for _, pk := range p.Pkgs {
		if pk.Types != nil && pk.Types != home && pk.Mode == modeTranslate && promotedImplementer(pk.Types, iface, obj) {
			r = true
			break
		}
	}
	if p.promoCache == nil {
		p.promoCache = map[promoKey]bool{}
	}
	p.promoCache[key] = r
	return r
}

type promoKey struct {
	iface *types.Interface
	obj   types.Object
}

// promotedImplementer reports whether a named type of pkg implements iface
// with method obj promoted through embedding.
func promotedImplementer(pkg *types.Package, iface *types.Interface, obj types.Object) bool {
	sc := pkg.Scope()
	for _, n := range sc.Names() {
		tn, ok := sc.Lookup(n).(*types.TypeName)
		if !ok || types.IsInterface(tn.Type()) {
			continue
		}
		pt := types.NewPointer(tn.Type())
		if !types.Implements(pt, iface) {
			continue
		}
		ms := types.NewMethodSet(pt)
		if sel := ms.Lookup(obj.Pkg(), obj.Name()); sel != nil && sel.Obj() == obj && len(sel.Index()) > 1 {
			return true
		}
	}
	return false
}

// importUsed reports whether a V file body names the module an import
// line brings in. Unused imports are dropped: helpers computed for other
// packages can leave imports behind that close module cycles.
func importUsed(imp, body string) bool {
	f := strings.Fields(imp)
	if len(f) == 0 {
		return false
	}
	alias := f[0]
	if len(f) == 3 && f[1] == "as" {
		alias = f[2]
		if alias == "_" {
			return true
		}
	}
	if i := strings.LastIndex(alias, "."); i >= 0 {
		alias = alias[i+1:]
	}
	// scan code outside string and rune literals and line comments (but
	// inside ${...} interpolations)
	n := len(alias)
	type frame struct {
		q     byte // enclosing string quote
		depth int  // brace depth inside its interpolation
	}
	var stack []frame
	var q byte
	for i := 0; i < len(body); i++ {
		c := body[i]
		if q != 0 {
			switch {
			case c == '\\':
				i++
			case c == q:
				q = 0
			case c == '$' && q != '`' && i+1 < len(body) && body[i+1] == '{':
				stack = append(stack, frame{q: q})
				q = 0
				i++
			}
			continue
		}
		switch {
		case c == '\'' || c == '"' || c == '`':
			q = c
		case c == '{' && len(stack) > 0:
			stack[len(stack)-1].depth++
		case c == '}' && len(stack) > 0:
			if top := &stack[len(stack)-1]; top.depth > 0 {
				top.depth--
			} else {
				q = top.q
				stack = stack[:len(stack)-1]
			}
		case c == '/' && i+1 < len(body) && body[i+1] == '/' && len(stack) == 0:
			for i < len(body) && body[i] != '\n' {
				i++
			}
		case i+n < len(body) && body[i+n] == '.' && body[i:i+n] == alias && (i == 0 || !isIdentByte(body[i-1])) &&
			(i == 0 || body[i-1] != '.' || (i >= 3 && body[i-3:i] == "...")):
			return true
		}
	}
	return false
}

func isIdentByte(c byte) bool {
	return c == '_' || (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9')
}

// blankTypeCheck reports a `var _ I = T{}` / `var _ I = (*T)(nil)` spec:
// a compile-time assertion with no effect at run time (and its throwaway
// instantiations of generic types confuse V's generic code generation).
func (t *pkgT) blankTypeCheck(vs *ast.ValueSpec) bool {
	for _, n := range vs.Names {
		if n.Name != "_" {
			return false
		}
	}
	pure := true
	for _, v := range vs.Values {
		ast.Inspect(v, func(n ast.Node) bool {
			if !pure {
				return false
			}
			switch n := n.(type) {
			case *ast.FuncLit:
				return false
			case *ast.CallExpr:
				if tv, ok := t.info.Types[n.Fun]; !ok || !tv.IsType() {
					pure = false
				}
			}
			return pure
		})
	}
	return pure
}

// inSkippedSpec reports whether e lies in a dropped top-level spec.
func (t *pkgT) inSkippedSpec(e ast.Node) bool {
	if !t.spansSorted {
		sort.Slice(t.skippedSpans, func(i, j int) bool { return t.skippedSpans[i].lo < t.skippedSpans[j].lo })
		t.spansSorted = true
	}
	// spans do not nest: the last one starting at or before e decides
	i := sort.Search(len(t.skippedSpans), func(i int) bool { return t.skippedSpans[i].lo > e.Pos() })
	if i == 0 {
		return false
	}
	sp := t.skippedSpans[i-1]
	return e.End() <= sp.hi
}

// isDuckParam reports a parameter of a generic function typed by an
// instance of a generic interface over its type parameters (binder[H, S]):
// V's generic interfaces crash its checker, so such a parameter becomes an
// extra type parameter and callers pass the concrete value.
func isDuckParam(v *types.Var) bool {
	if o := v.Origin(); o != nil {
		v = o
	}
	n, ok := types.Unalias(v.Type()).(*types.Named)
	if !ok || n.TypeArgs().Len() == 0 || !hasTypeParam(n) {
		return false
	}
	it, ok := n.Underlying().(*types.Interface)
	return ok && it.IsMethodSet() && it.NumMethods() > 0
}

// duckTP names the extra type parameter of duck parameter i: the letters
// after the function's own (V wants one-letter generic names).
func duckTP(sig *types.Signature, i int) string {
	const letters = "TUWXYZABCDEFGHIJKLMNOPQRS"
	k := sig.TypeParams().Len()
	for j := 0; j < i; j++ {
		if isDuckParam(sig.Params().At(j)) {
			k++
		}
	}
	return string(letters[k%len(letters)])
}

// posSpan is a source range (a struct, not [2]token.Pos: the self-hosted V
// build mis-compiles swaps of fixed-array elements in sort helpers).
type posSpan struct{ lo, hi token.Pos }

// anyCastKeepAlive boxes a zero value of each non-struct named type with
// methods into go2v.Any: V's interface-to-Any cast (I_X_as_I_Any) calls
// every implementer's Any cast, but only emits those some code uses
// (missing for e.g. uuid.UUID as a driver.Valuer).
func (t *pkgT) anyCastKeepAlive() []string {
	var out []string
	sc := t.pkg.Scope()
	for _, n := range sc.Names() {
		tn, ok := sc.Lookup(n).(*types.TypeName)
		if !ok || tn.IsAlias() || skipFuncs[t.pkg.Path()+"."+n] {
			continue
		}
		nt, ok := tn.Type().(*types.Named)
		if !ok || nt.TypeParams().Len() > 0 || nt.NumMethods() == 0 {
			continue
		}
		switch u := nt.Underlying().(type) {
		case *types.Basic:
		case *types.Slice:
		case *types.Array:
			if !t.loweredArray(u) {
				continue
			}
		default:
			continue
		}
		if _, pm := t.isPMap(nt); pm {
			continue
		}
		t.imports["go2v"] = true
		z := t.zeroValue(nt)
		if vt := t.vType(nt); !strings.HasPrefix(z, vt+"(") {
			z = vt + "(" + z + ")"
		}
		out = append(out, "{", "\tka := "+z, "\t_ = go2v.Any(ka)", "}")
	}
	return out
}

// genericMethodKeepAlive takes a method value of every method of each
// concrete instance of this package's generic structs: V emits interface
// adapters for every instance that implements an interface but
// instantiates only the methods some code calls on that instance
// (mcp.ClientRequest[*CreateMessageParams].GetSession was missing).
func (t *pkgT) genericMethodKeepAlive() []string {
	vis := t.visiblePkgs()
	nameable := func(tt types.Type) bool {
		ok := true
		var walk func(tt types.Type, d int)
		walk = func(tt types.Type, d int) {
			if !ok || d > 6 {
				ok = false
				return
			}
			switch x := tt.(type) {
			case *types.Basic:
			case *types.Pointer:
				walk(x.Elem(), d+1)
			case *types.Slice:
				walk(x.Elem(), d+1)
			case *types.Map:
				walk(x.Key(), d+1)
				walk(x.Elem(), d+1)
			case *types.Named:
				o := x.Obj()
				if o.Pkg() == nil || hasTypeParam(x) || o.Parent() != o.Pkg().Scope() {
					ok = false
					return
				}
				if o.Pkg() != t.pkg && (!vis[o.Pkg()] || !o.Exported()) {
					ok = false
					return
				}
				for i := 0; i < x.TypeArgs().Len(); i++ {
					walk(x.TypeArgs().At(i), d+1)
				}
			default:
				ok = false
			}
		}
		walk(tt, 0)
		return ok
	}
	seen := map[string]bool{}
	var keys []string
	lines := map[string][]string{}
	for _, pk := range t.prog.Pkgs {
		if pk.Mode != modeTranslate || pk.Info == nil {
			continue
		}
		for _, in := range pk.Info.Instances {
			nt, ok := in.Type.(*types.Named)
			if !ok || nt.Obj().Pkg() == nil || nt.Obj().Parent() != nt.Obj().Pkg().Scope() || nt.Origin().NumMethods() == 0 {
				continue
			}
			if nt.Obj().Pkg() != t.pkg && !(pk.Types == t.pkg && nt.Obj().Exported() && t.mentionsOwnType(nt)) {
				// a foreign generic type instantiated with this package's
				// types (param.Opt[ToolChoiceOptions]): its own package
				// cannot name the instance, so keep it alive here
				continue
			}
			if t.prog.mentionsPruned(nt) {
				continue // pruned with its uses
			}
			if nt.Obj().Pkg() != t.pkg {
				t.modRef(nt.Obj().Pkg())
			}
			if _, st := nt.Underlying().(*types.Struct); !st || !nameable(nt) {
				continue
			}
			if _, pm := t.isPMap(nt); pm {
				continue
			}
			vt := t.vType(nt)
			if seen[vt] {
				continue
			}
			seen[vt] = true
			keys = append(keys, vt)
			// method values alone do not make V emit the instance: calls
			// (never run) do for parameterless methods
			ls := []string{"{", "\tmut ka := &" + vt + "{}", "\tif ka == unsafe { nil } {"}
			for i := 0; i < nt.Origin().NumMethods(); i++ {
				m := nt.Origin().Method(i)
				if skipFuncs[nt.Obj().Pkg().Path()+"."+nt.Obj().Name()+"."+m.Name()] {
					continue
				}
				sig := m.Type().(*types.Signature)
				call := "ka." + t.objName(m) + "()"
				switch {
				case sig.Params().Len() > 0 || sig.Variadic():
					// a call with zero arguments: a method value of a generic
					// instance breaks V's inference in generic closures of
					// other methods (exsync.Set.Iter)
					if args, ok := t.zeroArgs(nt.Method(i), m); ok {
						call = "ka." + t.objName(m) + "(" + args + ")"
						if isResultSig(sig) {
							call += " or { panic(err) }"
						}
						break
					}
					ls = append(ls, "\t\t_ = unsafe { ka."+t.objName(m)+" }")
					continue
				case isResultSig(sig):
					call += " or { panic(err) }"
				}
				switch n := sig.Results().Len(); {
				case isResultSig(sig) && n == 1, n == 0:
					ls = append(ls, "\t\t"+call)
				case isResultSig(sig):
					ls = append(ls, "\t\t"+strings.TrimSuffix(strings.Repeat("_, ", n-1), ", ")+" := "+call)
				case n == 1:
					ls = append(ls, "\t\t_ := "+call)
				default:
					ls = append(ls, "\t\t"+strings.TrimSuffix(strings.Repeat("_, ", n), ", ")+" := "+call)
				}
			}
			ls = append(ls, "\t}", "}")
			lines[vt] = ls
		}
	}
	sort.Strings(keys)
	var out []string
	for _, k := range keys {
		out = append(out, lines[k]...)
	}
	return out
}

// unmappedStdIface reports an interface type of a mapped std package that
// has no V declaration (and no stdTypes spelling).
func (t *pkgT) unmappedStdIface(tt types.Type) (*types.Interface, bool) {
	n, ok := tt.(*types.Named)
	if !ok || n.Obj().Pkg() == nil {
		return nil, false
	}
	if _, mapped := stdTypes[n.Obj().Pkg().Path()+"."+n.Obj().Name()]; mapped {
		switch n.Obj().Pkg().Path() + "." + n.Obj().Name() {
		case "io/fs.FileInfo", "io/fs.DirEntry":
			// mapped onto go2v structs: an embedding interface
			// (sftp.FileInfoUidGid) repeats their methods
			iu, ok := n.Underlying().(*types.Interface)
			return iu, ok
		}
		return nil, false
	}
	pk := t.prog.byPath[n.Obj().Pkg().Path()]
	if pk == nil || pk.Mode != modeMapped {
		return nil, false
	}
	iu, ok := n.Underlying().(*types.Interface)
	return iu, ok
}

// modPrefixed reports whether type string ty names module mod (mod.X).
func modPrefixed(ty, mod string) bool {
	for i := 0; ; {
		j := strings.Index(ty[i:], mod+".")
		if j < 0 {
			return false
		}
		j += i
		if j == 0 {
			return true
		}
		c := ty[j-1]
		if !(c == '_' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '.') {
			return true
		}
		i = j + 1
	}
}

// zeroArgs renders zero-value arguments for instance method im (origin m),
// or false when a parameter cannot take one (mut, variadic only skipped).
func (t *pkgT) zeroArgs(im, m *types.Func) (string, bool) {
	sig := im.Type().(*types.Signature)
	osig := m.Type().(*types.Signature)
	var as []string
	for j := 0; j < sig.Params().Len(); j++ {
		if sig.Variadic() && j == sig.Params().Len()-1 {
			break
		}
		pv := osig.Params().At(j)
		if t.mutParam[pv] || t.shimMutParm[pv] || isDuckParam(pv) {
			return "", false
		}
		pt := sig.Params().At(j).Type()
		if _, isSig := pt.Underlying().(*types.Signature); isSig || types.IsInterface(pt) || hasTypeParam(pt) {
			return "", false
		}
		as = append(as, t.zeroValue(pt))
	}
	return strings.Join(as, ", "), true
}

// fixedOfDyn reports whether ty is a fixed array whose elements hold slices
// or maps (heap values V cannot put in a static C initializer).
func fixedOfDyn(ty types.Type) bool {
	a, ok := ty.Underlying().(*types.Array)
	if !ok {
		return false
	}
	for e := a.Elem(); ; {
		switch u := e.Underlying().(type) {
		case *types.Slice, *types.Map:
			return true
		case *types.Array:
			e = u.Elem()
			continue
		case *types.Struct:
			// a struct element with a slice field (language.parentRel)
			for i := 0; i < u.NumFields(); i++ {
				switch u.Field(i).Type().Underlying().(type) {
				case *types.Slice, *types.Map:
					return true
				}
			}
		}
		return false
	}
}

// mentionsOwnType reports whether a type argument of nt names a type
// declared in this package.
func (t *pkgT) mentionsOwnType(nt *types.Named) bool {
	found := false
	var walk func(tt types.Type, d int)
	walk = func(tt types.Type, d int) {
		if found || d > 6 {
			return
		}
		switch x := tt.(type) {
		case *types.Pointer:
			walk(x.Elem(), d+1)
		case *types.Slice:
			walk(x.Elem(), d+1)
		case *types.Map:
			walk(x.Key(), d+1)
			walk(x.Elem(), d+1)
		case *types.Named:
			if x.Obj().Pkg() == t.pkg {
				found = true
				return
			}
			for i := 0; i < x.TypeArgs().Len(); i++ {
				walk(x.TypeArgs().At(i), d+1)
			}
		}
	}
	for i := 0; i < nt.TypeArgs().Len(); i++ {
		walk(nt.TypeArgs().At(i), 0)
	}
	return found
}

// endsInReturn reports a body whose last statement is a return or panic
// (V rejects code after it as unreachable).
func endsInReturn(list []ast.Stmt) bool {
	if len(list) == 0 {
		return false
	}
	switch x := list[len(list)-1].(type) {
	case *ast.ReturnStmt:
		return true
	case *ast.ExprStmt:
		if c, ok := x.X.(*ast.CallExpr); ok {
			if id, ok := c.Fun.(*ast.Ident); ok && id.Name == "panic" {
				return true
			}
		}
	}
	return false
}

// hasTopLabel reports a labeled statement directly in list: a redo
// wrapper started there runs to the end of the body.
func hasTopLabel(list []ast.Stmt) bool {
	for _, s := range list {
		if _, ok := s.(*ast.LabeledStmt); ok {
			return true
		}
	}
	return false
}

// headerRefSig reports whether sig is a translated `Header() http.Header`
// method: it returns &Header, like the shim's ResponseWriter.header, so the
// type implements http.ResponseWriter and callers alias the map.
func headerRefSig(sig *types.Signature) bool {
	if sig.Recv() == nil || sig.Params().Len() != 0 || sig.Results().Len() != 1 {
		return false
	}
	n, ok := types.Unalias(sig.Results().At(0).Type()).(*types.Named)
	if !ok || n.Obj().Pkg() == nil || n.Obj().Pkg().Path() != "net/http" || n.Obj().Name() != "Header" {
		return false
	}
	rt := sig.Recv().Type()
	if p, ok := rt.(*types.Pointer); ok {
		rt = p.Elem()
	}
	if rn, ok := types.Unalias(rt).(*types.Named); ok && rn.Obj().Pkg() != nil && rn.Obj().Pkg().Path() == "net/http" && !types.IsInterface(rn) {
		return false // the shim's own types (its ResponseWriter does return &Header)
	}
	obj, _, _ := types.LookupFieldOrMethod(sig.Recv().Type(), true, nil, "Header")
	f, ok := obj.(*types.Func)
	return ok && f.Type() == sig
}

// shimMutMethods lists "Type.method" of hand-written shim module vmod
// declared with a mut receiver.
func shimMutMethods(vmod string) map[string]bool {
	ms, ok := shimMutMethodCache[vmod]
	if !ok {
		ms = map[string]bool{}
		re := regexp.MustCompile(`(?m)^pub fn \(mut \w+ &?(\w+)\) (\w+)\(`)
		ents, _ := fs.ReadDir(vlib, "vlib/"+vmod)
		for _, e := range ents {
			if b, err := fs.ReadFile(vlib, "vlib/"+vmod+"/"+e.Name()); err == nil {
				for _, x := range re.FindAllStringSubmatch(string(b), -1) {
					ms[x[1]+"."+x[2]] = true
				}
			}
		}
		shimMutMethodCache[vmod] = ms
	}
	return ms
}

// promotedShimMut reports whether a type of this package implements iface
// with method m promoted from an embedded shim type whose V method is mut
// (the generated forwarder then takes a mut receiver).
func (t *pkgT) promotedShimMut(m *types.Func, iface *types.Interface) bool {
	if t.promShimMut == nil {
		t.promShimMut = map[*types.Func]bool{}
	}
	if r, ok := t.promShimMut[m]; ok {
		return r
	}
	t.promShimMut[m] = false // (recursion guard)
	res := false
	sc := t.pkg.Scope()
	for _, n := range sc.Names() {
		tn, ok := sc.Lookup(n).(*types.TypeName)
		if !ok || types.IsInterface(tn.Type()) {
			continue
		}
		if _, isStruct := tn.Type().Underlying().(*types.Struct); !isStruct {
			continue
		}
		pt := types.NewPointer(tn.Type())
		if !types.Implements(pt, iface) {
			continue
		}
		obj, idx, _ := types.LookupFieldOrMethod(pt, true, t.pkg, m.Name())
		f, ok := obj.(*types.Func)
		if !ok || len(idx) < 2 || f.Pkg() == nil || t.isTranslated(f.Pkg().Path()) {
			continue
		}
		if t.forwardMut(f) {
			res = true
			break
		}
	}
	t.promShimMut[m] = res
	return res
}

// mapAlias names map type mt by a per-module alias (see sigString2).
func (t *pkgT) mapAlias(mt string) string {
	name := "Go2vMap" + mangleFn(mt)
	key := "mapalias_" + name
	if _, done := t.helpers[key]; !done {
		t.addHelper(key, "")
		t.hoisted = append(t.hoisted, "pub type "+name+" = "+mt+"\n")
	}
	return name
}

// flattenUnsafe drops `unsafe { }` blocks nested in another one on the same
// line: V 0.5.3 rejects them ("already inside `unsafe` block").
func flattenUnsafe(line string) string {
	const open = "unsafe { "
	i := strings.Index(line, open)
	if i < 0 || !strings.Contains(line[i+len(open):], open) {
		return line
	}
	var b strings.Builder
	for {
		i := strings.Index(line, open)
		if i < 0 {
			b.WriteString(line)
			return b.String()
		}
		depth := 1
		j := i + len(open)
		for ; j < len(line) && depth > 0; j++ {
			switch line[j] {
			case '{':
				depth++
			case '}':
				depth--
			}
		}
		if depth != 0 {
			b.WriteString(line)
			return b.String()
		}
		b.WriteString(line[:i+len(open)])
		b.WriteString(stripUnsafe(line[i+len(open) : j-1]))
		b.WriteString("}")
		line = line[j:]
	}
}
