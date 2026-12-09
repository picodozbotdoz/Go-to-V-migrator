// Shim for Go's net/http package. The server speaks HTTP/1.1 over the
// go_net TCP shim (one request per connection, streaming through Flush);
// the client is V's net.http fetch. Header is a map like Go's; methods take
// &Header so ResponseWriter.Header() edits reach the response.
module go_net_http

import strings
import os
import net.http as vhttp
import go2v
import go_io
import go_net
import go_net_url
import go_context
import go_time
import go_bufio

pub const err_server_closed = error('http: Server closed')
pub const err_body_not_allowed = error('http: request method or response status code does not allow body')
pub const err_handler_timeout = error('http: Handler timeout')
pub const err_no_cookie = error('http: named cookie not present')
pub const err_use_last_response = error('net/http: use last response')
pub const err_missing_file = error('http: no such file')
pub const err_not_supported = error('feature not supported')
pub const err_abort_handler = error('net/http: abort Handler')

pub const time_format = 'Mon, 02 Jan 2006 15:04:05 GMT'
pub const default_max_header_bytes = 1 << 20

// ---- Header ----

pub type Header = map[string][]string

pub fn canonical_header_key(s string) string {
	for c in s {
		if c == ` ` || c == `\t` || c == `\n` || c == `\r` || c == `:` {
			return s
		}
	}
	mut b := s.bytes()
	mut upper := true
	for i, c in b {
		if upper && c >= `a` && c <= `z` {
			b[i] = c - 32
		} else if !upper && c >= `A` && c <= `Z` {
			b[i] = c + 32
		}
		upper = c == `-`
	}
	return b.bytestr()
}

pub fn (h &Header) set(key string, value string) {
	unsafe {
		mut p := h
		(*p)[canonical_header_key(key)] = [value]
	}
}

pub fn (h &Header) add(key string, value string) {
	k := canonical_header_key(key)
	unsafe {
		mut p := h
		if k in *p {
			mut vs := (*p)[k]
			vs << value
			(*p)[k] = vs
		} else {
			(*p)[k] = [value]
		}
	}
}

pub fn (h &Header) del(key string) {
	unsafe {
		mut p := h
		(*p).delete(canonical_header_key(key))
	}
}

pub fn (h Header) get(key string) string {
	vs := h[canonical_header_key(key)] or { return '' }
	if vs.len == 0 {
		return ''
	}
	return vs[0]
}

pub fn (h Header) values_(key string) []string {
	return h[canonical_header_key(key)] or { []string{} }
}

pub fn (h Header) clone_() Header {
	return header_clone(h)
}

// header_clone: V binds r.header.clone() through a pointer to the builtin
// map clone (invalid C), so internal callers use this.
pub fn header_clone(h Header) Header {
	mut out := Header(map[string][]string{})
	for k, v in h {
		out[k] = v.clone()
	}
	return out
}

fn (h Header) sorted_keys() []string {
	mut ks := h.keys()
	ks.sort()
	return ks
}

// write_subset is Header.WriteSubset: wire format, sorted keys, keys in
// exclude left out.
pub fn (h Header) write_subset(w go_io.Writer, exclude map[string]bool) ! {
	mut ww := w
	for k in h.sorted_keys() {
		if exclude[k] {
			continue
		}
		vals := h[k] // V 0.5.3: `for v in alias_map[k]` emits C indexing on the map
		for v in vals {
			line := k + ': ' + v.replace_each(['\r', ' ', '\n', ' ']).trim_space() + '\r\n'
			ww.write(line.bytes())!
		}
	}
}

// write is Header.Write.
pub fn (h Header) write(w go_io.Writer) ! {
	h.write_subset(w, map[string]bool{})!
}

// ---- status ----

const status_texts = {
	100: 'Continue'
	101: 'Switching Protocols'
	200: 'OK'
	201: 'Created'
	202: 'Accepted'
	203: 'Non-Authoritative Information'
	204: 'No Content'
	205: 'Reset Content'
	206: 'Partial Content'
	300: 'Multiple Choices'
	301: 'Moved Permanently'
	302: 'Found'
	303: 'See Other'
	304: 'Not Modified'
	307: 'Temporary Redirect'
	308: 'Permanent Redirect'
	400: 'Bad Request'
	401: 'Unauthorized'
	402: 'Payment Required'
	403: 'Forbidden'
	404: 'Not Found'
	405: 'Method Not Allowed'
	406: 'Not Acceptable'
	408: 'Request Timeout'
	409: 'Conflict'
	410: 'Gone'
	411: 'Length Required'
	412: 'Precondition Failed'
	413: 'Request Entity Too Large'
	414: 'Request URI Too Long'
	415: 'Unsupported Media Type'
	416: 'Requested Range Not Satisfiable'
	417: 'Expectation Failed'
	418: "I'm a teapot"
	422: 'Unprocessable Entity'
	425: 'Too Early'
	426: 'Upgrade Required'
	428: 'Precondition Required'
	429: 'Too Many Requests'
	431: 'Request Header Fields Too Large'
	451: 'Unavailable For Legal Reasons'
	500: 'Internal Server Error'
	501: 'Not Implemented'
	502: 'Bad Gateway'
	503: 'Service Unavailable'
	504: 'Gateway Timeout'
	505: 'HTTP Version Not Supported'
}

pub fn status_text(code int) string {
	return status_texts[code] or { '' }
}

// ---- Request ----

@[heap]
pub struct Request {
pub mut:
	method         string
	url            &go_net_url.URL = unsafe { nil }
	proto          string = 'HTTP/1.1'
	proto_major    int    = 1
	proto_minor    int    = 1
	header         Header = Header(map[string][]string{})
	body           go_io.ReadCloser = go_io.ReadCloser(no_body())
	content_length i64
	host           string
	remote_addr    string
	request_uri    string
	close          bool
	form           go_net_url.Values
	ctx            go_context.Context = go_context.background()
	path_values    map[string]string
	pattern        string
	get_body       fn () !go_io.ReadCloser = unsafe { nil }
	tls            &TLSConnState = unsafe { nil } // go2v serves plain HTTP only
}

// TLSConnState stands in for tls.ConnectionState (never set).
pub struct TLSConnState {
pub:
	version            u16
	handshake_complete bool
	server_name        string
}

// NoBody is http.NoBody: one shared empty body, so `body == http.NoBody`
// holds (an interface value: compared by pointer) and boxing it into an
// any needs no interface-to-interface cast
pub struct NoBody {
	_ u8
}

pub fn (mut n NoBody) read(mut p []u8) !int {
	return go_io.eof
}

pub fn (mut n NoBody) close() ! {}

__global g_http_no_body = &NoBody{}

pub fn no_body() &NoBody {
	return g_http_no_body
}

fn body_of(body go_io.Reader) (go_io.ReadCloser, i64) {
	if go2v.ikey(body) == unsafe { nil } {
		return go_io.ReadCloser(no_body()), 0
	}
	data := go_io.read_all(body) or { []u8{} }
	return go_io.nop_closer(go_io.Reader(go2v.new_str_reader(data.bytestr()))), i64(data.len)
}

pub fn new_request(method string, url string, body go_io.Reader) !&Request {
	return new_request_with_context(go_context.background(), method, url, body)
}

pub fn new_request_with_context(ctx go_context.Context, method string, url string, body go_io.Reader) !&Request {
	m := if method == '' { 'GET' } else { method }
	u := go_net_url.parse(url)!
	b, n := body_of(body)
	return &Request{
		method:         m
		url:            u
		body:           b
		content_length: n
		host:           u.host
		ctx:            ctx
	}
}

pub fn (r &Request) context() go_context.Context {
	return r.ctx
}

pub fn (r &Request) with_context(ctx go_context.Context) &Request {
	mut r2 := &Request{
		...*r
	}
	r2.ctx = ctx
	return r2
}

pub fn (r &Request) clone(ctx go_context.Context) &Request {
	mut r2 := r.with_context(ctx)
	r2.header = header_clone(r.header)
	return r2
}

pub fn (r &Request) path_value(name string) string {
	return r.path_values[name] or { '' }
}

pub fn (r &Request) set_path_value(name string, value string) {
	unsafe {
		mut p := r
		p.path_values[name] = value
	}
}

pub fn (r &Request) user_agent() string {
	return r.header.get('User-Agent')
}

pub fn (r &Request) referer() string {
	return r.header.get('Referer')
}

// parse_form is Request.ParseForm: the URL query plus an urlencoded body.
pub fn (r &Request) parse_form() ! {
	if r.form.len > 0 {
		return
	}
	mut f := map[string][]string{}
	if r.url != unsafe { nil } {
		q := go_net_url.parse_query(r.url.raw_query) or { go_net_url.Values(map[string][]string{}) }
		for k, v in q {
			f[k] = v.clone()
		}
	}
	if r.method in ['POST', 'PUT', 'PATCH']
		&& r.header.get('Content-Type').starts_with('application/x-www-form-urlencoded') {
		data := go_io.read_all(r.body)!
		q := go_net_url.parse_query(data.bytestr())!
		for k, v in q {
			mut cur := f[k] or { []string{} }
			cur << v
			f[k] = cur
		}
	}
	unsafe {
		mut p := r
		p.form = go_net_url.Values(f)
	}
}

// cookie is Request.Cookie.
pub fn (r &Request) cookie(name string) !&Cookie {
	cs := r.cookies()
	for i in 0 .. cs.len {
		if cs[i].name == name {
			return cs[i]
		}
	}
	return err_no_cookie
}

pub fn (r &Request) form_value(key string) string {
	if v := r.form[key] {
		if v.len > 0 {
			return v[0]
		}
	}
	q := r.url.query()
	if v := q[key] {
		if v.len > 0 {
			return v[0]
		}
	}
	return ''
}

pub fn (r &Request) basic_auth() (string, string, bool) {
	auth := r.header.get('Authorization')
	if !auth.to_lower().starts_with('basic ') {
		return '', '', false
	}
	import_b64 := go2v_b64_decode(auth[6..]) or { return '', '', false }
	i := import_b64.index(':') or { return '', '', false }
	return import_b64[..i], import_b64[i + 1..], true
}

pub fn (r &Request) set_basic_auth(user string, pass string) {
	r.header.set('Authorization', 'Basic ' + go2v_b64_encode(user + ':' + pass))
}

// ---- Response ----

@[heap]
pub struct Response {
pub mut:
	status         string
	status_code    int
	proto          string = 'HTTP/1.1'
	proto_major    int    = 1
	proto_minor    int    = 1
	header         Header = Header(map[string][]string{})
	body           go_io.ReadCloser = go_io.ReadCloser(no_body())
	content_length i64
	request        &Request = unsafe { nil }
}

// ---- handlers ----

pub interface ResponseWriter {
	go_io.Writer
mut:
	header() &Header
	write_header(code int)
}

pub interface Flusher {
mut:
	flush()
}

pub interface Handler {
mut:
	serve_http(mut w ResponseWriter, r &Request)
}

pub type HandlerFunc = fn (ResponseWriter, &Request)

// HandlerFuncIBox lets a HandlerFunc be a Handler (V fn types cannot
// implement interfaces).
pub struct HandlerFuncIBox {
pub:
	v HandlerFunc = unsafe { nil }
}

pub fn (b HandlerFuncIBox) serve_http(mut w ResponseWriter, r &Request) {
	ww := w // (a mut interface param is a reference in C)
	b.v(ww, r)
}

pub fn (f HandlerFunc) serve_http(mut w ResponseWriter, r &Request) {
	ww := w
	f(ww, r)
}

pub fn handler_func(f HandlerFunc) Handler {
	return Handler(HandlerFuncIBox{
		v: f
	})
}

pub fn error_(w_ ResponseWriter, msg string, code int) {
	mut w := w_
	mut h := w.header()
	h.del('Content-Length')
	h.set('Content-Type', 'text/plain; charset=utf-8')
	h.set('X-Content-Type-Options', 'nosniff')
	w.write_header(code)
	w.write((msg + '\n').bytes()) or {}
}

pub fn not_found(w ResponseWriter, r &Request) {
	error_(w, '404 page not found', 404)
}

pub fn not_found_handler() Handler {
	return handler_func(not_found)
}

pub fn redirect(w_ ResponseWriter, r &Request, url string, code int) {
	mut w := w_
	mut h := w.header()
	h.set('Location', url)
	if r.method == 'GET' || r.method == 'HEAD' {
		h.set('Content-Type', 'text/html; charset=utf-8')
	}
	w.write_header(code)
	if r.method == 'GET' {
		w.write('<a href="${url}">${status_text(code)}</a>.\n\n'.bytes()) or {}
	}
}

pub fn detect_content_type(data []u8) string {
	s := data[..if data.len > 512 { 512 } else { data.len }].bytestr()
	t := s.trim_left(' \t\r\n').to_lower()
	if t.starts_with('<!doctype html') || t.starts_with('<html') || t.starts_with('<head')
		|| t.starts_with('<body') || t.starts_with('<p') || t.starts_with('<div') {
		return 'text/html; charset=utf-8'
	}
	if t.starts_with('<?xml') {
		return 'text/xml; charset=utf-8'
	}
	if s.starts_with('%PDF-') {
		return 'application/pdf'
	}
	if data.len >= 8 && data[0] == 0x89 && s[1..4] == 'PNG' {
		return 'image/png'
	}
	if data.len >= 3 && data[0] == 0xff && data[1] == 0xd8 && data[2] == 0xff {
		return 'image/jpeg'
	}
	if s.starts_with('GIF87a') || s.starts_with('GIF89a') {
		return 'image/gif'
	}
	if s.starts_with('RIFF') && data.len >= 12 && s[8..12] == 'WEBP' {
		return 'image/webp'
	}
	if data.len >= 4 && data[0] == 0x50 && data[1] == 0x4b && data[2] == 3 && data[3] == 4 {
		return 'application/zip'
	}
	if data.len >= 2 && data[0] == 0x1f && data[1] == 0x8b {
		return 'application/x-gzip'
	}
	if s.starts_with('OggS') {
		return 'application/ogg'
	}
	if s.starts_with('ID3') {
		return 'audio/mpeg'
	}
	for c in data {
		if (c < 0x20 && c != `\t` && c != `\n` && c != `\r` && c != 0x0c && c != 0x1b) {
			return 'application/octet-stream'
		}
	}
	return 'text/plain; charset=utf-8'
}

// ---- ServeMux ----

struct MuxEntry {
	method   string
	host     string
	segs     []string // literal segments, `{name}` or `{name...}`
	subtree  bool     // trailing slash (or {name...})
	pattern  string
	handler  Handler
}

@[heap]
pub struct ServeMux {
mut:
	entries []MuxEntry
}

pub fn new_serve_mux() &ServeMux {
	return &ServeMux{}
}

__global default_serve_mux = new_serve_mux()

pub fn go2v_g_default_serve_mux() &ServeMux {
	return default_serve_mux
}

fn parse_pattern(p string) MuxEntry {
	mut rest := p.trim_space()
	mut method := ''
	if i := rest.index(' ') {
		method = rest[..i]
		rest = rest[i + 1..].trim_space()
	}
	mut host := ''
	if !rest.starts_with('/') {
		if i := rest.index('/') {
			host = rest[..i]
			rest = rest[i..]
		}
	}
	mut subtree := rest.ends_with('/')
	mut segs := rest.trim_left('/').split('/')
	if subtree {
		segs = segs[..segs.len - 1].clone()
	}
	if segs.len > 0 && segs.last().ends_with('...}') {
		subtree = true
	}
	if segs.len == 1 && segs[0] == '' {
		segs = []
	}
	if rest == '/' {
		subtree = true
		segs = []
	}
	return MuxEntry{
		method:  method
		host:    host
		segs:    segs
		subtree: subtree
		pattern: p
	}
}

pub fn (mut m ServeMux) handle(pattern string, handler Handler) {
	mut e := parse_pattern(pattern)
	e = MuxEntry{
		...e
		handler: handler
	}
	m.entries << e
}

pub fn (mut m ServeMux) handle_func(pattern string, f fn (ResponseWriter, &Request)) {
	m.handle(pattern, handler_func(f))
}

// match_entry returns the wildcard bindings and a specificity score.
fn (e MuxEntry) match_path(path string) ?(map[string]string, int) {
	parts := if path == '/' || path == '' { []string{} } else { path.trim_left('/').split('/') }
	mut vals := map[string]string{}
	mut score := 0
	for i, s in e.segs {
		if s.starts_with('{') && s.ends_with('...}') {
			vals[s[1..s.len - 4]] = parts[i..].join('/')
			return vals, score
		}
		if i >= parts.len {
			return none
		}
		if s.starts_with('{') && s.ends_with('}') {
			if parts[i] == '' {
				return none
			}
			vals[s[1..s.len - 1]] = go_net_url.path_unescape(parts[i]) or { parts[i] }
			score += 1
			continue
		}
		if s != parts[i] {
			return none
		}
		score += 3
	}
	if parts.len > e.segs.len {
		if !e.subtree {
			return none
		}
	} else if e.subtree && parts.len == e.segs.len && !path.ends_with('/') && e.segs.len > 0 {
		// /a/ registered and /a requested: Go redirects; treat as match
		score -= 1
	}
	if !e.subtree {
		score += 2
	}
	return vals, score
}

fn (mut m ServeMux) find(r &Request) (?MuxEntry, map[string]string, []string) {
	path := r.url.path
	mut best := ?MuxEntry(none)
	mut best_vals := map[string]string{}
	mut best_score := -1
	mut allowed := []string{}
	for e in m.entries {
		if e.host != '' && e.host != r.host {
			continue
		}
		vals, score := e.match_path(path) or { continue }
		if e.method != '' && e.method != r.method && !(e.method == 'GET' && r.method == 'HEAD') {
			if e.method !in allowed {
				allowed << e.method
			}
			continue
		}
		mut sc := score * 2
		if e.method != '' {
			sc += 1
		}
		if sc > best_score {
			best = e
			best_vals = vals.clone()
			best_score = sc
		}
	}
	return best, best_vals, allowed
}

pub fn (mut m ServeMux) serve_http(mut w ResponseWriter, r &Request) {
	be, vals, allowed := m.find(r)
	if e := be {
		mut rr := unsafe { r }
		for k, v in vals {
			rr.path_values[k] = v
		}
		rr.pattern = e.pattern
		mut h := e.handler
		h.serve_http(mut w, rr)
		return
	}
	if allowed.len > 0 {
		mut al := allowed.clone()
		if 'GET' in al && 'HEAD' !in al {
			al << 'HEAD'
		}
		al.sort()
		w.header().set('Allow', al.join(', '))
		error_(w, 'Method Not Allowed', 405)
		return
	}
	not_found(w, r)
}

pub fn handle(pattern string, handler Handler) {
	default_serve_mux.handle(pattern, handler)
}

pub fn handle_func(pattern string, f fn (ResponseWriter, &Request)) {
	default_serve_mux.handle_func(pattern, f)
}

// ---- server ----

@[heap]
struct RespWriter {
mut:
	conn        go_net.Conn
	hdr         Header = Header(map[string][]string{})
	status      int
	wrote_hdr   bool
	buf         strings.Builder = strings.new_builder(256)
	chunked     bool
	head        bool
	failed      bool
	hijacked    bool
}

// hijack hands the connection to the handler (websocket upgrades); the
// server then neither writes a response nor closes it.
fn (mut w RespWriter) hijack() !(go_net.Conn, &go_bufio.ReadWriter) {
	if w.hijacked {
		return error('http: connection has already been hijacked')
	}
	w.hijacked = true
	br := go_bufio.new_reader(go_io.Reader(w.conn))
	bw := go_bufio.new_writer(go_io.Writer(w.conn))
	return w.conn, go_bufio.new_read_writer(br, bw)
}

// shim_as_hijacker / shim_as_flusher: the interface conversions of
// translated code (w.(http.Hijacker)) consult these for the shim server's
// own writer (0/1-element results).
pub fn shim_as_hijacker(w ResponseWriter) []Hijacker {
	if w is RespWriter {
		return [Hijacker(w)]
	}
	return []
}

pub fn shim_as_flusher(w ResponseWriter) []Flusher {
	if w is RespWriter {
		return [Flusher(w)]
	}
	return []
}

fn (mut w RespWriter) header() &Header {
	return &w.hdr
}

fn (mut w RespWriter) write_header(code int) {
	if w.status != 0 {
		return
	}
	w.status = code
}

fn (mut w RespWriter) write(p []u8) !int {
	if w.status == 0 {
		w.status = 200
	}
	if w.chunked {
		if p.len > 0 && !w.head {
			w.send('${p.len:x}\r\n'.bytes())
			w.send(p)
			w.send('\r\n'.bytes())
		}
		return p.len
	}
	w.buf.write(p)!
	return p.len
}

fn (mut w RespWriter) send(b []u8) {
	if w.failed {
		return
	}
	w.conn.write(b) or { w.failed = true }
}

fn (mut w RespWriter) head_bytes(body_len int, chunked bool) []u8 {
	if w.status == 0 {
		w.status = 200
	}
	mut sb := strings.new_builder(256)
	sb.write_string('HTTP/1.1 ${w.status} ${status_text(w.status)}\r\n')
	if w.hdr.get('Content-Type') == '' && w.status != 204 && w.status != 304 && body_len > 0 {
		w.hdr.set('Content-Type', detect_content_type(w.buf))
	}
	if chunked {
		w.hdr.set('Transfer-Encoding', 'chunked')
	} else if w.hdr.get('Content-Length') == '' && w.status != 204 && w.status != 304 {
		w.hdr.set('Content-Length', body_len.str())
	}
	if w.hdr.get('Date') == '' {
		w.hdr.set('Date', go_time.now().utc().format(time_format))
	}
	w.hdr.set('Connection', 'close')
	for k in w.hdr.sorted_keys() {
		hv := w.hdr[k]
		for v in hv {
			sb.write_string('${k}: ${v}\r\n')
		}
	}
	sb.write_string('\r\n')
	return sb.str().bytes()
}

fn (mut w RespWriter) flush() {
	if !w.chunked {
		w.chunked = true
		w.send(w.head_bytes(0, true))
		pending := w.buf.str()
		if pending.len > 0 && !w.head {
			w.send('${pending.len:x}\r\n'.bytes())
			w.send(pending.bytes())
			w.send('\r\n'.bytes())
		}
	}
}

fn (mut w RespWriter) finish() {
	if w.chunked {
		w.send('0\r\n\r\n'.bytes())
		return
	}
	body := w.buf.str()
	w.send(w.head_bytes(body.len, false))
	if !w.head {
		w.send(body.bytes())
	}
}

@[heap]
pub struct Server {
pub mut:
	addr                string
	handler             ?Handler
	read_timeout        go_time.Duration_
	read_header_timeout go_time.Duration_
	write_timeout       go_time.Duration_
	idle_timeout        go_time.Duration_
	max_header_bytes    int
mut:
	listeners []go_net.Listener
	closed    bool
}

fn read_line(mut c go_net.Conn, mut pending []u8) !string {
	for {
		i := pending.index(`\n`)
		if i >= 0 {
			mut line := pending[..i].bytestr()
			pending = pending[i + 1..].clone()
			if line.ends_with('\r') {
				line = line[..line.len - 1]
			}
			return line
		}
		mut buf := []u8{len: 4096}
		n := c.read(mut buf)!
		pending << buf[..n]
		if pending.len > default_max_header_bytes {
			return error('header too large')
		}
	}
	return ''
}

fn read_n(mut c go_net.Conn, mut pending []u8, n i64) ![]u8 {
	for i64(pending.len) < n {
		mut buf := []u8{len: 16384}
		k := c.read(mut buf)!
		pending << buf[..k]
	}
	out := pending[..int(n)].clone()
	pending = pending[int(n)..].clone()
	return out
}

fn read_request(mut c go_net.Conn) !&Request {
	mut pending := []u8{}
	line := read_line(mut c, mut pending)!
	parts := line.split(' ')
	if parts.len != 3 || !parts[2].starts_with('HTTP/') {
		return error('malformed HTTP request ${go2v_quote(line)}')
	}
	mut req := &Request{
		method:      parts[0]
		request_uri: parts[1]
		proto:       parts[2]
	}
	req.url = go_net_url.parse_request_uri(parts[1])!
	for {
		h := read_line(mut c, mut pending)!
		if h == '' {
			break
		}
		i := h.index(':') or { return error('malformed MIME header line: ${h}') }
		req.header.add(h[..i].trim_space(), h[i + 1..].trim_space())
	}
	req.host = req.header.get('Host')
	req.header.del('Host')
	if req.url.host == '' {
		req.url.host = req.host
	}
	mut body := []u8{}
	if req.header.get('Transfer-Encoding').to_lower() == 'chunked' {
		for {
			sz := read_line(mut c, mut pending)!
			n := go2v.parse_hex(sz.all_before(';').trim_space())
			if n <= 0 {
				for {
					if read_line(mut c, mut pending)! == '' {
						break
					}
				}
				break
			}
			body << read_n(mut c, mut pending, n)!
			read_line(mut c, mut pending)!
		}
		req.content_length = -1
	} else {
		cl := req.header.get('Content-Length')
		if cl != '' {
			n := cl.i64()
			body = read_n(mut c, mut pending, n)!
			req.content_length = n
		}
	}
	req.body = go_io.nop_closer(go_io.Reader(go2v.new_str_reader(body.bytestr())))
	ra := c.remote_addr()
	req.remote_addr = ra.str()
	return req
}

fn (mut s Server) serve_conn(c_ go_net.Conn) {
	mut c := c_
	mut req := read_request(mut c) or {
		c.write('HTTP/1.1 400 Bad Request\r\nContent-Type: text/plain; charset=utf-8\r\nConnection: close\r\n\r\n400 Bad Request'.bytes()) or {}
		c.close() or {}
		return
	}
	mut rw := &RespWriter{
		conn: c
		head: req.method == 'HEAD'
	}
	mut w := ResponseWriter(rw)
	mut h := s.handler or { Handler(default_serve_mux) }
	h.serve_http(mut w, req)
	if rw.hijacked {
		return
	}
	rw.finish()
	c.close() or {}
}

pub fn (mut s Server) serve(l go_net.Listener) ! {
	mut ln := l
	s.listeners << ln
	for {
		c := ln.accept() or {
			if s.closed {
				return err_server_closed
			}
			return err
		}
		go2v.go_spawn(fn [mut s, c] () {
			s.serve_conn(c)
		})
	}
}

pub fn (mut s Server) listen_and_serve() ! {
	if s.closed {
		return err_server_closed
	}
	addr := if s.addr == '' { ':http' } else { s.addr }
	ln := go_net.listen('tcp', addr.replace(':http', ':80'))!
	return s.serve(ln)
}

pub fn (mut s Server) close() ! {
	s.closed = true
	for mut l in s.listeners {
		l.close() or {}
	}
}

pub fn (mut s Server) shutdown(ctx go_context.Context) ! {
	s.close()!
}

pub fn (mut s Server) set_keep_alives_enabled(v bool) {
}

pub fn listen_and_serve(addr string, handler Handler) ! {
	mut s := &Server{
		addr:    addr
		handler: handler
	}
	return s.listen_and_serve()
}

// ---- client ----

pub interface RoundTripper {
mut:
	round_trip(r &Request) !&Response
}

@[heap]
pub struct Transport {
pub mut:
	max_idle_conns          int
	max_idle_conns_per_host int
	max_conns_per_host      int
	idle_conn_timeout       go_time.Duration_
	tls_handshake_timeout   go_time.Duration_
	response_header_timeout go_time.Duration_
	expect_continue_timeout go_time.Duration_
	disable_keep_alives     bool
	disable_compression     bool
	force_attempt_http2     bool
	proxy                   fn (&Request) !&go_net_url.URL = unsafe { nil }
	dial_context            fn (go_context.Context, string, string) !go_net.Conn = unsafe { nil }
	dial_tls                fn (string, string) !go_net.Conn = unsafe { nil }
	dial_tls_context        fn (go_context.Context, string, string) !go_net.Conn = unsafe { nil }
	protocols               &Protocols = unsafe { nil } // go2v speaks HTTP/1.1 only
	tls_client_config       &TLSConfig = unsafe { nil }
}

// TLSConfig holds the tls.Config fields code sets on a Transport (the V
// client does its own TLS; these are recorded, not acted on).
pub struct TLSConfig {
pub mut:
	next_protos          []string
	server_name          string
	insecure_skip_verify bool
}

// Protocols is http.Protocols (recorded, not acted on: go2v is HTTP/1.1).
pub struct Protocols {
mut:
	bits int
}

pub fn (p &Protocols) http1() bool {
	return p.bits & 1 != 0
}

pub fn (mut p Protocols) set_http1(ok bool) {
	p.bits = if ok { p.bits | 1 } else { p.bits & ~1 }
}

pub fn (p &Protocols) http2() bool {
	return p.bits & 2 != 0
}

pub fn (mut p Protocols) set_http2(ok bool) {
	p.bits = if ok { p.bits | 2 } else { p.bits & ~2 }
}

pub fn (p &Protocols) unencrypted_http2() bool {
	return p.bits & 4 != 0
}

pub fn (mut p Protocols) set_unencrypted_http2(ok bool) {
	p.bits = if ok { p.bits | 4 } else { p.bits & ~4 }
}

pub fn (mut t Transport) round_trip(r &Request) !&Response {
	mut proxy := ''
	if !isnil(t.proxy) {
		u := t.proxy(r)!
		if !isnil(u) {
			proxy = u.str()
		}
	}
	if proxy == '' && !isnil(t.dial_context) {
		// V's client dials by itself: run the custom dialer first so its
		// checks (address filtering) still apply, then drop the probe
		mut host := r.url.host
		if !host.contains(':') || host.ends_with(']') {
			host += if r.url.scheme == 'https' { ':443' } else { ':80' }
		}
		mut c := t.dial_context(r.ctx, 'tcp', host)!
		c.close() or {}
	}
	return do_fetch_opts(r, 0, proxy, false)
}

// proxy_url is http.ProxyURL: a Proxy func that always returns u.
pub fn proxy_url(u &go_net_url.URL) fn (&Request) !&go_net_url.URL {
	return fn [u] (r &Request) !&go_net_url.URL {
		return u
	}
}

// proxy_from_environment is http.ProxyFromEnvironment (HTTPS_PROXY /
// HTTP_PROXY, lower-case variants too; NO_PROXY is not consulted).
pub fn proxy_from_environment(r &Request) !&go_net_url.URL {
	https := r.url.scheme == 'https'
	mut v := ''
	keys := if https { ['HTTPS_PROXY', 'https_proxy'] } else { ['HTTP_PROXY', 'http_proxy'] }
	for k in keys {
		v = os.getenv(k)
		if v != '' {
			break
		}
	}
	if v == '' {
		return unsafe { nil }
	}
	return go_net_url.parse(v)
}

pub fn (mut t Transport) close_idle_connections() {
}

pub fn (t &Transport) clone() &Transport {
	return &Transport{
		...*t
	}
}

__global g_default_transport = RoundTripper(&Transport{})

pub fn go2v_g_default_transport() RoundTripper {
	return g_default_transport
}

@[heap]
pub struct Client {
pub mut:
	transport      RoundTripper = RoundTripper(unsafe { nil })
	timeout        go_time.Duration_
	check_redirect fn (&Request, []&Request) ! = unsafe { nil }
	jar            CookieJar   = CookieJar(unsafe { nil }) // carried, not consulted
}

// CookieJar is http.CookieJar (cookies are not managed by this shim). It
// must not be empty: V gives every empty interface cast functions for all
// struct types of the program.
pub interface CookieJar {
	set_cookies(u &go_net_url.URL, cookies []&Cookie)
	cookies(u &go_net_url.URL) []&Cookie
}

// Hijacker is http.Hijacker (the shim server does not hand out
// connections; implementers exist only in translated code).
pub interface Hijacker {
mut:
	hijack() !(go_net.Conn, &go_bufio.ReadWriter)
}

__global default_client = &Client{}

pub fn go2v_g_default_client() &Client {
	return default_client
}

fn method_title(m string) string {
	if m.len == 0 {
		return 'Get'
	}
	return m[..1].to_upper() + m[1..].to_lower()
}

fn do_fetch(r &Request, timeout go_time.Duration_) !&Response {
	return do_fetch_opts(r, timeout, '', true)
}

fn do_fetch_proxy(r &Request, timeout go_time.Duration_, proxy string) !&Response {
	return do_fetch_opts(r, timeout, proxy, true)
}

fn do_fetch_opts(r &Request, timeout go_time.Duration_, proxy string, follow bool) !&Response {
	mut cfg := vhttp.FetchConfig{
		url:            r.url.str()
		method:         vhttp.method_from_str(r.method)
		allow_redirect: follow
		user_agent:     'Go-http-client/1.1'
	}
	if proxy != '' {
		cfg.proxy = vhttp.new_http_proxy(proxy)!
	}
	if timeout > 0 {
		cfg.read_timeout = i64(timeout)
		cfg.write_timeout = i64(timeout)
	}
	for k, vs in r.header {
		for v in vs {
			if k == 'User-Agent' {
				cfg.user_agent = v
				continue
			}
			cfg.header.add_custom(k, v) or {}
		}
	}
	mut rc := r.body
	data := go_io.read_all(rc) or { []u8{} }
	cfg.data = data.bytestr()
	mut ctx := r.ctx
	ctx.err_()!
	resp := vhttp.fetch(cfg)!
	mut h := Header(map[string][]string{})
	for k in resp.header.keys() {
		for v in resp.header.custom_values(k) {
			h.add(k, v)
		}
	}
	return &Response{
		status:         '${resp.status_code} ${status_text(resp.status_code)}'
		status_code:    resp.status_code
		header:         h
		body:           go_io.nop_closer(go_io.Reader(go2v.new_str_reader(resp.body)))
		content_length: i64(resp.body.len)
		request:        r
	}
}

fn (c &Client) send(r &Request) !&Response {
	if go2v.ikey(c.transport) != unsafe { nil } {
		mut t := c.transport
		return t.round_trip(r)
	}
	return do_fetch_opts(r, c.timeout, '', false)
}

// do follows Go's redirect policy: the transport performs single
// exchanges, check_redirect (or the 10-hop default) vets each hop.
pub fn (c &Client) do(r &Request) !&Response {
	mut req := unsafe { r }
	mut via := []&Request{}
	for {
		resp := c.send(req) or {
			return error('${method_title(req.method)} "${req.url.str()}": ${err.msg()}')
		}
		if resp.status_code !in [301, 302, 303, 307, 308] {
			return resp
		}
		loc := resp.header.get('Location')
		if loc == '' {
			return resp
		}
		u := req.url.parse(loc) or { return resp }
		mut method := req.method
		mut body := go_io.Reader(go2v.new_str_reader(''))
		if resp.status_code in [301, 302, 303] {
			if method != 'GET' && method != 'HEAD' {
				method = 'GET'
			}
		} else if !isnil(req.get_body) {
			body = req.get_body()!
		}
		mut nreq := new_request_with_context(req.ctx, method, u.str(), body)!
		for k, vs in req.header {
			if k.to_lower() in ['authorization', 'cookie'] && u.host != req.url.host {
				continue
			}
			nreq.header[k] = vs.clone()
		}
		via << req
		if !isnil(c.check_redirect) {
			c.check_redirect(nreq, via) or {
				if err.msg() == err_use_last_response.msg() {
					return resp
				}
				return error('${method_title(req.method)} "${u.str()}": ${err.msg()}')
			}
		} else if via.len >= 10 {
			return error('${method_title(req.method)} "${u.str()}": stopped after 10 redirects')
		}
		req = nreq
	}
	return error('unreachable')
}

pub fn (c &Client) get(url string) !&Response {
	req := new_request('GET', url, go_io.Reader(unsafe { nil }))!
	return c.do(req)
}

pub fn (c &Client) head(url string) !&Response {
	req := new_request('HEAD', url, go_io.Reader(unsafe { nil }))!
	return c.do(req)
}

pub fn (c &Client) post(url string, content_type string, body go_io.Reader) !&Response {
	req := new_request('POST', url, body)!
	req.header.set('Content-Type', content_type)
	return c.do(req)
}

pub fn (c &Client) post_form(url string, data go_net_url.Values) !&Response {
	return c.post(url, 'application/x-www-form-urlencoded', go_io.Reader(go2v.new_str_reader(data.encode())))
}

pub fn (c &Client) close_idle_connections() {
}

pub fn get(url string) !&Response {
	return default_client.get(url)
}

pub fn head(url string) !&Response {
	return default_client.head(url)
}

pub fn post(url string, content_type string, body go_io.Reader) !&Response {
	return default_client.post(url, content_type, body)
}

pub fn post_form(url string, data go_net_url.Values) !&Response {
	return default_client.post_form(url, data)
}

// MaxBytesError is returned by a MaxBytesReader past its limit.
pub struct MaxBytesError {
pub mut:
	limit i64
}

pub fn (e &MaxBytesError) msg() string {
	return 'http: request body too large'
}

pub fn (e &MaxBytesError) code() int {
	return 0
}

struct MaxBytesReader {
mut:
	r   go_io.ReadCloser
	i   i64 // bytes remaining
	n   i64 // the limit
	err IError = none
}

pub fn (mut l MaxBytesReader) read(mut p []u8) !int {
	if l.err !is none {
		return l.err
	}
	if p.len == 0 {
		return 0
	}
	// read one extra byte to tell EOF at the limit from overflow
	mut lim := i64(p.len)
	if lim > l.i + 1 {
		lim = l.i + 1
	}
	mut q := unsafe { p[..int(lim)] }
	n := l.r.read(mut q) or {
		l.err = err
		return err
	}
	if i64(n) <= l.i {
		l.i -= i64(n)
		return n
	}
	got := int(l.i)
	l.i = 0
	l.err = &MaxBytesError{
		limit: l.n
	}
	return go2v.partial([go2v.pany(got)], l.err)
}

pub fn (mut l MaxBytesReader) close() ! {
	l.r.close()!
}

pub fn max_bytes_reader(w ResponseWriter, r go_io.ReadCloser, n i64) go_io.ReadCloser {
	mut nn := n
	if nn < 0 {
		nn = 0
	}
	return &MaxBytesReader{
		r: r
		i: nn
		n: nn
	}
}

// ---- small helpers ----

fn go2v_quote(s string) string {
	return '"' + s.replace('\\', '\\\\').replace('"', '\\"') + '"'
}

const b64 = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/'

fn go2v_b64_encode(s string) string {
	mut out := strings.new_builder(s.len * 4 / 3 + 4)
	b := s.bytes()
	mut i := 0
	for i + 2 < b.len {
		n := (u32(b[i]) << 16) | (u32(b[i + 1]) << 8) | u32(b[i + 2])
		out.write_u8(b64[(n >> 18) & 63])
		out.write_u8(b64[(n >> 12) & 63])
		out.write_u8(b64[(n >> 6) & 63])
		out.write_u8(b64[n & 63])
		i += 3
	}
	rem := b.len - i
	if rem == 1 {
		n := u32(b[i]) << 16
		out.write_u8(b64[(n >> 18) & 63])
		out.write_u8(b64[(n >> 12) & 63])
		out.write_string('==')
	} else if rem == 2 {
		n := (u32(b[i]) << 16) | (u32(b[i + 1]) << 8)
		out.write_u8(b64[(n >> 18) & 63])
		out.write_u8(b64[(n >> 12) & 63])
		out.write_u8(b64[(n >> 6) & 63])
		out.write_u8(`=`)
	}
	return out.str()
}

fn go2v_b64_decode(s string) !string {
	mut out := []u8{}
	mut acc := u32(0)
	mut bits := 0
	for c in s {
		if c == `=` {
			break
		}
		v := b64.index_u8(c)
		if v < 0 {
			return error('illegal base64 data')
		}
		acc = (acc << 6) | u32(v)
		bits += 6
		if bits >= 8 {
			bits -= 8
			out << u8(acc >> u32(bits))
		}
	}
	return out.bytestr()
}

// parse_time is http.ParseTime: TimeFormat, RFC 850 or ANSI C dates.
pub fn parse_time(text string) !go_time.Time_ {
	for layout in [time_format, 'Monday, 02-Jan-06 15:04:05 MST', 'Mon Jan _2 15:04:05 2006'] {
		if t := go_time.parse(layout, text) {
			return t
		}
	}
	return go_time.parse(time_format, text)
}

pub type SameSite = int

// Cookie is http.Cookie (data only: the shim client does not manage
// cookies).
pub struct Cookie {
pub mut:
	name        string
	value       string
	quoted      bool
	path        string
	domain      string
	expires     go_time.Time_
	raw_expires string
	max_age     int
	secure      bool
	http_only   bool
	same_site   SameSite
	partitioned bool
	raw         string
	unparsed    []string
}

// str is Cookie.String: the Set-Cookie serialization (or the Cookie
// header form when only name and value are set).
pub fn (c &Cookie) str() string {
	mut b := c.name + '=' + c.value
	if c.path.len > 0 {
		b += '; Path=' + c.path
	}
	if c.domain.len > 0 {
		b += '; Domain=' + c.domain.trim_left('.')
	}
	if !c.expires.is_zero() {
		b += '; Expires=' + c.expires.utc().format('Mon, 02 Jan 2006 15:04:05 GMT')
	}
	if c.max_age > 0 {
		b += '; Max-Age=' + c.max_age.str()
	} else if c.max_age < 0 {
		b += '; Max-Age=0'
	}
	if c.http_only {
		b += '; HttpOnly'
	}
	if c.secure {
		b += '; Secure'
	}
	match c.same_site {
		2 { b += '; SameSite=Lax' }
		3 { b += '; SameSite=Strict' }
		4 { b += '; SameSite=None' }
		else {}
	}
	if c.partitioned {
		b += '; Partitioned'
	}
	return b
}

// set_cookie is http.SetCookie.
pub fn set_cookie(w ResponseWriter, c &Cookie) {
	mut ww := w
	ww.header().add('Set-Cookie', c.str())
}

fn cookie_line(cs []&Cookie) string {
	mut parts := []string{}
	for c in cs {
		parts << c.name + '=' + c.value
	}
	return parts.join('; ')
}

fn parse_cookie_pairs(line string) []&Cookie {
	mut out := []&Cookie{}
	for part in line.split(';') {
		kv := part.trim_space()
		if kv == '' {
			continue
		}
		i := kv.index('=') or { continue }
		out << &Cookie{
			name:  kv[..i]
			value: kv[i + 1..].trim('"')
		}
	}
	return out
}

// add_cookie is Request.AddCookie.
pub fn (r &Request) add_cookie(c &Cookie) {
	s := c.name + '=' + c.value
	old := r.header.get('Cookie')
	r.header.set('Cookie', if old == '' { s } else { old + '; ' + s })
}

// cookies is Request.Cookies.
pub fn (r &Request) cookies() []&Cookie {
	mut out := []&Cookie{}
	for line in r.header['Cookie'] or { []string{} } {
		out << parse_cookie_pairs(line)
	}
	return out
}

// cookies is Response.Cookies (name and value of each Set-Cookie).
pub fn (r &Response) cookies() []&Cookie {
	mut out := []&Cookie{}
	for line in r.header['Set-Cookie'] or { []string{} } {
		first := line.all_before(';')
		cs := parse_cookie_pairs(first)
		if cs.len > 0 {
			out << cs[0]
		}
	}
	return out
}

// write is Request.Write: an HTTP/1.1 request on w.
pub fn (r &Request) write(w go_io.Writer) ! {
	mut ww := w
	m := if r.method == '' { 'GET' } else { r.method }
	mut uri := r.request_uri
	if uri == '' && !isnil(r.url) {
		uri = r.url.request_uri()
	}
	host := if r.host != '' { r.host } else if !isnil(r.url) { r.url.host } else { '' }
	mut sb := strings.new_builder(256)
	sb.write_string('${m} ${uri} HTTP/1.1\r\nHost: ${host}\r\n')
	if 'User-Agent' !in r.header {
		sb.write_string('User-Agent: Go-http-client/1.1\r\n')
	}
	mut body := []u8{}
	if r.content_length > 0 && go2v.ikey(r.body) != unsafe { nil } {
		body = go_io.read_all(r.body)!
	}
	mut keys := r.header.keys()
	keys.sort()
	for k in keys {
		hv := r.header[k]
		for v in hv {
			sb.write_string('${k}: ${v}\r\n')
		}
	}
	if body.len > 0 && 'Content-Length' !in r.header {
		sb.write_string('Content-Length: ${body.len}\r\n')
	}
	sb.write_string('\r\n')
	mut out := sb.str().bytes()
	out << body
	ww.write(out)!
}

fn read_crlf_line(br &go_bufio.Reader) !string {
	mut b := unsafe { br }
	mut line := []u8{}
	for {
		c := b.read_byte()!
		if c == `\n` {
			break
		}
		line << c
	}
	if line.len > 0 && line[line.len - 1] == `\r` {
		line.delete_last()
	}
	return line.bytestr()
}

// read_response is http.ReadResponse: status line, headers and a
// Content-Length body (chunked bodies are not decoded).
pub fn read_response(br &go_bufio.Reader, req &Request) !&Response {
	status := read_crlf_line(br)!
	parts := status.split_nth(' ', 3)
	if parts.len < 2 || !parts[0].starts_with('HTTP/') {
		return error('malformed HTTP response "${status}"')
	}
	code := parts[1].int()
	mut resp := &Response{
		status:      if parts.len > 2 { parts[1] + ' ' + parts[2] } else { parts[1] }
		status_code: code
		proto:       parts[0]
		request:     req
	}
	mut h := Header(map[string][]string{})
	for {
		line := read_crlf_line(br)!
		if line == '' {
			break
		}
		i := line.index(':') or { continue }
		h.add(line[..i].trim_space(), line[i + 1..].trim_space())
	}
	resp.header = h
	n := h.get('Content-Length').i64()
	if n > 0 {
		mut b := unsafe { br }
		mut buf := []u8{len: int(n)}
		mut got := 0
		for got < buf.len {
			mut rest := unsafe { buf[got..] }
			k := b.read(mut rest)!
			if k <= 0 {
				break
			}
			got += k
		}
		resp.content_length = n
		resp.body = go_io.nop_closer(go_io.Reader(go2v.new_str_reader(buf[..got].bytestr())))
	}
	return resp
}

// serve_content is http.ServeContent without ranges or conditional
// requests: the whole content with a sniffed Content-Type.
pub fn serve_content(w ResponseWriter, req &Request, name string, modtime go_time.Time_, content go_io.ReadSeeker) {
	mut ww := w
	data := go_io.read_all(go_io.Reader(content)) or {
		ww.write_header(500)
		return
	}
	mut h := ww.header()
	if h.get('Content-Type') == '' {
		h.set('Content-Type', detect_content_type(data))
	}
	h.set('Content-Length', data.len.str())
	ww.write_header(200)
	if req.method != 'HEAD' {
		ww.write(data) or {}
	}
}
