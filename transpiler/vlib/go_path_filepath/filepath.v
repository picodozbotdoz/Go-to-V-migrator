// Shim for Go's path/filepath (Unix semantics).
module go_path_filepath

import os

pub const separator = `/`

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
