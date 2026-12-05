// Shim for Go's os/exec package on top of V's os.Process. Stdout/Stderr
// writers are fed while the child runs (polled pipes); StdoutPipe /
// StderrPipe / StdinPipe hand out the child's pipe ends directly.
module go_os_exec

import os
import time
import go2v
import go_io
import go_context
import go_syscall

pub const err_not_found = error('executable file not found in \$PATH')
pub const err_dot = error('cannot run executable found relative to current directory')
pub const err_wait_delay = error('exec: WaitDelay expired before I/O complete')

struct NilWriter {}

fn (mut w NilWriter) write(p []u8) !int {
	return p.len
}

struct NilReader {}

fn (mut r NilReader) read(mut p []u8) !int {
	return go_io.eof
}

@[heap]
pub struct Cmd {
pub mut:
	path          string
	args          []string
	env           []string
	dir           string
	stdin         go_io.Reader = go_io.Reader(NilReader{})
	stdout        go_io.Writer = go_io.Writer(NilWriter{})
	stderr        go_io.Writer = go_io.Writer(NilWriter{})
	extra_files   []&go2v.File
	sys_proc_attr &go_syscall.SysProcAttr = unsafe { nil }
	process       &go2v.OsProcess         = unsafe { nil }
	process_state &go2v.OsProcessState    = unsafe { nil }
	err_          IError = IError(none)
	cancel        fn () ! = unsafe { nil }
	wait_delay    i64
mut:
	ctx          ?go_context.Context
	has_stdin    bool
	has_stdout   bool
	has_stderr   bool
	pipe_out     bool
	pipe_err     bool
	pipe_in      bool
	vp           &os.Process = unsafe { nil }
	started      bool
	finished     bool
}

// look_path mirrors exec.LookPath.
pub fn look_path(file string) !string {
	if file.contains('/') {
		if os.is_file(file) && os.is_executable(file) {
			return file
		}
		return error('exec: "${file}": ${err_not_found}')
	}
	for dir in os.getenv('PATH').split(':') {
		d := if dir == '' { '.' } else { dir }
		p := os.join_path(d, file)
		if os.is_file(p) && os.is_executable(p) {
			return p
		}
	}
	return error('exec: "${file}": ${err_not_found}')
}

pub fn command(name string, arg ...string) &Cmd {
	mut c := &Cmd{
		path: name
		args: [name]
	}
	c.args << arg
	if !name.contains('/') {
		if lp := look_path(name) {
			c.path = lp
		} else {
			c.err_ = err
		}
	}
	return c
}

pub fn command_context(ctx go_context.Context, name string, arg ...string) &Cmd {
	mut c := command(name, ...arg)
	c.ctx = ctx
	return c
}

pub fn (c &Cmd) str() string {
	return c.args.join(' ')
}

pub fn (c &Cmd) environ() []string {
	if c.env.len > 0 {
		return c.env.clone()
	}
	mut out := []string{}
	for k, v in os.environ() {
		out << '${k}=${v}'
	}
	return out
}

fn (c &Cmd) user_set(w go_io.Writer) bool {
	return w !is NilWriter
}

pub fn (mut c Cmd) start() ! {
	if c.err_ !is none {
		return c.err_
	}
	if c.started {
		return error('exec: already started')
	}
	if mut ctx := c.ctx {
		ctx.err_() or { return err }
	}
	mut p := os.new_process(c.path)
	if c.args.len > 1 {
		p.set_args(c.args[1..])
	}
	if c.dir != '' {
		p.set_work_folder(c.dir)
	}
	if c.env.len > 0 {
		mut m := map[string]string{}
		for kv in c.env {
			i := kv.index('=') or { continue }
			m[kv[..i]] = kv[i + 1..]
		}
		p.set_environment(m)
	}
	if !isnil(c.sys_proc_attr) && c.sys_proc_attr.setpgid {
		p.use_pgroup = true
	}
	p.set_redirect_stdio()
	p.run()
	if p.status != .running && p.status != .exited {
		return error('fork/exec ${c.path}: ${p.err}')
	}
	c.vp = p
	c.started = true
	c.process = &go2v.OsProcess{
		pid: p.pid
		vp:  p
	}
	// feed stdin unless the caller took the pipe
	if !c.pipe_in {
		mut buf := []u8{len: 32768}
		for {
			n := c.stdin.read(mut buf) or { 0 }
			if n <= 0 {
				break
			}
			p.stdin_write(buf[..n].bytestr())
		}
		close_fd(p.stdio_fd[0])
	}
}

fn close_fd(fd int) {
	if fd > 0 {
		C.close(fd)
	}
}

fn (mut c Cmd) drain(final bool) {
	mut p := c.vp
	for {
		mut got := false
		if !c.pipe_out {
			s := if final { p.stdout_slurp() } else { p.stdout_read() }
			if s.len > 0 {
				got = true
				c.stdout.write(s.bytes()) or {}
			}
		}
		if !c.pipe_err {
			s := if final { p.stderr_slurp() } else { p.stderr_read() }
			if s.len > 0 {
				got = true
				c.stderr.write(s.bytes()) or {}
			}
		}
		if final || !got {
			break
		}
	}
}

pub fn (mut c Cmd) wait() ! {
	if !c.started {
		return error('exec: not started')
	}
	if c.finished {
		return error('exec: Wait was already called')
	}
	mut p := c.vp
	for p.is_alive() {
		c.drain(false)
		if mut ctx := c.ctx {
			ctx.err_() or {
				if c.cancel != unsafe { nil } {
					c.cancel() or {}
				} else {
					p.signal_kill()
				}
				break
			}
		}
		time.sleep(2 * time.millisecond)
	}
	p.wait()
	c.drain(true)
	c.finished = true
	code := if p.status == .aborted { -1 } else { p.code }
	c.process_state = &go2v.OsProcessState{
		pid_:  p.pid
		code:  code
		state: p.status == .exited
	}
	if mut ctx := c.ctx {
		ctx.err_() or { return err }
	}
	if code != 0 {
		return IError(&ExitError{
			process_state: c.process_state
		})
	}
}

pub fn (mut c Cmd) run() ! {
	c.start()!
	c.wait()!
}

pub fn (mut c Cmd) output() ![]u8 {
	if c.user_set(c.stdout) {
		return error('exec: Stdout already set')
	}
	mut out := go2v.new_val[CaptureWriter](CaptureWriter{})
	mut errw := go2v.new_val[CaptureWriter](CaptureWriter{})
	c.stdout = go_io.Writer(out)
	if !c.user_set(c.stderr) {
		c.stderr = go_io.Writer(errw)
	}
	c.run() or {
		if err is &ExitError {
			mut e := unsafe { &ExitError(err) }
			e.stderr = errw.buf.clone()
		}
		return go2v.partial([go2v.pany(out.buf.clone())], err)
	}
	return out.buf.clone()
}

pub fn (mut c Cmd) combined_output() ![]u8 {
	if c.user_set(c.stdout) || c.user_set(c.stderr) {
		return error('exec: Stdout already set')
	}
	mut out := go2v.new_val[CaptureWriter](CaptureWriter{})
	c.stdout = go_io.Writer(out)
	c.stderr = go_io.Writer(out)
	c.run() or { return go2v.partial([go2v.pany(out.buf.clone())], err) }
	return out.buf.clone()
}

pub struct CaptureWriter {
pub mut:
	buf []u8
}

pub fn (mut w CaptureWriter) write(p []u8) !int {
	w.buf << p
	return p.len
}

// PipeReader reads one of the child's output pipes.
pub struct PipeReader {
mut:
	c    &Cmd = unsafe { nil }
	kind int
	rest []u8
	eof  bool
}

pub fn (mut r PipeReader) read(mut p []u8) !int {
	if r.rest.len == 0 && !r.eof {
		s, n := os.fd_read(r.c.vp.stdio_fd[r.kind], 32768)
		if n <= 0 {
			r.eof = true
		} else {
			r.rest = s.bytes()
		}
	}
	if r.rest.len == 0 {
		return go_io.eof
	}
	n := if p.len < r.rest.len { p.len } else { r.rest.len }
	for i in 0 .. n {
		p[i] = r.rest[i]
	}
	r.rest = r.rest[n..].clone()
	return n
}

pub fn (mut r PipeReader) close() ! {
	r.eof = true
}

// PipeWriter writes the child's stdin.
pub struct PipeWriter {
mut:
	c      &Cmd = unsafe { nil }
	closed bool
}

pub fn (mut w PipeWriter) write(p []u8) !int {
	if w.closed {
		return error('write |1: file already closed')
	}
	w.c.vp.stdin_write(p.bytestr())
	return p.len
}

pub fn (mut w PipeWriter) close() ! {
	if !w.closed {
		w.closed = true
		close_fd(w.c.vp.stdio_fd[0])
	}
}

pub fn (mut c Cmd) stdout_pipe() !go_io.ReadCloser {
	if c.started {
		return error('exec: StdoutPipe after process started')
	}
	c.pipe_out = true
	return go_io.ReadCloser(&PipeReader{
		c:    unsafe { c }
		kind: 1
	})
}

pub fn (mut c Cmd) stderr_pipe() !go_io.ReadCloser {
	if c.started {
		return error('exec: StderrPipe after process started')
	}
	c.pipe_err = true
	return go_io.ReadCloser(&PipeReader{
		c:    unsafe { c }
		kind: 2
	})
}

pub fn (mut c Cmd) stdin_pipe() !go_io.WriteCloser {
	if c.started {
		return error('exec: StdinPipe after process started')
	}
	c.pipe_in = true
	return go_io.WriteCloser(&PipeWriter{
		c: unsafe { c }
	})
}

// ExitError mirrors exec.ExitError (it embeds *os.ProcessState in Go).
pub struct ExitError {
pub mut:
	process_state &go2v.OsProcessState = unsafe { nil }
	stderr        []u8
}

pub fn (e &ExitError) msg() string {
	return e.process_state.str()
}

pub fn (e &ExitError) code() int {
	return 0
}

pub fn (e &ExitError) exit_code() int {
	return e.process_state.exit_code()
}

pub fn (e &ExitError) success() bool {
	return e.process_state.success()
}

pub fn (e &ExitError) exited() bool {
	return e.process_state.exited()
}

pub fn (e &ExitError) pid() int {
	return e.process_state.pid()
}

// Error mirrors exec.Error.
pub struct Error_ {
pub mut:
	name string
	err_ IError = IError(none)
}

pub fn (e &Error_) msg() string {
	return 'exec: "${e.name}": ${e.err_.msg()}'
}

pub fn (e &Error_) code() int {
	return 0
}
