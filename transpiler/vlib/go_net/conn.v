module go_net

// TCP sockets for Go's net package, over V's net module.
import net as vnet
import time
import go_time
import go_context
import go_io
import go_syscall

pub interface Addr {
	network() string
	str() string
}

@[heap]
pub struct TCPAddr {
pub mut:
	ip   IP
	port int
	zone string
}

pub fn (a &TCPAddr) network() string {
	return 'tcp'
}

pub fn (a &TCPAddr) str() string {
	if isnil(a) {
		return '<nil>'
	}
	host := if a.ip.len == 0 { '' } else { a.ip.str() }
	return join_host_port(host, a.port.str())
}

pub interface Conn {
	go_io.ReadWriteCloser // embedded whole so a Conn converts to io.ReadWriter / ReadWriteCloser in V
	go_io.ReadWriter
	go_io.ReadCloser
	go_io.WriteCloser
mut:
	local_addr() Addr
	remote_addr() Addr
	set_deadline(t go_time.Time_) !
	set_read_deadline(t go_time.Time_) !
	set_write_deadline(t go_time.Time_) !
}

pub interface Listener {
mut:
	accept() !Conn
	close() !
	addr() Addr
}

@[heap]
pub struct TCPConn {
mut:
	c      &vnet.TcpConn
	closed bool
}

fn to_tcp_addr(a vnet.Addr) &TCPAddr {
	s := a.str()
	host, port := split_host_port(s) or { return &TCPAddr{} }
	return &TCPAddr{
		ip:   parse_ip(host)
		port: port.int()
	}
}

fn net_err(op string, addr string, err IError) IError {
	mut m := err.msg()
	if m.contains('refused') || err.code() == 111 {
		m = 'connect: connection refused'
	}
	return error('${op} tcp ${addr}: ${m}')
}

pub fn (mut c TCPConn) read(mut b []u8) !int {
	if c.closed {
		return error('use of closed network connection')
	}
	if b.len == 0 {
		return 0
	}
	n := c.c.read(mut b) or {
		if err.code() == vnet.err_timed_out_code {
			return error('i/o timeout')
		}
		return error('EOF')
	}
	if n <= 0 {
		return error('EOF')
	}
	return n
}

pub fn (mut c TCPConn) write(b []u8) !int {
	if c.closed {
		return error('use of closed network connection')
	}
	return c.c.write(b)
}

pub fn (mut c TCPConn) close() ! {
	if c.closed {
		return error('use of closed network connection')
	}
	c.closed = true
	c.c.close()!
}

pub fn (mut c TCPConn) local_addr() Addr {
	a := c.c.addr() or { return Addr(&TCPAddr{}) }
	return Addr(to_tcp_addr(a))
}

pub fn (mut c TCPConn) remote_addr() Addr {
	a := c.c.peer_addr() or { return Addr(&TCPAddr{}) }
	return Addr(to_tcp_addr(a))
}

fn timeout_until(t go_time.Time_) time.Duration {
	if t.is_zero() {
		return vnet.infinite_timeout
	}
	d := go_time.until(t)
	if d <= 0 {
		return time.Duration(1)
	}
	return time.Duration(i64(d))
}

pub fn (mut c TCPConn) set_deadline(t go_time.Time_) ! {
	c.c.set_read_timeout(timeout_until(t))
	c.c.set_write_timeout(timeout_until(t))
}

pub fn (mut c TCPConn) set_read_deadline(t go_time.Time_) ! {
	c.c.set_read_timeout(timeout_until(t))
}

pub fn (mut c TCPConn) set_write_deadline(t go_time.Time_) ! {
	c.c.set_write_timeout(timeout_until(t))
}

pub fn (mut c TCPConn) set_no_delay(b bool) ! {
}

pub fn (mut c TCPConn) set_keep_alive(b bool) ! {
}

@[heap]
pub struct TCPListener {
mut:
	l      &vnet.TcpListener
	closed bool
}

pub fn (mut l TCPListener) accept() !Conn {
	if l.closed {
		return error('use of closed network connection')
	}
	mut c := l.l.accept() or {
		if l.closed {
			return error('use of closed network connection')
		}
		return err
	}
	c.set_read_timeout(vnet.infinite_timeout)
	c.set_write_timeout(vnet.infinite_timeout)
	return Conn(&TCPConn{
		c: c
	})
}

pub fn (mut l TCPListener) close() ! {
	if l.closed {
		return error('use of closed network connection')
	}
	l.closed = true
	l.l.close()!
}

pub fn (mut l TCPListener) addr() Addr {
	a := l.l.addr() or { return Addr(&TCPAddr{}) }
	return Addr(to_tcp_addr(a))
}

fn check_tcp(op string, network string, address string) ! {
	if network in ['udp', 'udp4', 'udp6', 'ip', 'ip4', 'ip6', 'unix', 'unixgram', 'unixpacket'] {
		return error('${op} ${network} ${address}: address ${address}: unexpected address type')
	}
	if network !in ['tcp', 'tcp4', 'tcp6'] {
		return error('${op} ${network}: unknown network ${network}')
	}
}

pub fn listen(network string, address string) !Listener {
	check_tcp('listen', network, address)!
	mut addr := address
	if addr.starts_with(':') {
		addr = '0.0.0.0' + addr
	}
	fam := if network == 'tcp6' { vnet.AddrFamily.ip6 } else { vnet.AddrFamily.ip }
	l := vnet.listen_tcp(fam, addr) or { return error('listen ${network} ${address}: ${err.msg()}') }
	return Listener(&TCPListener{
		l: l
	})
}

pub fn dial(network string, address string) !Conn {
	check_tcp('dial', network, address)!
	mut c := vnet.dial_tcp(address) or { return net_err('dial', address, err) }
	c.set_read_timeout(vnet.infinite_timeout)
	c.set_write_timeout(vnet.infinite_timeout)
	return Conn(&TCPConn{
		c: c
	})
}

pub fn dial_timeout(network string, address string, timeout go_time.Duration_) !Conn {
	return dial(network, address)
}

@[heap]
pub struct Dialer {
pub mut:
	timeout    go_time.Duration_
	deadline   go_time.Time_
	keep_alive go_time.Duration_
	dual_stack bool
	resolver   &Resolver = unsafe { nil }
	local_addr Addr      = Addr(unsafe { nil }) // not honoured by the shim dialer
}

pub fn (d &Dialer) dial(network string, address string) !Conn {
	return dial(network, address)
}

pub fn (d &Dialer) dial_context(ctx go_context.Context, network string, address string) !Conn {
	mut cx := ctx
	cx.err_()!
	return dial(network, address)
}

pub struct ListenConfig {
pub mut:
	keep_alive go_time.Duration_
	// control runs after the socket is bound and listening (V's net
	// module binds inside listen_tcp), so options that must precede
	// bind (IPV6_V6ONLY) apply too late; others take effect.
	control ?fn (string, string, go_syscall.RawConn) !
}

struct ListenRawConn {
	fd int
}

fn (mut r ListenRawConn) control(f fn (fd usize)) ! {
	f(usize(r.fd))
}

fn (mut r ListenRawConn) read(f fn (fd usize) bool) ! {
	f(usize(r.fd))
}

fn (mut r ListenRawConn) write(f fn (fd usize) bool) ! {
	f(usize(r.fd))
}

pub fn (lc &ListenConfig) listen(ctx go_context.Context, network string, address string) !Listener {
	l := listen(network, address)!
	if ctl := lc.control {
		if l is TCPListener {
			ctl(network, address, go_syscall.RawConn(&ListenRawConn{
				fd: l.l.sock.handle
			}))!
		}
	}
	return l
}

pub fn lookup_ip(host string) ![]IP {
	if ip := ip_of(host) {
		return [ip]
	}
	addrs := vnet.resolve_addrs(host + ':0', .unspec, .tcp) or {
		return error('lookup ${host}: no such host')
	}
	mut out := []IP{}
	for a in addrs {
		h, _ := split_host_port(a.str()) or { continue }
		ip := parse_ip(h)
		if ip.len > 0 {
			out << ip
		}
	}
	return out
}

fn ip_of(host string) ?IP {
	ip := parse_ip(host)
	if ip.len == 0 {
		return none
	}
	return ip
}

pub fn lookup_host(host string) ![]string {
	ips := lookup_ip(host)!
	return ips.map(it.str())
}

// Error is Go's net.Error.
pub interface Error_ {
	IError
	timeout() bool
	temporary() bool
}

pub struct IPAddr {
pub mut:
	ip   IP
	zone string
}

pub fn (a &IPAddr) network() string {
	return 'ip'
}

pub fn (a &IPAddr) str() string {
	if a.zone != '' {
		return a.ip.str() + '%' + a.zone
	}
	return a.ip.str()
}

// Resolver resolves names through the system resolver (Go's fields are ignored).
@[heap]
pub struct Resolver {
pub mut:
	prefer_go     bool
	strict_errors bool
	// dial is accepted for API compatibility; lookups use the system resolver
	dial fn (ctx go_context.Context, network string, address string) !Conn = unsafe { nil }
}

pub const default_resolver = &Resolver{}

// set_default_resolver is `net.DefaultResolver = r`.
pub fn set_default_resolver(r &Resolver) {
	unsafe {
		*default_resolver = *r
	}
}

pub fn (r &Resolver) lookup_ip_addr(ctx go_context.Context, host string) ![]IPAddr {
	ips := lookup_ip(host)!
	return ips.map(IPAddr{
		ip: it
	})
}

pub fn (r &Resolver) lookup_ip(ctx go_context.Context, network string, host string) ![]IP {
	ips := lookup_ip(host)!
	return match network {
		'ip4' { ips.filter(it.to4().len > 0) }
		'ip6' { ips.filter(it.to4().len == 0) }
		else { ips }
	}
}

pub fn (r &Resolver) lookup_host(ctx go_context.Context, host string) ![]string {
	return lookup_host(host)
}

// OpError is net.OpError.
pub struct OpError {
pub mut:
	op     string
	net    string
	source Addr
	addr   Addr
	err_   IError
}

pub fn (e &OpError) msg() string {
	if isnil(e) {
		return '<nil>'
	}
	mut s := e.op
	if e.net != '' {
		s += ' ' + e.net
	}
	if !isnil(e.source) {
		s += ' ' + e.source.str()
	}
	if !isnil(e.addr) {
		if !isnil(e.source) {
			s += '->'
		} else {
			s += ' '
		}
		s += e.addr.str()
	}
	s += ': ' + if isnil(e.err_) { '<nil>' } else { e.err_.msg() }
	return s
}

pub fn (e &OpError) code() int {
	return 0
}

pub fn (e &OpError) unwrap() IError {
	return e.err_
}

pub fn (e &OpError) timeout() bool {
	return false
}

pub fn (e &OpError) temporary() bool {
	return false
}

// read_from is TCPConn.ReadFrom (a plain copy).
pub fn (mut c TCPConn) read_from(mut r go_io.Reader) !i64 {
	return go_io.copy_(go_io.Writer(c), r)
}

// Buffers is net.Buffers.
pub type Buffers = [][]u8

pub fn (mut v Buffers) write_to(mut w go_io.Writer) !i64 {
	mut n := i64(0)
	for b in v {
		n += w.write(b)!
	}
	unsafe {
		*v = Buffers([][]u8{})
	}
	return n
}

pub fn (mut v Buffers) read(mut p []u8) !int {
	mut n := 0
	for v.len > 0 && n < p.len {
		k := copy(mut p[n..], v[0])
		n += k
		if k < v[0].len {
			v[0] = v[0][k..]
		} else {
			unsafe {
				*v = Buffers(v[1..])
			}
		}
	}
	if n == 0 && p.len > 0 {
		return error('EOF')
	}
	return n
}

// SRV is net.SRV.
pub struct SRV {
pub mut:
	target   string
	port     u16
	priority u16
	weight   u16
}

// lookup_srv is net.LookupSRV: the shim has no SRV resolver.
pub fn lookup_srv(service string, proto string, name string) !(string, []&SRV) {
	return error('lookup ${name}: SRV lookup not supported')
}

// UDPAddr is net.UDPAddr.
pub struct UDPAddr {
pub mut:
	ip   IP
	port int
	zone string
}

pub fn (a &UDPAddr) network() string {
	return 'udp'
}

pub fn (a &UDPAddr) str() string {
	if isnil(a) {
		return '<nil>'
	}
	h := a.ip.str()
	if h.contains(':') {
		return '[${h}]:${a.port}'
	}
	return '${h}:${a.port}'
}

// resolve_udp_addr is net.ResolveUDPAddr (the first address of the host).
pub fn resolve_udp_addr(network string, address string) !&UDPAddr {
	i := address.last_index(':') or { return error('address ${address}: missing port in address') }
	host := address[..i].trim('[]')
	port := address[i + 1..].int()
	mut ip := parse_ip(host)
	if ip.len == 0 {
		ips := lookup_ip(host)!
		if ips.len == 0 {
			return error('lookup ${host}: no such host')
		}
		ip = ips[0]
	}
	return &UDPAddr{
		ip:   ip
		port: port
	}
}

// UDPConn is net.UDPConn over a V UDP socket (connected sockets only).
@[heap]
pub struct UDPConn {
mut:
	c      &vnet.UdpConn = unsafe { nil }
	raddr  &UDPAddr      = unsafe { nil }
	closed bool
}

pub fn dial_udp(network string, laddr &UDPAddr, raddr &UDPAddr) !&UDPConn {
	c := vnet.dial_udp(raddr.str())!
	return &UDPConn{
		c:     c
		raddr: raddr
	}
}

pub fn (mut u UDPConn) read(mut b []u8) !int {
	n, _ := u.c.read(mut b)!
	return n
}

pub fn (mut u UDPConn) read_from_udp(b []u8) !(int, &UDPAddr) {
	mut bb := unsafe { b }
	n, _ := u.c.read(mut bb)!
	return n, u.raddr
}

pub fn (mut u UDPConn) write(b []u8) !int {
	return u.c.write(b)
}

pub fn (mut u UDPConn) close() ! {
	if u.closed {
		return
	}
	u.closed = true
	u.c.close()!
}

pub fn (mut u UDPConn) remote_addr() Addr {
	return Addr(u.raddr)
}

pub fn (mut u UDPConn) set_read_deadline(t go_time.Time_) ! {
}

pub fn (mut u UDPConn) set_write_deadline(t go_time.Time_) ! {
}

pub fn (mut u UDPConn) set_deadline(t go_time.Time_) ! {
}
