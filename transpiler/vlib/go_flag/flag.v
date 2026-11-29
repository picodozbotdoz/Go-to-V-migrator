// Shim for Go's flag package (the package-level CommandLine API).
// Call sites are translated under go2v's naming rules: flag.String becomes
// string_, flag.NArg becomes n_arg, ... Programs registering flags need
// `-enable-globals` (the flag table is module state).
module go_flag

import os
import strconv

enum Kind {
	str_kind
	bool_kind
	int_kind
}

// Flag is one registered flag (Go's internal flag structure, reduced to the
// three value kinds go2v programs use). sp/bp/ip points at the storage the
// parsed value is written to; unused kinds are nil.
pub struct Flag {
pub mut:
	name      string
	usage     string
	kind      Kind
	sp        &string = unsafe { nil }
	bp        &bool   = unsafe { nil }
	ip        &int    = unsafe { nil }
	def_value string
}

// StrSlot is the heap storage behind flag.String's returned pointer.
pub struct StrSlot {
mut:
	v string
}

// BoolSlot is the heap storage behind flag.Bool's returned pointer.
pub struct BoolSlot {
mut:
	v bool
}

// IntSlot is the heap storage behind flag.Int's returned pointer.
pub struct IntSlot {
mut:
	v int
}

__global flags []Flag
__global rest_args []string
__global did_parse bool

// string_ (flag.String) defines a string flag and returns a pointer to its
// storage, which parse fills in.
pub fn string_(name string, def string, usage string) &string {
	slot := &StrSlot{
		v: def
	}
	add(Flag{
		name:      name
		usage:     usage
		kind:      .str_kind
		sp:        &slot.v
		def_value: def
	})
	return &slot.v
}

// bool_ defines a bool flag; unlike other kinds it never consumes a
// separate argument word.
pub fn bool_(name string, def bool, usage string) &bool {
	slot := &BoolSlot{
		v: def
	}
	add(Flag{
		name:      name
		usage:     usage
		kind:      .bool_kind
		bp:        &slot.v
		def_value: def.str()
	})
	return &slot.v
}

// int_ defines an int flag.
pub fn int_(name string, def int, usage string) &int {
	slot := &IntSlot{
		v: def
	}
	add(Flag{
		name:      name
		usage:     usage
		kind:      .int_kind
		ip:        &slot.v
		def_value: def.str()
	})
	return &slot.v
}

// string_var defines a string flag bound to an existing variable and
// stores the default into it immediately (Go's StringVar semantics).
pub fn string_var(p &string, name string, def string, usage string) {
	unsafe {
		*p = def
	}
	add(Flag{
		name:      name
		usage:     usage
		kind:      .str_kind
		sp:        unsafe { p }
		def_value: def
	})
}

// bool_var defines a bool flag bound to an existing variable.
pub fn bool_var(p &bool, name string, def bool, usage string) {
	unsafe {
		*p = def
	}
	add(Flag{
		name:      name
		usage:     usage
		kind:      .bool_kind
		bp:        unsafe { p }
		def_value: def.str()
	})
}

// int_var defines an int flag bound to an existing variable.
pub fn int_var(p &int, name string, def int, usage string) {
	unsafe {
		*p = def
	}
	add(Flag{
		name:      name
		usage:     usage
		kind:      .int_kind
		ip:        unsafe { p }
		def_value: def.str()
	})
}

// parse parses os.args after the program name, like flag.Parse on the
// default CommandLine. Only the first call does anything.
pub fn parse() {
	if did_parse {
		return
	}
	did_parse = true
	all_args := os.args
	if all_args.len > 1 {
		do_parse(all_args[1..].clone())
	}
}

// args returns the non-flag arguments left after parse.
pub fn args() []string {
	return rest_args.clone()
}

// n_arg returns how many non-flag arguments are left after parse.
pub fn n_arg() int {
	return rest_args.len
}

// arg returns the i-th non-flag argument ("" when out of range).
pub fn arg(i int) string {
	if i < 0 || i >= rest_args.len {
		return ''
	}
	return rest_args[i]
}

// lookup returns the registered flag with the given name.
pub fn lookup(name string) ?Flag {
	for f in flags {
		if f.name == name {
			return f
		}
	}
	return none
}

// ---- internals ----

fn add(f Flag) {
	flags << f
}

fn do_parse(args []string) {
	mut i := 0
	for i < args.len {
		a := args[i]
		if a.len < 2 || a[0] != `-` {
			break // positional arguments start here
		}
		if a == '--' {
			i++
			break
		}
		mut name := a[1..]
		if name[0] == `-` {
			name = name[1..]
		}
		mut value := ''
		mut has_value := false
		if idx := name.index('=') {
			value = a[idx + 2..]
			name = name[..idx]
			has_value = true
		}
		mut f := Flag{}
		if lf := lookup(name) {
			f = lf
		} else {
			if name == 'help' || name == 'h' {
				print_defaults()
				exit(0)
			}
			fail('flag provided but not defined: -' + name)
		}
		if !has_value {
			if f.kind == .bool_kind {
				value = 'true'
			} else {
				if i + 1 >= args.len {
					fail('flag needs an argument: -' + name)
				}
				i++
				value = args[i]
			}
		}
		set_flag(f, value) or { fail('${err.msg()} for -' + name) }
		i++
	}
	rest_args = args[i..].clone()
}

// set_flag stores value into f's bound variable.
fn set_flag(f Flag, value string) ! {
	match f.kind {
		.str_kind {
			unsafe {
				*f.sp = value
			}
		}
		.bool_kind {
			b := parse_bool(value) or {
				return error('invalid boolean value "' + value + '" for -' + f.name + ': ' +
					err.msg())
			}
			unsafe {
				*f.bp = b
			}
		}
		.int_kind {
			n := strconv.parse_int(value, 0, 64) or {
				return error('invalid value "' + value + '" for flag -' + f.name + ': ' + err.msg())
			}
			unsafe {
				*f.ip = int(n)
			}
		}
	}
}

// parse_bool is strconv.ParseBool.
fn parse_bool(s string) !bool {
	match s {
		'1', 't', 'T', 'true', 'TRUE', 'True' {
			return true
		}
		'0', 'f', 'F', 'false', 'FALSE', 'False' {
			return false
		}
		else {
			return error('parse error')
		}
	}
}

// fail reports a parse error the way Go's flag does: message plus usage on
// stderr, exit status 2.
fn fail(msg string) {
	eprintln(msg)
	eprintln('Usage:')
	print_defaults()
	exit(2)
}

// print_defaults prints the registered flags like Go's PrintDefaults.
pub fn print_defaults() {
	for f in flags {
		mut line := '  -' + f.name
		if f.kind != .bool_kind {
			line += ' ' + f.kind.str().replace('_kind', '')
		}
		line += '\n    \t' + f.usage
		if f.def_value != '' && f.def_value != 'false' && f.def_value != '0' {
			line += ' (default ' + f.def_value + ')'
		}
		eprintln(line)
	}
}
