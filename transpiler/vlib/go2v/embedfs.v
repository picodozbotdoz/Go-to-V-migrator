module go2v

import os

// EmbedFS backs go:embed embed.FS variables (and io/fs.FS values): a tree
// of files below root.
pub struct EmbedFS {
pub:
	root string
}

// base is the embedded tree's directory: root relative to the working
// directory when it exists there (go run style), else next to the
// executable, so an installed binary finds its .go2v_data beside it.
fn (efs EmbedFS) base() string {
	if os.is_abs_path(efs.root) || os.exists(efs.root) {
		return efs.root
	}
	return os.join_path(os.dir(os.executable()), efs.root)
}

pub fn (efs EmbedFS) read_file(name string) ![]u8 {
	return os.read_bytes(os.join_path(efs.base(), name)) or {
		return error('open ' + name + ': file does not exist')
	}
}

pub fn (efs EmbedFS) open(name string) !FsFile {
	f := os_open(os.join_path(efs.base(), name)) or {
		return error('open ' + name + ': file does not exist')
	}
	return FsFile(f)
}

pub fn (efs EmbedFS) stat(name string) !FileInfo {
	return os_stat(os.join_path(efs.base(), name)) or {
		return error('stat ' + name + ': file does not exist')
	}
}

pub fn (efs EmbedFS) read_dir(dir string) ![]DirEntry {
	return os_read_dir(os.join_path(efs.base(), dir)) or {
		return error('open ' + dir + ': file does not exist')
	}
}

// walk_dir is fs.WalkDir over the embedded tree (slash paths below root).
pub fn (efs EmbedFS) walk_dir(root string, f fn (string, DirEntry, IError) !) ! {
	info := efs.stat(root) or {
		f(root, DirEntry{}, err) or {
			if err.msg() == err_skip_dir.msg() || err.msg() == err_skip_all.msg() {
				return
			}
			return err
		}
		return
	}
	d := DirEntry{
		name: os.base(root)
		mode: info.mode & mode_type
		path: os.join_path(efs.base(), root)
	}
	efs.walk_rec(root, d, f) or {
		if err.msg() == err_skip_dir.msg() || err.msg() == err_skip_all.msg() {
			return
		}
		return err
	}
}

fn (efs EmbedFS) walk_rec(path string, d DirEntry, f fn (string, DirEntry, IError) !) ! {
	f(path, d, IError(none)) or {
		if err.msg() == err_skip_dir.msg() && d.is_dir() {
			return
		}
		return err
	}
	if !d.is_dir() {
		return
	}
	ents := efs.read_dir(path) or {
		f(path, d, err) or {
			if err.msg() == err_skip_dir.msg() {
				return
			}
			return err
		}
		return
	}
	for e in ents {
		p := if path == '.' { e.name } else { path + '/' + e.name }
		efs.walk_rec(p, e, f) or {
			if err.msg() == err_skip_dir.msg() {
				break
			}
			return err
		}
	}
}


// fs_valid_path is io/fs.ValidPath: an unrooted slash path without
// empty, . or .. elements ("." alone names the root).
pub fn fs_valid_path(name_ string) bool {
	if name_ == '.' {
		return true
	}
	mut name := name_
	for {
		mut i := 0
		for i < name.len && name[i] != `/` {
			i++
		}
		elem := name[..i]
		if elem == '' || elem == '.' || elem == '..' {
			return false
		}
		if i == name.len {
			return true
		}
		name = name[i + 1..]
	}
	return false
}

// glob is fs.Glob over the embedded tree (wildcards in the last element
// only).
pub fn (efs EmbedFS) glob(pattern string) ![]string {
	i := pattern.last_index('/') or { -1 }
	dir := if i < 0 { '.' } else { pattern[..i] }
	base := pattern[i + 1..]
	ents := efs.read_dir(dir) or { return []string{} }
	mut out := []string{}
	for e in ents {
		if e.name.match_glob(base) {
			out << if i < 0 { e.name } else { dir + '/' + e.name }
		}
	}
	out.sort()
	return out
}
