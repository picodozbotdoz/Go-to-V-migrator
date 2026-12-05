// Shim for golang.org/x/sys/unix (linux): the terminal, fd and poll calls
// picoclaw and its terminal libraries use. Constants are folded by go2v.
module x_sys_unix

import go_syscall

#include <sys/ioctl.h>
#include <poll.h>
#include <sys/socket.h>
#include <fcntl.h>
#include <unistd.h>
#include <sys/mman.h>
#include <sys/syscall.h>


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
	// an Errno, so errors.Is(err, unix.EINTR) and err == unix.EAGAIN work
	return go_syscall.ErrnoErrBox{go_syscall.Errno(C.errno)}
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

pub fn read(fd int, p []u8) !int {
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

pub fn poll(fds []PollFd, timeout int) !int {
	n := C.poll(fds.data, u64(fds.len), timeout)
	if n < 0 {
		return errno_err()
	}
	return n
}

#define go2v_raw_syscall syscall

fn C.go2v_raw_syscall(i64, i64, i64, i64, i64, i64, i64) i64
fn C.mmap(voidptr, usize, int, int, int, i64) voidptr
fn C.munmap(voidptr, usize) int

// syscall/syscall6: raw Linux syscalls (Go's unix.Syscall contract: on
// failure r1 is -1 and err the errno).
pub fn syscall(trap usize, a1 usize, a2 usize, a3 usize) (usize, usize, go_syscall.Errno) {
	r := C.go2v_raw_syscall(i64(trap), i64(a1), i64(a2), i64(a3), 0, 0, 0)
	if r == -1 {
		return usize(r), 0, go_syscall.Errno(C.errno)
	}
	return usize(r), 0, go_syscall.Errno(0)
}

pub fn syscall6(trap usize, a1 usize, a2 usize, a3 usize, a4 usize, a5 usize, a6 usize) (usize, usize, go_syscall.Errno) {
	r := C.go2v_raw_syscall(i64(trap), i64(a1), i64(a2), i64(a3), i64(a4), i64(a5), i64(a6))
	if r == -1 {
		return usize(r), 0, go_syscall.Errno(C.errno)
	}
	return usize(r), 0, go_syscall.Errno(0)
}

pub fn raw_syscall(trap usize, a1 usize, a2 usize, a3 usize) (usize, usize, go_syscall.Errno) {
	return syscall(trap, a1, a2, a3)
}

pub fn raw_syscall6(trap usize, a1 usize, a2 usize, a3 usize, a4 usize, a5 usize, a6 usize) (usize, usize, go_syscall.Errno) {
	return syscall6(trap, a1, a2, a3, a4, a5, a6)
}

pub fn mmap_ptr(fd int, offset i64, addr voidptr, length usize, prot int, flags int) !voidptr {
	p := C.mmap(addr, length, prot, flags, fd, offset)
	if i64(p) == -1 {
		return errno_err()
	}
	return p
}

pub fn munmap_ptr(addr voidptr, length usize) ! {
	if C.munmap(addr, length) != 0 {
		return errno_err()
	}
}

// ---- reasonix: flock, *at, epoll, inotify, mmap/madvise/mlock ----

#include <sys/file.h>
#include <sys/epoll.h>
#include <sys/inotify.h>
#include <stdio.h>

fn C.flock(int, int) int
fn C.openat(int, &char, int, ...int) int
fn C.unlinkat(int, &char, int) int
fn C.renameat(int, &char, int, &char) int
fn C.mkdirat(int, &char, u32) int
fn C.epoll_create1(int) int
fn C.epoll_ctl(int, int, int, voidptr) int
fn C.epoll_wait(int, voidptr, int, int) int
fn C.inotify_init1(int) int
fn C.inotify_add_watch(int, &char, u32) int
fn C.inotify_rm_watch(int, int) int
fn C.madvise(voidptr, usize, int) int
fn C.mlock(voidptr, usize) int
fn C.munlock(voidptr, usize) int

// EpollEvent matches the kernel's packed struct epoll_event on amd64.
pub struct EpollEvent {
pub mut:
	events u32
	fd     i32
	pad    i32
}

pub struct InotifyEvent {
pub mut:
	wd     i32
	mask   u32
	cookie u32
	len    u32
}

pub fn flock(fd int, how int) ! {
	if C.flock(fd, how) != 0 {
		return errno_err()
	}
}

pub fn openat(dirfd int, path string, flags int, mode u32) !int {
	fd := C.openat(dirfd, &char(path.str), flags, int(mode))
	if fd < 0 {
		return errno_err()
	}
	return fd
}

pub fn unlinkat(dirfd int, path string, flags int) ! {
	if C.unlinkat(dirfd, &char(path.str), flags) != 0 {
		return errno_err()
	}
}

pub fn renameat(olddirfd int, oldpath string, newdirfd int, newpath string) ! {
	if C.renameat(olddirfd, &char(oldpath.str), newdirfd, &char(newpath.str)) != 0 {
		return errno_err()
	}
}

pub fn renameat2(olddirfd int, oldpath string, newdirfd int, newpath string, flags u64) ! {
	// SYS_renameat2 = 316 on amd64
	r := C.go2v_raw_syscall(316, olddirfd, i64(oldpath.str), newdirfd, i64(newpath.str), i64(flags), 0)
	if r < 0 {
		return errno_err()
	}
}

pub fn mkdirat(dirfd int, path string, mode u32) ! {
	if C.mkdirat(dirfd, &char(path.str), mode) != 0 {
		return errno_err()
	}
}

pub fn fcntl_int(fd usize, cmd int, arg int) !int {
	r := C.fcntl(int(fd), cmd, arg)
	if r < 0 {
		return errno_err()
	}
	return r
}

pub fn epoll_create1(flag int) !int {
	fd := C.epoll_create1(flag)
	if fd < 0 {
		return errno_err()
	}
	return fd
}

pub fn epoll_ctl(epfd int, op int, fd int, event &EpollEvent) ! {
	if C.epoll_ctl(epfd, op, fd, voidptr(event)) != 0 {
		return errno_err()
	}
}

pub fn epoll_wait(epfd int, events []EpollEvent, msec int) !int {
	n := C.epoll_wait(epfd, events.data, events.len, msec)
	if n < 0 {
		return errno_err()
	}
	return n
}

pub fn inotify_init1(flags int) !int {
	fd := C.inotify_init1(flags)
	if fd < 0 {
		return errno_err()
	}
	return fd
}

pub fn inotify_add_watch(fd int, path string, mask u32) !int {
	wd := C.inotify_add_watch(fd, &char(path.str), mask)
	if wd < 0 {
		return errno_err()
	}
	return wd
}

pub fn inotify_rm_watch(fd int, wd u32) !int {
	r := C.inotify_rm_watch(fd, int(wd))
	if r < 0 {
		return errno_err()
	}
	return r
}

pub fn mmap(fd int, offset i64, length int, prot int, flags int) ![]u8 {
	p := C.mmap(unsafe { nil }, usize(length), prot, flags, fd, offset)
	if i64(p) == -1 {
		return errno_err()
	}
	return unsafe { (&u8(p)).vbytes(length) }
}

pub fn munmap(b []u8) ! {
	if b.len == 0 {
		return
	}
	if C.munmap(b.data, usize(b.len)) != 0 {
		return errno_err()
	}
}

pub fn madvise(b []u8, advice int) ! {
	if C.madvise(b.data, usize(b.len), advice) != 0 {
		return errno_err()
	}
}

pub fn mlock(b []u8) ! {
	if C.mlock(b.data, usize(b.len)) != 0 {
		return errno_err()
	}
}

pub fn munlock(b []u8) ! {
	if C.munlock(b.data, usize(b.len)) != 0 {
		return errno_err()
	}
}
