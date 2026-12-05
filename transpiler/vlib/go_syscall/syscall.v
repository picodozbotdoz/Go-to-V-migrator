// Shim for the Linux subset of Go's syscall package that go2v programs use.
module go_syscall

#include <errno.h>
#include <fcntl.h>
#include <signal.h>
#include <string.h>
#include <unistd.h>
#include <sys/syscall.h>
#include <sys/file.h>

fn C.kill(pid int, sig int) int
fn C.open(path &char, flags int, mode u32) int
fn C.close(fd int) int
fn C.read(fd int, buf voidptr, n usize) isize
fn C.write(fd int, buf voidptr, n usize) isize
fn C.dup(fd int) int
fn C.flock(fd int, how int) int
fn C.strerror(e int) &char

// Errno is syscall.Errno.
pub type Errno = u64

pub fn (e Errno) msg() string {
	// Go's table is glibc's strerror text with a lower-case first letter.
	m := unsafe { cstring_to_vstring(C.strerror(int(e))) }
	if m.len > 1 && m[0] >= `A` && m[0] <= `Z` && !(m[1] >= `A` && m[1] <= `Z`) {
		return m[..1].to_lower() + m[1..]
	}
	return m
}

pub fn (e Errno) code() int {
	return int(e)
}

// ErrnoErrBox carries an Errno inside IError (V needs a struct there).
pub struct ErrnoErrBox {
pub:
	v Errno
}

pub fn (b ErrnoErrBox) msg() string {
	return b.v.msg()
}

pub fn (b ErrnoErrBox) code() int {
	return int(b.v)
}

pub fn (e Errno) str() string {
	return e.msg()
}

pub fn (e Errno) go2v_stringer() {}

pub fn (e Errno) timeout() bool {
	return e == eagain || e == etimedout
}

pub fn (e Errno) temporary() bool {
	return e == eintr || e == emfile || e.timeout()
}

pub const eperm = Errno(1)
pub const enoent = Errno(2)
pub const eintr = Errno(4)
pub const eio = Errno(5)
pub const ebadf = Errno(9)
pub const eagain = Errno(11)
pub const enomem = Errno(12)
pub const eacces = Errno(13)
pub const ebusy = Errno(16)
pub const eexist = Errno(17)
pub const einval = Errno(22)
pub const emfile = Errno(24)
pub const enotty = Errno(25)
pub const epipe = Errno(32)
pub const enetunreach = Errno(101)
pub const econnaborted = Errno(103)
pub const econnreset = Errno(104)
pub const etimedout = Errno(110)
pub const econnrefused = Errno(111)
pub const ehostunreach = Errno(113)

// Signal is syscall.Signal.
pub type Signal = int

pub fn (s Signal) signal() {}

pub fn (s Signal) go2v_signal_num() int {
	return int(s)
}

pub fn (s Signal) str() string {
	return match int(s) {
		1 { 'hangup' }
		2 { 'interrupt' }
		3 { 'quit' }
		9 { 'killed' }
		15 { 'terminated' }
		else { 'signal ${int(s)}' }
	}
}

pub fn (s Signal) go2v_stringer() {}

pub const stdin = 0
pub const stdout = 1
pub const stderr = 2

pub const sighup = Signal(1)
pub const sigint = Signal(2)
pub const sigquit = Signal(3)
pub const sigkill = Signal(9)
pub const sigusr1 = Signal(10)
pub const sigusr2 = Signal(12)
pub const sigpipe = Signal(13)
pub const sigterm = Signal(15)

pub const o_rdonly = 0
pub const o_wronly = 1
pub const o_rdwr = 2
pub const o_creat = 0o100
pub const o_trunc = 0o1000
pub const o_append = 0o2000
pub const o_nonblock = 0o4000
pub const o_cloexec = 0o2000000

pub const sys_ioctl = u64(16)

// SysProcAttr is the Linux syscall.SysProcAttr subset os/exec honours.
pub struct SysProcAttr {
pub mut:
	setsid     bool
	setpgid    bool
	setctty    bool
	noctty     bool
	ctty       int
	foreground bool
	pgid       int
}

// RawConn is syscall.RawConn.
pub interface RawConn {
mut:
	control(f fn (fd usize)) !
	read(f fn (fd usize) bool) !
	write(f fn (fd usize) bool) !
}

fn errno() Errno {
	return Errno(C.errno)
}

pub fn kill(pid int, sig Signal) ! {
	if C.kill(pid, int(sig)) != 0 {
		return ErrnoErrBox{errno()}
	}
}

pub fn open(path string, mode int, perm u32) !int {
	fd := C.open(&char(path.str), mode, perm)
	if fd < 0 {
		return ErrnoErrBox{errno()}
	}
	return fd
}

pub fn close(fd int) ! {
	if C.close(fd) != 0 {
		return ErrnoErrBox{errno()}
	}
}

pub fn dup(fd int) !int {
	r := C.dup(fd)
	if r < 0 {
		return ErrnoErrBox{errno()}
	}
	return r
}

pub fn read(fd int, p []u8) !int {
	n := C.read(fd, p.data, usize(p.len))
	if n < 0 {
		return ErrnoErrBox{errno()}
	}
	return int(n)
}

pub fn write(fd int, p []u8) !int {
	n := C.write(fd, p.data, usize(p.len))
	if n < 0 {
		return ErrnoErrBox{errno()}
	}
	return int(n)
}

// syscall is syscall.Syscall: (r1, r2, errno); errno is 0 on success.
pub fn syscall(trap usize, a1 usize, a2 usize, a3 usize) (usize, usize, Errno) {
	r := i64(C.syscall(i32(trap), voidptr(a1), voidptr(a2), voidptr(a3)))
	if r < 0 {
		return usize(r), 0, errno()
	}
	return usize(r), 0, Errno(0)
}

// syscall6 is syscall.Syscall6.
pub fn syscall6(trap usize, a1 usize, a2 usize, a3 usize, a4 usize, a5 usize, a6 usize) (usize, usize, Errno) {
	r := i64(C.syscall(i32(trap), voidptr(a1), voidptr(a2), voidptr(a3), voidptr(a4), voidptr(a5),
		voidptr(a6)))
	if r < 0 {
		return usize(r), 0, errno()
	}
	return usize(r), 0, Errno(0)
}

pub fn getpid() int {
	return C.getpid()
}

fn C.getpid() int

// process_signal is os.(*Process).Signal: ESRCH reads as Go's
// ErrProcessDone message, other failures carry the Errno.
pub fn process_signal(pid int, sig_num int) ! {
	if C.kill(pid, sig_num) != 0 {
		e := errno()
		if e == 3 {
			return error('os: process already finished')
		}
		return ErrnoErrBox{e}
	}
}

// flock mirrors syscall.Flock.
pub fn flock(fd int, how int) ! {
	if C.flock(fd, how) != 0 {
		return ErrnoErrBox{errno()}
	}
}

// ---- stat/statfs (fs.FileInfo.Sys returns a *Stat_t) ----

#include <sys/statfs.h>
#include <sys/resource.h>

pub struct Timespec {
pub mut:
	sec  i64
	nsec i64
}

// Statt is syscall.Stat_t (linux/amd64 field set).
pub struct Statt {
pub mut:
	dev     u64
	ino     u64
	nlink   u64
	mode    u32
	uid     u32
	gid     u32
	x__pad0 i32
	rdev    u64
	size    i64
	blksize i64
	blocks  i64
	atim    Timespec
	mtim    Timespec
	ctim    Timespec
}

// Statfst is syscall.Statfs_t.
pub struct Statfst {
pub mut:
	type_   i64
	bsize   i64
	blocks  u64
	bfree   u64
	bavail  u64
	files   u64
	ffree   u64
	fsid    [2]i32
	namelen i64
	frsize  i64
	flags   i64
	spare   [4]i64
}

struct C.statfs {
	f_type    i64
	f_bsize   i64
	f_blocks  u64
	f_bfree   u64
	f_bavail  u64
	f_files   u64
	f_ffree   u64
	f_namelen i64
	f_frsize  i64
	f_flags   i64
}

fn C.statfs(&char, &C.statfs) int
fn C.fdatasync(int) int
fn C.setpriority(int, u32, int) int

pub fn statfs(path string, buf_ &Statfst) ! {
	mut buf := unsafe { buf_ }
	mut s := C.statfs{}
	if C.statfs(&char(path.str), &s) != 0 {
		return ErrnoErrBox{errno()}
	}
	buf.type_ = s.f_type
	buf.bsize = s.f_bsize
	buf.blocks = s.f_blocks
	buf.bfree = s.f_bfree
	buf.bavail = s.f_bavail
	buf.files = s.f_files
	buf.ffree = s.f_ffree
	buf.namelen = s.f_namelen
	buf.frsize = s.f_frsize
	buf.flags = s.f_flags
}

pub fn fdatasync(fd int) ! {
	if C.fdatasync(fd) != 0 {
		return ErrnoErrBox{errno()}
	}
}

pub fn setpriority(which int, who int, prio int) ! {
	if C.setpriority(which, u32(who), prio) != 0 {
		return ErrnoErrBox{errno()}
	}
}

// ---- unix socket credentials (godbus): not supported by go2v's net ----

pub struct Ucred {
pub mut:
	pid i32
	uid u32
	gid u32
}

pub struct SocketControlMessage {
pub mut:
	header Cmsghdr
	data   []u8
}

pub struct Cmsghdr {
pub mut:
	len   u64
	level i32
	type_ i32
}

pub fn unix_credentials(ucred &Ucred) []u8 {
	return []u8{}
}

pub fn unix_rights(fds ...int) []u8 {
	return []u8{}
}

pub fn parse_socket_control_message(b []u8) ![]SocketControlMessage {
	return error('go2v: socket control messages are not supported')
}

pub fn parse_unix_rights(m &SocketControlMessage) ![]int {
	return error('go2v: socket control messages are not supported')
}
