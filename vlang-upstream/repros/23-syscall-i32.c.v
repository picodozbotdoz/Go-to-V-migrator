#include <sys/syscall.h>

fn main() {
	// SYS_mmap returns a 64-bit address (C `long`), but builtin declares
	// `fn C.syscall(number i32, va ...voidptr) i32`, so the result is truncated.
	p := unsafe { C.syscall(C.SYS_mmap, voidptr(0), voidptr(4096), voidptr(3), voidptr(0x22),
		voidptr(-1), voidptr(0)) }
	println(p)
	println(typeof(p).name)
}
