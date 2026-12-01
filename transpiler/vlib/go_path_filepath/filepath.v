// Shim for Go's path/filepath (Unix semantics).
module go_path_filepath

import os
import go2v


pub fn is_abs(path string) bool {
	return path.starts_with('/')
}

// abs is filepath.Abs: clean(path) when path is absolute, otherwise
// clean(cwd + '/' + path) — the same as Go's Clean(Join(Getwd(), path)).
// Getwd cannot fail in V, so the result error is never set; the `!` keeps
// the signature shaped like Go's for translated or {}-folds.
pub fn abs(path string) !string {
	if is_abs(path) {
		return clean(path)
	}
	return clean(os.getwd() + '/' + path)
}

// from_slash is filepath.FromSlash. On Unix the separator is '/', so every
// slash is already native and the string is returned unchanged.
pub fn from_slash(p string) string {
	return p
}

// clean is a port of Go's path.Clean.
pub fn clean(path string) string {
	if path == '' {
		return '.'
	}
	rooted := path[0] == `/`
	n := path.len
	mut out := []u8{}
	mut r, mut dotdot := 0, 0
	if rooted {
		out << `/`
		r, dotdot = 1, 1
	}
	for r < n {
		if path[r] == `/` {
			r++
		} else if path[r] == `.` && (r + 1 == n || path[r + 1] == `/`) {
			r++
		} else if path[r] == `.` && path[r + 1] == `.` && (r + 2 == n || path[r + 2] == `/`) {
			r += 2
			if out.len > dotdot {
				mut w := out.len - 1
				for w > dotdot && out[w] != `/` {
					w--
				}
				out = out[..w].clone()
			} else if !rooted {
				if out.len > 0 {
					out << `/`
				}
				out << `.`
				out << `.`
				dotdot = out.len
			}
		} else {
			if (rooted && out.len != 1) || (!rooted && out.len != 0) {
				out << `/`
			}
			for r < n && path[r] != `/` {
				out << path[r]
				r++
			}
		}
	}
	if out.len == 0 {
		return '.'
	}
	return out.bytestr()
}

pub fn join(elem ...string) string {
	mut parts := []string{}
	for e in elem {
		if e != '' {
			parts << e
		}
	}
	if parts.len == 0 {
		return ''
	}
	return clean(parts.join('/'))
}

pub fn split(path string) (string, string) {
	i := path.last_index_u8(`/`)
	return path[..i + 1], path[i + 1..]
}

pub fn base(path string) string {
	if path == '' {
		return '.'
	}
	mut p := path.trim_right('/')
	if p == '' {
		return '/'
	}
	i := p.last_index_u8(`/`)
	return p[i + 1..]
}

pub fn dir(path string) string {
	d, _ := split(path)
	return clean(d)
}

pub fn ext(path string) string {
	for i := path.len - 1; i >= 0 && path[i] != `/`; i-- {
		if path[i] == `.` {
			return path[i..]
		}
	}
	return ''
}

// to_slash is filepath.ToSlash (identity on Unix).
pub fn to_slash(path string) string {
	return path
}

// match_ is filepath.Match on one slash-separated pattern (Unix: backslash
// escapes, [^...] negation). Malformed classes never match, which only
// matters for patterns go2v never generates.
pub fn match_(pattern string, name string) !bool {
	if !pattern_form_well(pattern) {
		return error('syntax error in pattern')
	}
	return match_seg(pattern, name)
}

// seg_form_well reports whether one pattern segment's [classes all close
// (Go models an unclosed class as ErrBadPattern).
fn seg_form_well(seg string) bool {
	mut i := 0
	for i < seg.len {
		c := seg[i]
		if c == `\\` {
			i += 2
			continue
		}
		if c == `[` {
			mut j := i + 1
			if j < seg.len && seg[j] == `^` {
				j++
			}
			if j < seg.len && seg[j] == `]` {
				j++
			}
			for j < seg.len && seg[j] != `]` {
				j++
			}
			if j >= seg.len {
				return false
			}
			i = j + 1
			continue
		}
		i++
	}
	return true
}

fn pattern_form_well(pattern string) bool {
	for seg in pattern.split('/') {
		if !seg_form_well(seg) {
			return false
		}
	}
	return true
}

fn match_seg(pattern string, name string) bool {
	mut pi := 0
	mut ni := 0
	for pi < pattern.len {
		mut pc := pattern[pi]
		if pc == `*` {
			for pi < pattern.len && pattern[pi] == `*` {
				pi++
			}
			if pi == pattern.len {
				return true
			}
			for k := ni; k <= name.len; k++ {
				if match_seg(pattern[pi..], name[k..]) {
					return true
				}
			}
			return false
		}
		if ni >= name.len {
			return false
		}
		if pc == `?` {
			ni++
			pi++
			continue
		}
		if pc == `[` {
			mut j := pi + 1
			mut neg := false
			if j < pattern.len && pattern[j] == `^` {
				neg = true
				j++
			}
			if j < pattern.len && pattern[j] == `]` {
				j++
			}
			for j < pattern.len && pattern[j] != `]` {
				j++
			}
			if j >= pattern.len {
				return false
			}
			class := pattern[pi + 1..j]
			mut hit := class_contains(class, name[ni])
			if neg {
				hit = !hit
			}
			if !hit {
				return false
			}
			pi = j + 1
			ni++
			continue
		}
		if pc == `\\` {
			pi++
			if pi >= pattern.len {
				return false
			}
			pc = pattern[pi]
		}
		if name[ni] != pc {
			return false
		}
		ni++
		pi++
	}
	return ni == name.len
}

fn class_contains(class string, c u8) bool {
	mut i := 0
	for i < class.len {
		lo := class[i]
		if i + 2 < class.len && class[i + 1] == `-` {
			hi := class[i + 2]
			if c >= lo && c <= hi {
				return true
			}
			i += 3
			continue
		}
		if c == lo {
			return true
		}
		i++
	}
	return false
}

fn has_meta(p string) bool {
	for c in p {
		if c == `*` || c == `?` || c == `[` {
			return true
		}
	}
	return false
}

// glob is filepath.Glob: relative patterns resolve against the working
// directory and their results stay cwd-relative (like Go); per-segment
// matching runs over sorted directory listings and results are sorted.
// Malformed patterns ([ without a closing ]) fail with Go's ErrBadPattern
// message.
pub fn glob(pattern string) ![]string {
	mut pat := pattern
	mut strip := ''
	if !pat.starts_with('/') {
		wd := os.getwd()
		pat = os.join_path(wd, pat)
		strip = wd + '/'
	}
	if !pattern_form_well(pat) {
		return error('syntax error in pattern')
	}
	segs := pat.split('/')
	mut out := []string{}
	glob_from('/', segs[1..], mut out)
	out.sort()
	if strip != '' {
		for i, p in out {
			if p.starts_with(strip) {
				out[i] = p[strip.len..]
			}
		}
	}
	return out
}

fn glob_from(prefix string, segs []string, mut out []string) {
	if segs.len == 0 {
		out << prefix
		return
	}
	seg := segs[0]
	rest := segs[1..]
	if !has_meta(seg) {
		glob_from(join_child(prefix, seg), rest, mut out)
		return
	}
	mut ents := os.ls(prefix) or { return }
	ents.sort()
	for e in ents {
		if match_seg(seg, e) {
			glob_from(join_child(prefix, e), rest, mut out)
		}
	}
}

fn join_child(prefix string, child string) string {
	if prefix == '/' {
		return '/' + child
	}
	return os.join_path(prefix, child)
}

// rel is filepath.Rel for two cleaned paths of the same absoluteness.
pub fn rel(base string, targ string) !string {
	base_c := clean(base)
	targ_c := clean(targ)
	if is_abs(base_c) != is_abs(targ_c) {
		return error("Rel: can't make ${targ} relative to ${base}")
	}
	if base_c == targ_c {
		return '.'
	}
	if targ_c.starts_with(base_c + '/') {
		return targ_c[(base_c.len + 1)..]
	}
	base_parts := base_c.split('/')
	targ_parts := targ_c.split('/')
	mut i := 0
	for i < base_parts.len && i < targ_parts.len && base_parts[i] == targ_parts[i] {
		i++
	}
	mut parts := []string{}
	mut ups := base_parts.len - i
	for ups > 0 {
		parts << '..'
		ups--
	}
	for j := i; j < targ_parts.len; j++ {
		parts << targ_parts[j]
	}
	if parts.len == 0 {
		return '.'
	}
	return parts.join('/')
}

pub const separator = `/`
pub const list_separator = `:`

pub fn split_list(path string) []string {
	if path == '' {
		return []string{}
	}
	return path.split(':')
}

pub fn volume_name(path string) string {
	return ''
}

// eval_symlinks is filepath.EvalSymlinks (via realpath; the result is
// absolute when path is, relative paths come back absolute too).
pub fn eval_symlinks(path string) !string {
	if !os.exists(path) {
		return error('lstat ${path}: no such file or directory')
	}
	return os.real_path(path)
}

// is_local is filepath.IsLocal (Unix rules).
pub fn is_local(path string) bool {
	if is_abs(path) || path == '' {
		return false
	}
	hasdots := path.contains('..')
	if !hasdots {
		return true
	}
	for p in path.split('/') {
		if p == '..' {
			return clean(path) != '..' && !clean(path).starts_with('../')
		}
	}
	return true
}

fn is_skip(e IError, which IError) bool {
	return e !is none && e.msg() == which.msg()
}

// walk_dir is filepath.WalkDir: lexical order, fn called on the root
// first, SkipDir/SkipAll honored, symlinks not followed.
pub fn walk_dir(root string, f fn (string, go2v.DirEntry, IError) !) ! {
	info := go2v.os_lstat(root) or {
		f(root, go2v.DirEntry{}, err) or {
			if is_skip(err, go2v.err_skip_dir) || is_skip(err, go2v.err_skip_all) {
				return
			}
			return err
		}
		return
	}
	d := go2v.DirEntry{
		name: base(root)
		mode: info.mode & go2v.mode_type
		path: root
	}
	walk_dir_rec(root, d, f) or {
		if is_skip(err, go2v.err_skip_dir) || is_skip(err, go2v.err_skip_all) {
			return
		}
		return err
	}
}

fn walk_dir_rec(path string, d go2v.DirEntry, f fn (string, go2v.DirEntry, IError) !) ! {
	f(path, d, IError(none)) or {
		if is_skip(err, go2v.err_skip_dir) && d.is_dir() {
			return
		}
		return err
	}
	if !d.is_dir() {
		return
	}
	ents := go2v.os_read_dir(path) or {
		// second call reports the ReadDir error
		f(path, d, err) or {
			if is_skip(err, go2v.err_skip_dir) && d.is_dir() {
				return
			}
			return err
		}
		return
	}
	for e in ents {
		walk_dir_rec(join(path, e.name), e, f) or {
			if is_skip(err, go2v.err_skip_dir) {
				break
			}
			return err
		}
	}
}

// walk is filepath.Walk: like walk_dir, but fn gets each file's FileInfo
// (lstat), in lexical order.
pub fn walk(root string, f fn (string, go2v.FileInfo, IError) !) ! {
	info := go2v.os_lstat(root) or {
		f(root, go2v.FileInfo{}, err) or {
			if is_skip(err, go2v.err_skip_dir) || is_skip(err, go2v.err_skip_all) {
				return
			}
			return err
		}
		return
	}
	walk_rec(root, info, f) or {
		if is_skip(err, go2v.err_skip_dir) || is_skip(err, go2v.err_skip_all) {
			return
		}
		return err
	}
}

fn walk_rec(path string, info go2v.FileInfo, f fn (string, go2v.FileInfo, IError) !) ! {
	if !info.is_dir() {
		f(path, info, IError(none))!
		return
	}
	ents := go2v.os_read_dir(path) or {
		f(path, info, err) or {
			if is_skip(err, go2v.err_skip_dir) {
				return
			}
			return err
		}
		return
	}
	f(path, info, IError(none)) or {
		if is_skip(err, go2v.err_skip_dir) {
			return
		}
		return err
	}
	for e in ents {
		p := join(path, e.name)
		fi := go2v.os_lstat(p) or {
			f(p, go2v.FileInfo{}, err) or {
				if is_skip(err, go2v.err_skip_dir) {
					continue
				}
				return err
			}
			continue
		}
		walk_rec(p, fi, f) or {
			if is_skip(err, go2v.err_skip_dir) {
				if !fi.is_dir() {
					break // SkipDir on a file skips the rest of its directory
				}
				continue
			}
			return err
		}
	}
}
