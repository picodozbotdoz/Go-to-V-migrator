// Shim for Go's io package.
module go_io

import go2v
import time

pub const eof = error('EOF')

pub const err_short_write = error('short write')

pub const err_short_buffer = error('short buffer')

pub const err_unexpected_eof = error('unexpected EOF')

pub const err_no_progress = error('multiple Read calls return no data or error')

pub interface Writer {
mut:
	write(p []u8) !int
}

pub interface StringWriter {
mut:
	write_string(s string) !int
}

pub interface ByteWriter {
mut:
	write_byte(c u8) !
}

pub interface WriterTo {
mut:
	write_to(mut w Writer) !i64
}

pub interface ReaderFrom {
mut:
	read_from(mut r Reader) !i64
}

pub interface WriteCloser {
Writer
mut:
	close() !
}

pub interface Reader {
mut:
	read(mut p []u8) !int
}

pub fn read_all(r_ Reader) ![]u8 {
	mut r := r_ // interface values share the reader they hold
	mut out := []u8{}
	mut buf := []u8{len: 4096}
	for {
		mut rerr := IError(none)
		n := r.read(mut buf) or {
			rerr = go2v.partial_err(err)
			go2v.partial_val(err, 0, 0)
		}
		if n > 0 {
			out << buf[..n]
		}
		if rerr !is none {
			if rerr.msg() == 'EOF' {
				return out
			}
			if out.len > 0 {
				return go2v.partial([go2v.Any(out)], rerr)
			}
			return rerr
		}
		if n == 0 {
			return out
		}
	}
	return out
}

pub interface ReaderAt {
mut:
	read_at(mut p []u8, off i64) !int
}

pub interface ByteReader {
mut:
	read_byte() !u8
}

pub interface ByteScanner {
mut:
	read_byte() !u8
	unread_byte() !
}

pub interface RuneReader {
mut:
	read_rune() !(rune, int)
}

pub interface RuneScanner {
mut:
	read_rune() !(rune, int)
	unread_rune() !
}

pub const seek_start = 0
pub const seek_current = 1
pub const seek_end = 2

pub const err_closed_pipe = error('io: read/write on closed pipe')

pub interface Closer {
mut:
	close() !
}

pub interface Seeker {
mut:
	seek(offset i64, whence int) !i64
}

pub interface ReadCloser {
	Reader
	Closer
	// own method: V treats method-less interfaces as empty (implemented
	// by every type in the program)
mut:
	read(mut p []u8) !int
}

pub interface ReadWriter {
	Reader
	Writer
	// own method: V treats method-less interfaces as empty (implemented
	// by every type in the program)
mut:
	read(mut p []u8) !int
}

pub interface ReadWriteCloser {
	Reader
	Writer
	Closer
	// own method: V treats method-less interfaces as empty (implemented
	// by every type in the program)
mut:
	read(mut p []u8) !int
}

pub interface ReadSeeker {
	Reader
	Seeker
	// own method: V treats method-less interfaces as empty (implemented
	// by every type in the program)
mut:
	read(mut p []u8) !int
}

pub interface ReadSeekCloser {
	ReadSeeker // embedded whole so a ReadSeekCloser converts to io.ReadSeeker in V
	ReadCloser // and to io.ReadCloser
	// own method: V treats method-less interfaces as empty (implemented
	// by every type in the program)
mut:
	read(mut p []u8) !int
}

pub interface WriteSeeker {
	Writer
	Seeker
	// own method: V treats method-less interfaces as empty (implemented
	// by every type in the program)
mut:
	write(p []u8) !int
}

pub interface ReadWriteSeeker {
	ReadSeeker // converts to io.ReadSeeker in V
	Writer
	// own method: V treats method-less interfaces as empty (implemented
	// by every type in the program)
mut:
	read(mut p []u8) !int
}

// copy is io.Copy: read src until EOF, writing everything to dst.
pub fn copy_(dst_ Writer, src_ Reader) !i64 {
	mut dst := dst_
	mut src := src_
	mut buf := []u8{len: 32 * 1024}
	mut total := i64(0)
	for {
		mut rerr := IError(none)
		n := src.read(mut buf) or {
			rerr = go2v.partial_err(err)
			go2v.partial_val(err, 0, 0)
		}
		if n > 0 {
			w := dst.write(buf[..n]) or {
				werr := go2v.partial_err(err)
				total += i64(go2v.partial_val(err, 0, 0))
				return copy_ret(total, werr)
			}
			total += w
			if w != n {
				return copy_ret(total, err_short_write)
			}
		}
		if rerr !is none {
			if rerr.msg() == 'EOF' {
				return total
			}
			return copy_ret(total, rerr)
		}
	}
	return total
}

fn copy_ret(total i64, err IError) !i64 {
	if total == 0 {
		return err
	}
	return go2v.partial([go2v.Any(total)], err)
}

// copy_buffer is io.CopyBuffer (the buffer is only a hint here).
pub fn copy_buffer(dst Writer, src Reader, buf []u8) !i64 {
	return copy_(dst, src)
}

pub fn copy_n(dst Writer, src Reader, n i64) !i64 {
	mut cerr := IError(none)
	written := copy_(dst, limit_reader(src, n)) or {
		cerr = go2v.partial_err(err)
		go2v.partial_val(err, 0, i64(0))
	}
	if written == n {
		return n
	}
	if written < n && cerr is none {
		cerr = eof
	}
	return copy_ret(written, cerr)
}

// read_full is io.ReadFull.
// (buffers are taken by value: V slices share their storage)
pub fn read_full(r Reader, buf []u8) !int {
	return read_at_least(r, buf, buf.len)
}

pub fn read_at_least(r_ Reader, buf_ []u8, min int) !int {
	mut r := r_
	mut buf := unsafe { buf_ }
	if buf.len < min {
		return error('short buffer')
	}
	mut n := 0
	mut rerr := IError(none)
	for n < min && rerr is none {
		mut part := unsafe { buf[n..] }
		k := r.read(mut part) or {
			rerr = go2v.partial_err(err)
			go2v.partial_val(err, 0, 0)
		}
		n += k
	}
	if n >= min {
		return n
	}
	if n > 0 && rerr.msg() == 'EOF' {
		rerr = err_unexpected_eof
	}
	if n == 0 {
		return rerr
	}
	return go2v.partial([go2v.Any(n)], rerr)
}

pub fn write_string(w_ Writer, s string) !int {
	mut w := w_
	return w.write(s.bytes())
}

@[heap]
pub struct LimitedReader {
pub mut:
	r Reader
	n i64
}

pub fn limit_reader(r Reader, n i64) Reader {
	return Reader(&LimitedReader{
		r: r
		n: n
	})
}

pub fn (mut l LimitedReader) read(mut p []u8) !int {
	if l.n <= 0 {
		return eof
	}
	mut q := unsafe { p[..] }
	if i64(q.len) > l.n {
		q = unsafe { p[..int(l.n)] }
	}
	n := l.r.read(mut q)!
	l.n -= n
	return n
}

pub struct NopCloserT {
mut:
	r Reader
}

pub fn (mut c NopCloserT) read(mut p []u8) !int {
	return c.r.read(mut p)
}

pub fn (mut c NopCloserT) close() ! {
}

pub fn nop_closer(r Reader) ReadCloser {
	return ReadCloser(&NopCloserT{
		r: r
	})
}

pub struct DiscardT {}

pub fn (mut d DiscardT) write(p []u8) !int {
	return p.len
}

pub fn (mut d DiscardT) write_string(s string) !int {
	return s.len
}

pub const discard = Writer(&DiscardT{})

@[heap]
pub struct MultiWriterT {
mut:
	ws []Writer
}

pub fn (mut m MultiWriterT) write(p []u8) !int {
	for mut w in m.ws {
		n := w.write(p)!
		if n != p.len {
			return err_short_write
		}
	}
	return p.len
}

pub fn multi_writer(ws ...Writer) Writer {
	return Writer(&MultiWriterT{
		ws: ws
	})
}

@[heap]
pub struct MultiReaderT {
mut:
	rs []Reader
}

pub fn (mut m MultiReaderT) read(mut p []u8) !int {
	for m.rs.len > 0 {
		n := m.rs[0].read(mut p) or {
			if err.msg() == 'EOF' {
				m.rs.delete(0)
				continue
			}
			return err
		}
		if n > 0 {
			return n
		}
	}
	return eof
}

pub fn multi_reader(rs ...Reader) Reader {
	return Reader(&MultiReaderT{
		rs: rs
	})
}


// ---- io.Pipe ----

@[heap]
struct PipeState {
mut:
	ch       chan []u8
	ack      chan int
	rerr     IError = IError(none) // error reads report after close
	werr     IError = IError(none) // error writes report after reader close
	wclosed  bool
	rclosed  bool
	leftover []u8
}

@[heap]
pub struct PipeReader {
mut:
	p &PipeState
}

@[heap]
pub struct PipeWriter {
mut:
	p &PipeState
}

// pipe is io.Pipe: each Write hands its data to Reads and blocks until
// they have consumed all of it.
pub fn pipe() (&PipeReader, &PipeWriter) {
	st := &PipeState{
		ch:  chan []u8{}
		ack: chan int{}
	}
	return &PipeReader{
		p: st
	}, &PipeWriter{
		p: st
	}
}

pub fn (mut r PipeReader) read(mut b []u8) !int {
	mut p := r.p
	if p.rclosed {
		return err_closed_pipe
	}
	if p.leftover.len == 0 {
		chunk := <-p.ch or {
			if p.rerr !is none {
				return p.rerr
			}
			return eof
		}
		p.leftover = chunk
	}
	n := copy(mut b, p.leftover)
	p.leftover = p.leftover[n..]
	if p.leftover.len == 0 {
		p.ack <- 0
	}
	return n
}

pub fn (mut r PipeReader) close() ! {
	r.close_with_error(IError(none))!
}

pub fn (mut r PipeReader) close_with_error(err IError) ! {
	mut p := r.p
	if !p.rclosed {
		p.rclosed = true
		p.werr = if err is none { err_closed_pipe } else { err }
		p.ack.close()
	}
}

pub fn (mut w PipeWriter) write(b []u8) !int {
	mut p := w.p
	if p.wclosed {
		return err_closed_pipe
	}
	if p.rclosed {
		return p.werr
	}
	if b.len == 0 {
		return 0
	}
	p.ch <- b.clone()
	go2v.sel_notify()
	_ := <-p.ack or { return p.werr }
	return b.len
}

pub fn (mut w PipeWriter) close() ! {
	w.close_with_error(IError(none))!
}

pub fn (mut w PipeWriter) close_with_error(err IError) ! {
	mut p := w.p
	if !p.wclosed {
		p.wclosed = true
		p.rerr = err
		p.ch.close()
	}
}

// SectionReader mirrors io.SectionReader.
pub struct SectionReader {
mut:
	r     ReaderAt
	base  i64
	off   i64
	limit i64
	n     i64
}

pub fn new_section_reader(r ReaderAt, off i64, n i64) &SectionReader {
	mut remaining := i64(0)
	max_int64 := i64(0x7fffffffffffffff)
	if off <= max_int64 - n {
		remaining = n + off
	} else {
		remaining = max_int64
	}
	return &SectionReader{
		r:     r
		base:  off
		off:   off
		limit: remaining
		n:     n
	}
}

pub fn (mut s SectionReader) read(mut p []u8) !int {
	if s.off >= s.limit {
		return eof
	}
	max := s.limit - s.off
	if i64(p.len) > max {
		mut q := unsafe { p[..int(max)] }
		n := s.r.read_at(mut q, s.off)!
		s.off += i64(n)
		return n
	}
	n := s.r.read_at(mut p, s.off)!
	s.off += i64(n)
	return n
}

pub fn (mut s SectionReader) seek(offset i64, whence int) !i64 {
	mut off := offset
	match whence {
		seek_start { off += s.base }
		seek_current { off += s.off }
		seek_end { off += s.limit }
		else { return error('Seek: invalid whence') }
	}
	if off < s.base {
		return error('Seek: invalid offset')
	}
	s.off = off
	return off - s.base
}

pub fn (mut s SectionReader) read_at(mut p []u8, off_ i64) !int {
	if off_ < 0 || off_ >= s.size() {
		return eof
	}
	off := off_ + s.base
	max := s.limit - off
	if i64(p.len) > max {
		mut q := unsafe { p[..int(max)] }
		return s.r.read_at(mut q, off)
	}
	return s.r.read_at(mut p, off)
}

pub fn (s &SectionReader) size() i64 {
	return s.limit - s.base
}

pub fn (s &SectionReader) outer() (ReaderAt, i64, i64) {
	return s.r, s.base, s.n
}

// GoLogger mirrors log.Logger (log.New): prefix and the date/time flags.
@[heap]
pub struct GoLogger {
pub mut:
	w      Writer
	prefix string
	flag   int
}

pub fn log_new(w Writer, prefix string, flag int) &GoLogger {
	return &GoLogger{
		w:      w
		prefix: prefix
		flag:   flag
	}
}

pub fn (l &GoLogger) output(calldepth int, s string) ! {
	mut w := l.w
	mut line := ''
	if l.flag & 64 == 0 {
		line += l.prefix
	}
	if l.flag & 7 != 0 {
		t := if l.flag & 32 != 0 { time.utc() } else { time.now() }
		if l.flag & 1 != 0 {
			line += '${t.year:04d}/${t.month:02d}/${t.day:02d} '
		}
		if l.flag & 6 != 0 {
			line += '${t.hour:02d}:${t.minute:02d}:${t.second:02d}'
			if l.flag & 4 != 0 {
				line += '.${t.nanosecond / 1000:06d}'
			}
			line += ' '
		}
	}
	if l.flag & 64 != 0 {
		line += l.prefix
	}
	line += s
	if !line.ends_with('\n') {
		line += '\n'
	}
	w.write(line.bytes())!
}

pub fn (l &GoLogger) print(s string) {
	l.output(2, s) or {}
}

// printf lets *log.Logger satisfy user interfaces with Printf (direct
// calls are lowered to print by go2v).
pub fn (l &GoLogger) printf(format string, args ...go2v.Any) {
	l.output(2, go2v.sprintf(format, args)) or {}
}

fn sprint_args(args []go2v.Any, ln bool) string {
	mut out := ''
	for i, a in args {
		is_str := a is string
		if i > 0 && (ln || (!is_str && !(args[i - 1] is string))) {
			out += ' '
		}
		out += go2v.sprintf('%v', [a])
	}
	return out
}

pub fn (l &GoLogger) print_(args ...go2v.Any) {
	l.output(2, sprint_args(args, false)) or {}
}

pub fn (l &GoLogger) println_(args ...go2v.Any) {
	l.output(2, sprint_args(args, true)) or {}
}

// method forms, for forwarders of an embedded *log.Logger
pub fn (l &GoLogger) fatal(args ...go2v.Any) {
	logger_fatal(l, sprint_args(args, false))
}

pub fn (l &GoLogger) fatalf(format string, args ...go2v.Any) {
	logger_fatal(l, go2v.sprintf(format, args))
}

pub fn (l &GoLogger) fatalln(args ...go2v.Any) {
	logger_fatal(l, sprint_args(args, true))
}

pub fn (l &GoLogger) panic_(args ...go2v.Any) {
	logger_panic(l, sprint_args(args, false))
}

pub fn (l &GoLogger) panicf(format string, args ...go2v.Any) {
	logger_panic(l, go2v.sprintf(format, args))
}

pub fn (l &GoLogger) panicln(args ...go2v.Any) {
	logger_panic(l, sprint_args(args, true))
}

pub fn logger_fatal(l &GoLogger, s string) {
	l.output(2, s) or {}
	exit(1)
}

pub fn logger_panic(l &GoLogger, s string) {
	l.output(2, s) or {}
	panic(s)
}

pub fn (l &GoLogger) set_output(w Writer) {
	mut ml := unsafe { l }
	ml.w = w
}

pub fn (l &GoLogger) set_prefix(p string) {
	mut ml := unsafe { l }
	ml.prefix = p
}

pub fn (l &GoLogger) set_flags(f int) {
	mut ml := unsafe { l }
	ml.flag = f
}

pub fn (l &GoLogger) writer() Writer {
	return l.w
}

pub fn (l &GoLogger) prefix() string {
	return l.prefix
}

pub fn (l &GoLogger) flags() int {
	return l.flag
}
