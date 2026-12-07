// Shim for the go2v overlay of modernc.org/sqlite/lib: thin wrappers over
// the system SQLite C library (handles travel as usize).
module sqlite3_native

#flag -lsqlite3
#include <sqlite3.h>

pub struct C.sqlite3 {}

pub struct C.sqlite3_stmt {}

fn C.sqlite3_open_v2(&char, &&C.sqlite3, int, &char) int
fn C.sqlite3_close_v2(&C.sqlite3) int
fn C.sqlite3_errmsg(&C.sqlite3) &char
fn C.sqlite3_changes64(&C.sqlite3) i64
fn C.sqlite3_last_insert_rowid(&C.sqlite3) i64
fn C.sqlite3_prepare_v2(&C.sqlite3, &char, int, &&C.sqlite3_stmt, &&char) int
fn C.sqlite3_finalize(&C.sqlite3_stmt) int
fn C.sqlite3_step(&C.sqlite3_stmt) int
fn C.sqlite3_bind_parameter_count(&C.sqlite3_stmt) int
fn C.sqlite3_bind_parameter_name(&C.sqlite3_stmt, int) &char
fn C.sqlite3_bind_null(&C.sqlite3_stmt, int) int
fn C.sqlite3_bind_int64(&C.sqlite3_stmt, int, i64) int
fn C.sqlite3_bind_double(&C.sqlite3_stmt, int, f64) int
fn C.sqlite3_bind_text(&C.sqlite3_stmt, int, &char, int, voidptr) int
fn C.sqlite3_bind_blob(&C.sqlite3_stmt, int, voidptr, int, voidptr) int
fn C.sqlite3_column_count(&C.sqlite3_stmt) int
fn C.sqlite3_column_name(&C.sqlite3_stmt, int) &char
fn C.sqlite3_column_decltype(&C.sqlite3_stmt, int) &char
fn C.sqlite3_column_type(&C.sqlite3_stmt, int) int
fn C.sqlite3_column_int64(&C.sqlite3_stmt, int) i64
fn C.sqlite3_column_double(&C.sqlite3_stmt, int) f64
fn C.sqlite3_column_text(&C.sqlite3_stmt, int) &u8
fn C.sqlite3_column_blob(&C.sqlite3_stmt, int) voidptr
fn C.sqlite3_column_bytes(&C.sqlite3_stmt, int) int

// SQLITE_TRANSIENT: SQLite copies bound text/blobs.
const transient = voidptr(-1)

fn dbp(db usize) &C.sqlite3 {
	return unsafe { &C.sqlite3(voidptr(db)) }
}

fn stp(st usize) &C.sqlite3_stmt {
	return unsafe { &C.sqlite3_stmt(voidptr(st)) }
}

fn cstr(p &char) string {
	if isnil(p) {
		return ''
	}
	return unsafe { cstring_to_vstring(p) }
}

pub fn open(path string) (usize, int) {
	mut db := &C.sqlite3(unsafe { nil })
	// READWRITE | CREATE | URI | FULLMUTEX
	rc := C.sqlite3_open_v2(&char(path.str), &db, 0x02 | 0x04 | 0x40 | 0x10000, unsafe { nil })
	return usize(voidptr(db)), rc
}

pub fn close(db usize) int {
	return C.sqlite3_close_v2(dbp(db))
}

pub fn errmsg(db usize) string {
	return cstr(C.sqlite3_errmsg(dbp(db)))
}

pub fn changes(db usize) i64 {
	return C.sqlite3_changes64(dbp(db))
}

pub fn last_insert_rowid(db usize) i64 {
	return C.sqlite3_last_insert_rowid(dbp(db))
}

// prepare compiles the first statement of query; it returns the statement
// (0 for whitespace/comments), the byte offset of the rest, and the code.
pub fn prepare(db usize, query string) (usize, int, int) {
	mut st := &C.sqlite3_stmt(unsafe { nil })
	mut tail := &char(unsafe { nil })
	rc := C.sqlite3_prepare_v2(dbp(db), &char(query.str), query.len, &st, &tail)
	mut off := query.len
	if !isnil(tail) {
		off = int(u64(voidptr(tail)) - u64(voidptr(query.str)))
	}
	return usize(voidptr(st)), off, rc
}

pub fn finalize(st usize) int {
	return C.sqlite3_finalize(stp(st))
}

pub fn step(st usize) int {
	return C.sqlite3_step(stp(st))
}

pub fn bind_parameter_count(st usize) int {
	return C.sqlite3_bind_parameter_count(stp(st))
}

pub fn bind_parameter_name(st usize, i int) string {
	return cstr(C.sqlite3_bind_parameter_name(stp(st), i))
}

pub fn bind_null(st usize, i int) int {
	return C.sqlite3_bind_null(stp(st), i)
}

pub fn bind_int64(st usize, i int, v i64) int {
	return C.sqlite3_bind_int64(stp(st), i, v)
}

pub fn bind_double(st usize, i int, v f64) int {
	return C.sqlite3_bind_double(stp(st), i, v)
}

pub fn bind_text(st usize, i int, v string) int {
	return C.sqlite3_bind_text(stp(st), i, &char(v.str), v.len, transient)
}

pub fn bind_blob(st usize, i int, v []u8) int {
	if v.len == 0 {
		return C.sqlite3_bind_blob(stp(st), i, voidptr(c''), 0, transient)
	}
	return C.sqlite3_bind_blob(stp(st), i, v.data, v.len, transient)
}

pub fn column_count(st usize) int {
	return C.sqlite3_column_count(stp(st))
}

pub fn column_name(st usize, i int) string {
	return cstr(C.sqlite3_column_name(stp(st), i))
}

pub fn column_decltype(st usize, i int) string {
	return cstr(C.sqlite3_column_decltype(stp(st), i))
}

pub fn column_type(st usize, i int) int {
	return C.sqlite3_column_type(stp(st), i)
}

pub fn column_int64(st usize, i int) i64 {
	return C.sqlite3_column_int64(stp(st), i)
}

pub fn column_double(st usize, i int) f64 {
	return C.sqlite3_column_double(stp(st), i)
}

pub fn column_text(st usize, i int) string {
	p := C.sqlite3_column_text(stp(st), i)
	n := C.sqlite3_column_bytes(stp(st), i)
	if isnil(p) || n == 0 {
		return ''
	}
	return unsafe { tos(p, n) }.clone()
}

pub fn column_blob(st usize, i int) []u8 {
	p := C.sqlite3_column_blob(stp(st), i)
	n := C.sqlite3_column_bytes(stp(st), i)
	if isnil(p) || n == 0 {
		return []u8{}
	}
	return unsafe { (&u8(p)).vbytes(n) }.clone()
}

// Application-defined scalar functions: SQLite calls xfunc, which hands the
// call to the dispatcher the overlay installed (function id in user data).
fn C.sqlite3_create_function_v2(&C.sqlite3, &char, int, int, voidptr, voidptr, voidptr, voidptr, voidptr) int
fn C.sqlite3_user_data(voidptr) voidptr
fn C.sqlite3_value_type(voidptr) int
fn C.sqlite3_value_int64(voidptr) i64
fn C.sqlite3_value_double(voidptr) f64
fn C.sqlite3_value_text(voidptr) &u8
fn C.sqlite3_value_blob(voidptr) voidptr
fn C.sqlite3_value_bytes(voidptr) int
fn C.sqlite3_result_null(voidptr)
fn C.sqlite3_result_int64(voidptr, i64)
fn C.sqlite3_result_double(voidptr, f64)
fn C.sqlite3_result_text(voidptr, &char, int, voidptr)
fn C.sqlite3_result_blob(voidptr, voidptr, int, voidptr)
fn C.sqlite3_result_error(voidptr, &char, int)

__global sqlite3_dispatch = fn (ctx usize, id int, argv usize, argc int) {}

pub fn set_dispatcher(f fn (usize, int, usize, int)) {
	sqlite3_dispatch = f
}

fn xfunc(ctx voidptr, argc int, argv voidptr) {
	sqlite3_dispatch(usize(ctx), int(usize(C.sqlite3_user_data(ctx))), usize(argv), argc)
}

// create_function registers function id under name (deterministic when det).
pub fn create_function(db usize, name string, nargs int, det bool, id int) int {
	// SQLITE_UTF8 | SQLITE_DETERMINISTIC
	flags := 1 | if det { 0x800 } else { 0 }
	return C.sqlite3_create_function_v2(dbp(db), &char(name.str), nargs, flags, voidptr(usize(id)),
		voidptr(xfunc), unsafe { nil }, unsafe { nil }, unsafe { nil })
}

fn argp(argv usize, i int) voidptr {
	return unsafe { (&voidptr(voidptr(argv)))[i] }
}

pub fn value_type(argv usize, i int) int {
	return C.sqlite3_value_type(argp(argv, i))
}

pub fn value_int64(argv usize, i int) i64 {
	return C.sqlite3_value_int64(argp(argv, i))
}

pub fn value_double(argv usize, i int) f64 {
	return C.sqlite3_value_double(argp(argv, i))
}

pub fn value_text(argv usize, i int) string {
	v := argp(argv, i)
	p := C.sqlite3_value_text(v)
	n := C.sqlite3_value_bytes(v)
	if isnil(p) || n == 0 {
		return ''
	}
	return unsafe { tos(p, n) }.clone()
}

pub fn value_blob(argv usize, i int) []u8 {
	v := argp(argv, i)
	p := C.sqlite3_value_blob(v)
	n := C.sqlite3_value_bytes(v)
	if isnil(p) || n == 0 {
		return []u8{}
	}
	return unsafe { (&u8(p)).vbytes(n) }.clone()
}

pub fn result_null(ctx usize) {
	C.sqlite3_result_null(voidptr(ctx))
}

pub fn result_int64(ctx usize, v i64) {
	C.sqlite3_result_int64(voidptr(ctx), v)
}

pub fn result_double(ctx usize, v f64) {
	C.sqlite3_result_double(voidptr(ctx), v)
}

pub fn result_text(ctx usize, v string) {
	C.sqlite3_result_text(voidptr(ctx), &char(v.str), v.len, transient)
}

pub fn result_blob(ctx usize, v []u8) {
	C.sqlite3_result_blob(voidptr(ctx), v.data, v.len, transient)
}

pub fn result_error(ctx usize, msg string) {
	C.sqlite3_result_error(voidptr(ctx), &char(msg.str), msg.len)
}
