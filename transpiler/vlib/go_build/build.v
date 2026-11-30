// Shim for Go's go/build package, reduced to the surface go2v's loader
// uses: build.Default copied into a Context, then Context.ImportDir /
// Context.Import returning Package{ImportPath, Name, Dir, Goroot, GoFiles}.
//
// File selection follows go/build: files with a leading "." or "_" and
// _test.go files are skipped, name_$(GOOS)/name_$(GOARCH) suffixes are
// matched against the context, and //go:build (plus legacy // +build)
// constraints are evaluated against the GOOS/GOARCH/"gc"/"unix"/release
// tag set extended by BuildTags/ToolTags. The package name comes from the
// first accepted file's package clause; files declaring a different
// package (or `package documentation`) are excluded.
//
// Import resolution covers $GOROOT/src for standard paths and go.mod
// module roots for everything else (walking up from srcDir); vendor
// directories, GOPATH and `go list` are not consulted. Requires
// -enable-globals-free constructs only: the default Context is a pub const.
module go_build

import os

pub type ImportMode = int

pub struct Context {
pub mut:
	goos         string
	goarch       string
	goroot       string
	dir          string
	cgo_enabled  bool
	build_tags   []string
	tool_tags    []string
	release_tags []string
}

// Package is build.Package reduced to the fields go2v reads.
pub struct Package {
pub mut:
	import_path string
	name        string
	dir         string
	goroot      bool
	go_files    []string
}

// default is build.Default, evaluated once at startup.
pub const default = build_default()

// build_default mirrors Go's defaultContext: GOOS/GOARCH from the platform,
// GOROOT from $GOROOT or `go env GOROOT`, release tags go1.1..go1.24.
fn build_default() Context {
	return Context{
		goos:         detect_goos()
		goarch:       detect_goarch()
		goroot:       detect_goroot()
		cgo_enabled:  false
		build_tags:   []
		tool_tags:    []
		release_tags: default_release_tags()
	}
}

fn detect_goos() string {
	$if linux {
		return 'linux'
	}
	$if macos {
		return 'darwin'
	}
	$if windows {
		return 'windows'
	}
	return 'unknown'
}

fn detect_goarch() string {
	$if amd64 {
		return 'amd64'
	}
	$if arm64 {
		return 'arm64'
	}
	return 'unknown'
}

fn detect_goroot() string {
	g := os.getenv('GOROOT')
	if g != '' {
		return g.trim_space()
	}
	res := os.execute('go env GOROOT')
	if res.exit_code == 0 {
		return res.output.trim_space()
	}
	return ''
}

fn default_release_tags() []string {
	mut tags := []string{}
	for i := 1; i <= 24; i++ {
		tags << 'go1.' + i.str()
	}
	return tags
}

// import_dir is Context.ImportDir: go/build treats it as Import(".", dir).
// The root package is reported with the import path ".", like Go.
pub fn (ctxt &Context) import_dir(dir string, mode ImportMode) !&Package {
	return ctxt.import_('.', dir, mode)
}

// import_ is Context.Import, resolved through $GOROOT/src for standard
// import paths and through the nearest go.mod module root otherwise.
pub fn (ctxt &Context) import_(path string, src_dir string, mode ImportMode) !&Package {
	if path == '' {
		return error('import "": invalid import path')
	}
	mut dir := ''
	mut goroot := false
	mut import_path := path
	if is_local_import(path) {
		if src_dir == '' {
			return error('import "${path}": import relative to unknown directory')
		}
		dir = join_clean(src_dir, path)
	} else {
		if path.starts_with('/') {
			return error('import "${path}": cannot import absolute path')
		}
		if ctxt.goroot != '' {
			d := os.join_path(ctxt.goroot, 'src', path)
			if os.is_dir(d) {
				dir = d
				goroot = true
			}
		}
		if dir == '' && ctxt.goroot != '' && src_dir != '' {
			// std packages import their vendored deps (GOROOT/src/vendor)
			src := os.join_path(ctxt.goroot, 'src') + '/'
			if (src_dir + '/').starts_with(src) {
				d := os.join_path(ctxt.goroot, 'src', 'vendor', path)
				if os.is_dir(d) {
					dir = d
					goroot = true
					import_path = 'vendor/' + path
				}
			}
		}
		if dir == '' {
			// Module-mode resolution runs from Context.dir (like Go's `go
			// list` working directory), falling back to src_dir.
			base := if ctxt.dir != '' { ctxt.dir } else { src_dir }
			dir = module_dir(base, path)
		}
		if dir == '' {
			return error('cannot find package "${path}" in any of:\n\t${os.join_path(ctxt.goroot,
				'src', path)} (from \$GOROOT)')
		}
	}
	return ctxt.scan_dir(dir, import_path, goroot)
}

// scan_dir classifies the .go files of dir the way go/build's Import does.
fn (ctxt &Context) scan_dir(dir string, import_path string, goroot bool) !&Package {
	mut names := os.ls(dir) or { return error('open ${dir}: ' + err.msg()) }
	names.sort()
	mut p := &Package{
		import_path: import_path
		dir:         dir
		goroot:      goroot
	}
	mut found := false
	for name in names {
		if name.starts_with('_') || name.starts_with('.') {
			continue
		}
		if !name.ends_with('.go') || name.ends_with('_test.go') {
			continue
		}
		if !ctxt.good_os_arch_file(name) {
			continue
		}
		src := read_source(os.join_path(dir, name))
		if !ctxt.should_build(src) {
			continue
		}
		pkg := package_name_of(src)
		if pkg == 'documentation' {
			continue
		}
		if !found {
			p.name = pkg
			found = true
		} else if pkg != p.name {
			// multiple-package directory: keep only the first package's files
			continue
		}
		p.go_files << name
	}
	if !found {
		return error('no buildable Go source files in ' + dir)
	}
	return p
}

fn read_source(path string) string {
	data := os.read_bytes(path) or { return '' }
	return data.bytestr()
}

// ---- import path helpers ----

fn is_local_import(path string) bool {
	return path == '.' || path == '..' || path.starts_with('./') || path.starts_with('../')
}

// join_clean joins a local import path onto src_dir (go2v only ever joins
// "." or clean relative paths; nested ".." segments are left untouched).
fn join_clean(base string, rel string) string {
	if rel == '.' {
		return base
	}
	return os.join_path(base, rel)
}

// module_dir resolves a non-local import path against the go.mod root
// found by walking up from src_dir (module-mode semantics, minus vendor
// and workspace support).
fn module_dir(src_dir string, path string) string {
	if src_dir == '' {
		return ''
	}
	mut d := src_dir
	for {
		gomod := os.join_path(d, 'go.mod')
		if os.exists(gomod) {
			mod := read_module_path(gomod)
			if mod != '' {
				if path == mod {
					return d
				}
				if path.starts_with(mod + '/') {
					return os.join_path(d, path[(mod.len + 1)..])
				}
			}
			return ''
		}
		parent := os.dir(d)
		if parent == d {
			return ''
		}
		d = parent
	}
	return ''
}

fn read_module_path(gomod string) string {
	src := read_source(gomod)
	for line0 in src.split('\n') {
		line := line0.trim_space()
		if line.starts_with('module ') || line.starts_with('module\t') {
			mut mp := line[7..].trim_space()
			if mp.starts_with('"') && mp.ends_with('"') && mp.len >= 2 {
				mp = mp[1..mp.len - 1]
			}
			return mp
		}
	}
	return ''
}

// ---- file classification ----

const known_os = {
	'aix':       true
	'android':   true
	'darwin':    true
	'dragonfly': true
	'freebsd':   true
	'hurd':      true
	'illumos':   true
	'ios':       true
	'js':        true
	'linux':     true
	'nacl':      true
	'netbsd':    true
	'openbsd':   true
	'plan9':     true
	'solaris':   true
	'wasip1':    true
	'windows':   true
	'zos':       true
}

const known_arch = {
	'386':         true
	'amd64':       true
	'amd64p32':    true
	'arm':         true
	'armbe':       true
	'arm64':       true
	'arm64be':     true
	'loong64':     true
	'mips':        true
	'mipsle':      true
	'mips64':      true
	'mips64le':    true
	'mips64p32':   true
	'mips64p32le': true
	'ppc':         true
	'ppc64':       true
	'ppc64le':     true
	'riscv':       true
	'riscv64':     true
	's390':        true
	's390x':       true
	'sparc':       true
	'sparc64':     true
	'wasm':        true
}

const unix_os = {
	'aix':       true
	'android':   true
	'darwin':    true
	'dragonfly': true
	'freebsd':   true
	'hurd':      true
	'illumos':   true
	'ios':       true
	'linux':     true
	'netbsd':    true
	'openbsd':   true
	'solaris':   true
}

const compiler_tag = 'gc'

// good_os_arch_file is Context.goodOSArchFile: name_$(GOOS), name_$(GOARCH)
// and name_$(GOOS)_$(GOARCH) suffixes must match the context.
fn (ctxt &Context) good_os_arch_file(name string) bool {
	mut base := name
	if x := base.index('.') {
		base = base[..x]
	}
	i := base.index('_') or { return true }
	seg := base[i..]
	mut parts := seg.split('_')
	if parts.len > 0 && parts[parts.len - 1] == 'test' {
		parts = parts[..parts.len - 1].clone()
	}
	n := parts.len
	if n >= 2 && (known_os[parts[n - 2]] or { false }) && (known_arch[parts[n - 1]] or { false }) {
		return ctxt.match_tag(parts[n - 1]) && ctxt.match_tag(parts[n - 2])
	}
	if n >= 1 && ((known_os[parts[n - 1]] or { false }) || (known_arch[parts[n - 1]] or { false })) {
		return ctxt.match_tag(parts[n - 1])
	}
	return true
}

// match_tag is Context.matchTag on the shim's tag set.
fn (ctxt &Context) match_tag(name string) bool {
	if ctxt.cgo_enabled && name == 'cgo' {
		return true
	}
	if name == ctxt.goos || name == ctxt.goarch || name == compiler_tag {
		return true
	}
	if ctxt.goos == 'android' && name == 'linux' {
		return true
	}
	if ctxt.goos == 'illumos' && name == 'solaris' {
		return true
	}
	if ctxt.goos == 'ios' && name == 'darwin' {
		return true
	}
	if name == 'unix' && (unix_os[ctxt.goos] or { false }) {
		return true
	}
	if name in ctxt.build_tags {
		return true
	}
	if name in ctxt.tool_tags {
		return true
	}
	if name in ctxt.release_tags {
		return true
	}
	return false
}

// ---- build constraints ----

// should_build is Context.shouldBuild: the leading //go:build line wins,
// otherwise every // +build line must pass.
fn (ctxt &Context) should_build(src string) bool {
	mut go_build_expr := ''
	mut plus_lines := []string{}
	mut ended := false
	for line0 in src.split('\n') {
		line := line0.trim_space()
		if line == '' {
			continue
		}
		if !line.starts_with('//') {
			ended = true
		}
		if ended {
			break
		}
		if go_build_expr == '' && line.starts_with('//go:build') {
			expr := line[10..].trim_space()
			if pc := parse_constraint(expr) {
				_ = pc
				go_build_expr = expr
			}
			continue
		}
		if is_plus_build(line) {
			plus_lines << line
		}
	}
	if go_build_expr != '' {
		return ctxt.eval_constraint(go_build_expr)
	}
	for line in plus_lines {
		expr := plus_build_expr(line)
		if !ctxt.eval_constraint(expr) {
			return false
		}
	}
	return true
}

fn is_plus_build(line string) bool {
	if !line.starts_with('//') {
		return false
	}
	mut s := line[2..].trim_space()
	if !s.starts_with('+build') {
		return false
	}
	s = s[6..]
	return s == '' || s[0] == ` ` || s[0] == `\t`
}

// plus_build_expr renders a // +build line as a constraint expression:
// whitespace-separated clauses are OR'd, comma-separated literals AND'd.
fn plus_build_expr(line string) string {
	mut s := line[2..].trim_space()
	s = s[6..].trim_space()
	clauses := s.split_any(' \t')
	mut parts := []string{}
	for clause in clauses {
		if clause == '' {
			continue
		}
		lits := clause.split(',')
		mut terms := []string{}
		for lit in lits {
			if lit.starts_with('!!') || lit == '!' {
				terms << 'ignore'
				continue
			}
			if lit.starts_with('!') {
				terms << '!(' + lit[1..] + ')'
			} else {
				terms << lit
			}
		}
		parts << if terms.len == 1 { terms[0] } else { '(' + terms.join(' && ') + ')' }
	}
	return parts.join(' || ')
}

// ---- constraint expression parser (the //go:build grammar) ----

enum CNodeKind {
	tag_node
	not_node
	and_node
	or_node
}

struct CNode {
mut:
	kind CNodeKind
	tag  string
	l    &CNode = unsafe { nil }
	r    &CNode = unsafe { nil }
}

struct CParser {
mut:
	src   string
	pos   int
	fails bool
}

// parse_constraint parses text; none means the text is not a valid
// //go:build expression (the caller then ignores or rejects the line).
fn parse_constraint(text string) ?&CNode {
	mut cp := &CParser{
		src: text
	}
	cp.skip_space()
	if cp.eof() {
		return none
	}
	n := cp.parse_or()
	cp.skip_space()
	if cp.fails || !cp.eof() {
		return none
	}
	return n
}

fn (mut cp CParser) eof() bool {
	return cp.pos >= cp.src.len
}

fn (mut cp CParser) skip_space() {
	for !cp.eof() && (cp.src[cp.pos] == ` ` || cp.src[cp.pos] == `\t`) {
		cp.pos++
	}
}

fn (mut cp CParser) peek_c() u8 {
	if cp.eof() {
		return 0
	}
	return cp.src[cp.pos]
}

fn (mut cp CParser) fail() {
	cp.fails = true
}

fn (mut cp CParser) parse_or() &CNode {
	mut l := cp.parse_and()
	for !cp.fails {
		cp.skip_space()
		if cp.src[cp.pos..].starts_with('||') {
			cp.pos += 2
			r := cp.parse_and()
			l = &CNode{
				kind: .or_node
				l:    l
				r:    r
			}
			continue
		}
		break
	}
	return l
}

fn (mut cp CParser) parse_and() &CNode {
	mut l := cp.parse_unary()
	for !cp.fails {
		cp.skip_space()
		if cp.src[cp.pos..].starts_with('&&') {
			cp.pos += 2
			r := cp.parse_unary()
			l = &CNode{
				kind: .and_node
				l:    l
				r:    r
			}
			continue
		}
		break
	}
	return l
}

fn (mut cp CParser) parse_unary() &CNode {
	cp.skip_space()
	if cp.eof() {
		cp.fail()
		return &CNode{
			kind: .tag_node
			tag:  'ignore'
		}
	}
	if cp.peek_c() == `(` {
		cp.pos++
		n := cp.parse_or()
		cp.skip_space()
		if cp.peek_c() != `)` {
			cp.fail()
			return n
		}
		cp.pos++
		return n
	}
	if cp.peek_c() == `!` {
		cp.pos++
		inner := cp.parse_unary()
		return &CNode{
			kind: .not_node
			l:    inner
		}
	}
	return cp.parse_tag()
}

fn (mut cp CParser) parse_tag() &CNode {
	mut end := cp.pos
	for end < cp.src.len && is_tag_byte(cp.src[end]) {
		end++
	}
	if end == cp.pos {
		cp.fail()
		return &CNode{
			kind: .tag_node
			tag:  'ignore'
		}
	}
	tag := cp.src[cp.pos..end]
	cp.pos = end
	return &CNode{
		kind: .tag_node
		tag:  tag
	}
}

fn is_tag_byte(c u8) bool {
	return (c >= `a` && c <= `z`) || (c >= `A` && c <= `Z`) || (c >= `0` && c <= `9`)
		|| c == `_` || c == `.`
}

// eval_constraint evaluates an expression string against the context.
fn (ctxt &Context) eval_constraint(expr string) bool {
	n := parse_constraint(expr) or { return false }
	return ctxt.eval_node(n)
}

fn (ctxt &Context) eval_node(n &CNode) bool {
	match n.kind {
		.tag_node {
			return ctxt.match_tag(n.tag)
		}
		.not_node {
			return !ctxt.eval_node(n.l)
		}
		.and_node {
			return ctxt.eval_node(n.l) && ctxt.eval_node(n.r)
		}
		.or_node {
			return ctxt.eval_node(n.l) || ctxt.eval_node(n.r)
		}
	}
}

// ---- package clause ----

// package_name_of returns the package clause name of a Go source file
// ('' when there is none).
fn package_name_of(src string) string {
	mut in_block := false
	for line0 in src.split('\n') {
		mut line := line0.trim_space()
		if in_block {
			e := line.index('*/') or { continue }
			line = line[e + 2..].trim_space()
			in_block = false
		}
		if line == '' {
			continue
		}
		if line.starts_with('/*') {
			e := line.index('*/') or {
				in_block = true
				continue
			}
			line = line[e + 2..].trim_space()
			if line == '' {
				continue
			}
		}
		if line.starts_with('//') {
			continue
		}
		if line.starts_with('package ') {
			mut rest := line[8..].trim_space()
			x := rest.index_any(' \t;')
			if x >= 0 {
				rest = rest[..x]
			}
			return rest
		}
		// reached a non-comment, non-package line
		break
	}
	return ''
}
