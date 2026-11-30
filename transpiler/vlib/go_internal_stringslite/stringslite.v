// Shim for Go's internal/stringslite (its Go source sits on bytealg assembly).
module go_internal_stringslite

pub fn has_prefix(s string, prefix string) bool {
	return s.starts_with(prefix)
}

pub fn has_suffix(s string, suffix string) bool {
	return s.ends_with(suffix)
}

pub fn index_byte(s string, c u8) int {
	return s.index_u8(c)
}

pub fn index(s string, substr string) int {
	return s.index(substr) or { -1 }
}

pub fn cut(s string, sep string) (string, string, bool) {
	i := index(s, sep)
	if i >= 0 {
		return s[..i], s[i + sep.len..], true
	}
	return s, '', false
}

pub fn cut_prefix(s string, prefix string) (string, bool) {
	if !s.starts_with(prefix) {
		return s, false
	}
	return s[prefix.len..], true
}

pub fn cut_suffix(s string, suffix string) (string, bool) {
	if !s.ends_with(suffix) {
		return s, false
	}
	return s[..s.len - suffix.len], true
}

pub fn trim_prefix(s string, prefix string) string {
	if s.starts_with(prefix) {
		return s[prefix.len..]
	}
	return s
}

pub fn trim_suffix(s string, suffix string) string {
	if s.ends_with(suffix) {
		return s[..s.len - suffix.len]
	}
	return s
}

pub fn clone(s string) string {
	return s.clone()
}
