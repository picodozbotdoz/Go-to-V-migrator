// Shim for golang.org/x/sys/unix (linux): the terminal, fd and poll calls
// picoclaw and its terminal libraries use. Constants are folded by go2v.
module x_sys_unix

#include <sys/ioctl.h>
#include <poll.h>
#include <sys/socket.h>
#include <fcntl.h>
#include <unistd.h>

fn C.ioctl(int, u64, ...voidptr) int
fn C.poll(voidptr, u64, int) int
fn C.setsockopt(int, int, int, voidptr, u32) int
fn C.dup2(int, int) int
fn C.fcntl(int, int, ...int) int
fn C.open(&char, int, ...int) int
fn C.close(int) int
fn C.read(int, voidptr, usize) isize
fn C.write(int, voidptr, usize) isize
fn C.strerror(int) &char

pub struct Termios {
pub mut:
	iflag  u32
	oflag  u32
	cflag  u32
	lflag  u32
	line   u8
	cc     [19]u8
	ispeed u32
	ospeed u32
}

pub struct Winsize {
pub mut:
	row    u16
	col    u16
	xpixel u16
	ypixel u16
}

pub struct PollFd {
pub mut:
	fd      i32
	events  i16
	revents i16
}

// errno_err renders errno like Go's syscall.Errno.Error.
fn errno_err() IError {
	m := unsafe { cstring_to_vstring(C.strerror(C.errno)) }
	if m.len > 0 && m[0] >= `A` && m[0] <= `Z` {
		return error(m[..1].to_lower() + m[1..])
	}
	return error(m)
}

pub fn ioctl_get_termios(fd int, req u64) !&Termios {
	mut t := &Termios{}
	if C.ioctl(fd, req, voidptr(t)) != 0 {
		return errno_err()
	}
	return t
}

pub fn ioctl_set_termios(fd int, req u64, value &Termios) ! {
	if C.ioctl(fd, req, voidptr(value)) != 0 {
		return errno_err()
	}
}

pub fn ioctl_get_winsize(fd int, req u64) !&Winsize {
	mut w := &Winsize{}
	if C.ioctl(fd, req, voidptr(w)) != 0 {
		return errno_err()
	}
	return w
}

pub fn open(path string, mode int, perm u32) !int {
	fd := C.open(&char(path.str), mode, int(perm))
	if fd < 0 {
		return errno_err()
	}
	return fd
}

pub fn close(fd int) ! {
	if C.close(fd) != 0 {
		return errno_err()
	}
}

pub fn read(fd int, mut p []u8) !int {
	n := C.read(fd, p.data, usize(p.len))
	if n < 0 {
		return errno_err()
	}
	return int(n)
}

pub fn write(fd int, p []u8) !int {
	n := C.write(fd, p.data, usize(p.len))
	if n < 0 {
		return errno_err()
	}
	return int(n)
}

pub fn dup2(oldfd int, newfd int) ! {
	if C.dup2(oldfd, newfd) < 0 {
		return errno_err()
	}
}

pub fn set_nonblock(fd int, nonblocking bool) ! {
	flags := C.fcntl(fd, C.F_GETFL)
	if flags < 0 {
		return errno_err()
	}
	nf := if nonblocking { flags | C.O_NONBLOCK } else { flags & ~C.O_NONBLOCK }
	if C.fcntl(fd, C.F_SETFL, nf) < 0 {
		return errno_err()
	}
}

pub fn setsockopt_int(fd int, level int, opt int, value int) ! {
	v := i32(value)
	if C.setsockopt(fd, level, opt, voidptr(&v), 4) != 0 {
		return errno_err()
	}
}

pub fn poll(mut fds []PollFd, timeout int) !int {
	n := C.poll(fds.data, u64(fds.len), timeout)
	if n < 0 {
		return errno_err()
	}
	return n
}
