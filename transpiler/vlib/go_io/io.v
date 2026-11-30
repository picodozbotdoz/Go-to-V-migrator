// Shim for Go's io package.
module go_io

import go2v

pub const eof = error('EOF')

pub const err_short_write = error('short write')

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
}

pub interface ReadWriter {
	Reader
	Writer
}

pub interface ReadWriteCloser {
	Reader
	Writer
	Closer
}

pub interface ReadSeeker {
	Reader
	Seeker
}

pub interface ReadSeekCloser {
	Reader
	Seeker
	Closer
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
