// Shim for internal/godebug: settings always report their default.
module go_internal_godebug

pub struct Setting {
	name string
}

pub fn new(name string) &Setting {
	return &Setting{
		name: name
	}
}

pub fn (s &Setting) name() string {
	return s.name
}

pub fn (s &Setting) value() string {
	return ''
}

pub fn (s &Setting) inc_non_default() {}
