// Shim for Go's net package: IP addresses, masks, networks, MAC addresses
// and host:port helpers (sockets live in conn.v).
module go_net

import strconv

pub const ipv4len = 4
pub const ipv6len = 16

// IPv4zero / IPv4bcast / IPv6zero etc. (Go package vars).
pub const i_pv4zero = IP([u8(0), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xff, 0xff, 0, 0, 0, 0])
pub const i_pv4bcast = IP([u8(0), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xff, 0xff, 255, 255, 255, 255])
pub const i_pv6zero = IP([]u8{len: 16})
pub const i_pv6unspecified = IP([]u8{len: 16})
pub const i_pv6loopback = IP([u8(0), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 0, 1])

const v4_in_v6_prefix = [u8(0), 0, 0, 0, 0, 0, 0, 0, 0, 0, 0xff, 0xff]

pub type IP = []u8

pub type IPMask = []u8

pub struct IPNet {
pub mut:
	ip   IP
	mask IPMask
}

pub type HardwareAddr = []u8

pub fn i_pv4(a u8, b u8, c u8, d u8) IP {
	mut p := []u8{len: 16}
	for i, x in v4_in_v6_prefix {
		p[i] = x
	}
	p[12] = a
	p[13] = b
	p[14] = c
	p[15] = d
	return IP(p)
}

pub fn i_pv4_mask(a u8, b u8, c u8, d u8) IPMask {
	return IPMask([a, b, c, d])
}

// cidr_mask is CIDRMask: ones leading 1 bits out of bits (32 or 128).
pub fn cidr_mask(ones int, bits int) IPMask {
	if bits != 8 * ipv4len && bits != 8 * ipv6len {
		return IPMask([]u8{})
	}
	if ones < 0 || ones > bits {
		return IPMask([]u8{})
	}
	l := bits / 8
	mut m := []u8{len: l}
	mut n := ones
	for i in 0 .. l {
		if n >= 8 {
			m[i] = 0xff
			n -= 8
			continue
		}
		m[i] = u8(~(0xff >> n))
		n = 0
	}
	return IPMask(m)
}

fn is_zeros(p []u8) bool {
	for b in p {
		if b != 0 {
			return false
		}
	}
	return true
}

pub fn (ip IP) to4() IP {
	if ip.len == ipv4len {
		return ip
	}
	if ip.len == ipv6len && is_zeros(ip[0..10]) && ip[10] == 0xff && ip[11] == 0xff {
		return IP(ip[12..16].clone())
	}
	return IP([]u8{})
}

pub fn (ip IP) to16() IP {
	if ip.len == ipv4len {
		return i_pv4(ip[0], ip[1], ip[2], ip[3])
	}
	if ip.len == ipv6len {
		return ip
	}
	return IP([]u8{})
}

pub fn (ip IP) equal(x IP) bool {
	if ip.len == x.len {
		return []u8(ip) == []u8(x)
	}
	a := ip.to16()
	b := x.to16()
	return a.len == ipv6len && b.len == ipv6len && []u8(a) == []u8(b)
}

pub fn (ip IP) is_unspecified() bool {
	return ip.equal(i_pv4(0, 0, 0, 0)) || (ip.len == ipv6len && is_zeros(ip))
}

pub fn (ip IP) is_loopback() bool {
	ip4 := ip.to4()
	if ip4.len > 0 {
		return ip4[0] == 127
	}
	return ip.len == ipv6len && is_zeros(ip[0..15]) && ip[15] == 1
}

pub fn (ip IP) is_private() bool {
	ip4 := ip.to4()
	if ip4.len > 0 {
		return ip4[0] == 10 || (ip4[0] == 172 && ip4[1] & 0xf0 == 16)
			|| (ip4[0] == 192 && ip4[1] == 168)
	}
	return ip.len == ipv6len && ip[0] & 0xfe == 0xfc
}

pub fn (ip IP) is_link_local_unicast() bool {
	ip4 := ip.to4()
	if ip4.len > 0 {
		return ip4[0] == 169 && ip4[1] == 254
	}
	return ip.len == ipv6len && ip[0] == 0xfe && ip[1] & 0xc0 == 0x80
}

pub fn (ip IP) is_global_unicast() bool {
	if ip.len != ipv4len && ip.len != ipv6len {
		return false
	}
	ip4 := ip.to4()
	if ip4.len > 0 && ip4[0] == 255 && ip4[1] == 255 && ip4[2] == 255 && ip4[3] == 255 {
		return false
	}
	return !ip.is_unspecified() && !ip.is_loopback() && !ip.is_multicast()
		&& !ip.is_link_local_unicast()
}

pub fn (ip IP) is_multicast() bool {
	ip4 := ip.to4()
	if ip4.len > 0 {
		return ip4[0] & 0xf0 == 0xe0
	}
	return ip.len == ipv6len && ip[0] == 0xff
}

pub fn (ip IP) is_link_local_multicast() bool {
	ip4 := ip.to4()
	if ip4.len > 0 {
		return ip4[0] == 224 && ip4[1] == 0 && ip4[2] == 0
	}
	return ip.len == ipv6len && ip[0] == 0xff && ip[1] & 0x0f == 0x02
}

pub fn (ip IP) is_interface_local_multicast() bool {
	return ip.len == ipv6len && ip[0] == 0xff && ip[1] & 0x0f == 0x01
}

pub fn (ip IP) default_mask() IPMask {
	ip4 := ip.to4()
	if ip4.len == 0 {
		return IPMask([]u8{})
	}
	if ip4[0] < 0x80 {
		return i_pv4_mask(0xff, 0, 0, 0)
	}
	if ip4[0] < 0xc0 {
		return i_pv4_mask(0xff, 0xff, 0, 0)
	}
	return i_pv4_mask(0xff, 0xff, 0xff, 0)
}

pub fn (ip IP) mask(mask IPMask) IP {
	mut m := []u8(mask)
	mut p := []u8(ip)
	if m.len == ipv6len && p.len == ipv4len && m[0..12].all(it == 0xff) {
		m = m[12..].clone()
	}
	if m.len == ipv4len && p.len == ipv6len && p[0..12] == v4_in_v6_prefix {
		p = p[12..].clone()
	}
	if m.len != p.len {
		return IP([]u8{})
	}
	mut out := []u8{len: p.len}
	for i in 0 .. p.len {
		out[i] = p[i] & m[i]
	}
	return IP(out)
}

fn hex4(x int) string {
	return '${x:x}'
}

pub fn (ip IP) str() string {
	if ip.len == 0 {
		return '<nil>'
	}
	ip4 := ip.to4()
	if ip4.len == ipv4len {
		return '${ip4[0]}.${ip4[1]}.${ip4[2]}.${ip4[3]}'
	}
	if ip.len != ipv6len {
		mut s := '?'
		for b in ip {
			s += '${b:02x}'
		}
		return s
	}
	// longest run of zero 16-bit groups (at least two) becomes ::
	mut e0 := -1
	mut e1 := -1
	mut i := 0
	for i < ipv6len {
		mut j := i
		for j < ipv6len && ip[j] == 0 && ip[j + 1] == 0 {
			j += 2
		}
		if j > i && j - i > e1 - e0 {
			e0 = i
			e1 = j
		}
		i = j + 2
	}
	if e1 - e0 <= 2 {
		e0 = -1
		e1 = -1
	}
	mut out := ''
	i = 0
	for i < ipv6len {
		if i == e0 {
			out += '::'
			i = e1
			if i >= ipv6len {
				break
			}
		} else if i > 0 {
			out += ':'
		}
		out += hex4((int(ip[i]) << 8) | int(ip[i + 1]))
		i += 2
	}
	return out
}

pub fn (ip IP) marshal_text() ![]u8 {
	if ip.len == 0 {
		return []u8{}
	}
	return ip.str().bytes()
}

pub fn (m IPMask) size() (int, int) {
	mut ones := 0
	mut done := false
	for b in m {
		for k := 7; k >= 0; k-- {
			if b & (u8(1) << k) != 0 {
				if done {
					return 0, 0
				}
				ones++
			} else {
				done = true
			}
		}
	}
	return ones, m.len * 8
}

pub fn (m IPMask) str() string {
	if m.len == 0 {
		return '<nil>'
	}
	mut s := ''
	for b in m {
		s += '${b:02x}'
	}
	return s
}

pub fn (n &IPNet) contains(ip IP) bool {
	mut nn := []u8(n.ip)
	mut x := []u8(ip)
	if x4 := ip_to4_opt(ip) {
		x = x4.clone()
	}
	if n4 := ip_to4_opt(n.ip) {
		nn = n4.clone()
	}
	m := []u8(n.mask)
	if x.len != nn.len || m.len != nn.len {
		return false
	}
	for i in 0 .. nn.len {
		if nn[i] & m[i] != x[i] & m[i] {
			return false
		}
	}
	return true
}

fn ip_to4_opt(ip IP) ?[]u8 {
	t := ip.to4()
	if t.len == 0 {
		return none
	}
	return []u8(t)
}

pub fn (n &IPNet) network() string {
	return 'ip+net'
}

pub fn (n &IPNet) str() string {
	if isnil(n) {
		return '<nil>'
	}
	ones, bits := n.mask.size()
	mut ip := n.ip
	if t := ip_to4_opt(n.ip) {
		if n.mask.len == ipv4len {
			ip = IP(t)
		}
	}
	if bits == 0 {
		return ip.str() + '/' + n.mask.str()
	}
	return '${ip.str()}/${ones}'
}

pub fn (a HardwareAddr) str() string {
	return a.map('${it:02x}').join(':')
}

fn parse_ipv4(s string) ?IP {
	parts := s.split('.')
	if parts.len != 4 {
		return none
	}
	mut b := []u8{len: 4}
	for i, p in parts {
		if p.len == 0 || p.len > 3 || (p.len > 1 && p[0] == `0`) {
			return none
		}
		for c in p {
			if !c.is_digit() {
				return none
			}
		}
		v := p.int()
		if v > 255 {
			return none
		}
		b[i] = u8(v)
	}
	return i_pv4(b[0], b[1], b[2], b[3])
}

fn parse_ipv6(s_ string) ?IP {
	mut s := s_
	if s.contains('%') {
		return none
	}
	mut ip := []u8{len: 16}
	mut ellipsis := -1
	if s.starts_with('::') {
		ellipsis = 0
		s = s[2..]
		if s.len == 0 {
			return IP(ip)
		}
	}
	mut i := 0
	for i < ipv6len {
		// a trailing embedded IPv4 address
		mut j := 0
		for j < s.len && s[j] != `:` {
			j++
		}
		chunk := s[..j]
		if chunk.contains('.') {
			if ellipsis < 0 && i != ipv6len - ipv4len {
				return none
			}
			if i + ipv4len > ipv6len {
				return none
			}
			v4 := parse_ipv4(chunk) or { return none }
			ip[i] = v4[12]
			ip[i + 1] = v4[13]
			ip[i + 2] = v4[14]
			ip[i + 3] = v4[15]
			s = ''
			i += ipv4len
			break
		}
		if chunk.len == 0 || chunk.len > 4 {
			return none
		}
		v := strconv.parse_uint(chunk, 16, 32) or { return none }
		ip[i] = u8(v >> 8)
		ip[i + 1] = u8(v)
		i += 2
		s = s[j..]
		if s.len == 0 {
			break
		}
		s = s[1..] // the ':'
		if s.len > 0 && s[0] == `:` {
			if ellipsis >= 0 {
				return none
			}
			ellipsis = i
			s = s[1..]
			if s.len == 0 {
				break
			}
		} else if s.len == 0 {
			return none
		}
	}
	if s.len != 0 {
		return none
	}
	if i < ipv6len {
		if ellipsis < 0 {
			return none
		}
		n := ipv6len - i
		for k := i - 1; k >= ellipsis; k-- {
			ip[k + n] = ip[k]
		}
		for k := ellipsis + n - 1; k >= ellipsis; k-- {
			ip[k] = 0
		}
	} else if ellipsis >= 0 {
		return none
	}
	return IP(ip)
}

pub fn parse_ip(s string) IP {
	for c in s {
		if c == `.` {
			return parse_ipv4(s) or { IP([]u8{}) }
		}
		if c == `:` {
			return parse_ipv6(s) or { IP([]u8{}) }
		}
	}
	return IP([]u8{})
}

pub struct ParseError {
	Error
pub:
	type_ string
	text  string
}

pub fn (e &ParseError) msg() string {
	return 'invalid ${e.type_}: ${e.text}'
}

pub fn parse_cidr(s string) !(IP, &IPNet) {
	i := s.index('/') or { return IError(&ParseError{
		type_: 'CIDR address'
		text:  s
	}) }
	addr := s[..i]
	mask := s[i + 1..]
	mut ip := parse_ip(addr)
	mut bits := 128
	if ip.len > 0 && !addr.contains(':') {
		bits = 32
	}
	n := strconv.atoi(mask) or { -1 }
	if ip.len == 0 || n < 0 || n > bits || mask.len == 0 || (mask.len > 1 && mask[0] == `0`) {
		return IError(&ParseError{
		type_: 'CIDR address'
		text:  s
	})
	}
	m := cidr_mask(n, bits)
	if bits == 32 {
		ip4 := ip.to4()
		return ip, &IPNet{
			ip:   ip4.mask(m)
			mask: m
		}
	}
	return ip, &IPNet{
		ip:   ip.mask(m)
		mask: m
	}
}

pub fn parse_mac(s string) !HardwareAddr {
	if s.len < 14 {
		return error('address ${s}: invalid MAC address')
	}
	sep := s[2]
	if sep != `:` && sep != `-` {
		return error('address ${s}: invalid MAC address')
	}
	parts := s.split(sep.ascii_str())
	mut out := []u8{}
	for p in parts {
		if p.len != 2 {
			return error('address ${s}: invalid MAC address')
		}
		v := strconv.parse_uint(p, 16, 8) or { return error('address ${s}: invalid MAC address') }
		out << u8(v)
	}
	if out.len != 6 && out.len != 8 && out.len != 20 {
		return error('address ${s}: invalid MAC address')
	}
	return HardwareAddr(out)
}

pub struct AddrError {
	Error
pub:
	err  string
	addr string
}

pub fn (e &AddrError) msg() string {
	if e.addr != '' {
		return 'address ${e.addr}: ${e.err}'
	}
	return e.err
}

pub fn split_host_port(hostport string) !(string, string) {
	missing_port := 'missing port in address'
	too_many := 'too many colons in address'
	i := hostport.last_index(':') or { return IError(&AddrError{ err: missing_port, addr: hostport }) }
	mut host := ''
	mut port := ''
	if hostport.len > 0 && hostport[0] == `[` {
		end := hostport.index(']') or { return IError(&AddrError{ err: "missing ']' in address", addr: hostport }) }
		if end + 1 == hostport.len {
			return IError(&AddrError{ err: missing_port, addr: hostport })
		}
		if end + 1 != i {
			if hostport[end + 1] == `:` {
				return IError(&AddrError{ err: too_many, addr: hostport })
			}
			return IError(&AddrError{ err: missing_port, addr: hostport })
		}
		host = hostport[1..end]
		if host.contains('[') || host.contains(']') {
			return IError(&AddrError{ err: "unexpected '[' in address", addr: hostport })
		}
	} else {
		host = hostport[..i]
		if host.contains(':') {
			return IError(&AddrError{ err: too_many, addr: hostport })
		}
		if host.contains('[') {
			return IError(&AddrError{ err: "unexpected '[' in address", addr: hostport })
		}
		if host.contains(']') {
			return IError(&AddrError{ err: "unexpected ']' in address", addr: hostport })
		}
	}
	port = hostport[i + 1..]
	return host, port
}

pub fn join_host_port(host string, port string) string {
	if host.contains(':') {
		return '[' + host + ']:' + port
	}
	return host + ':' + port
}

// UnixAddr is net.UnixAddr (Unix-domain sockets are not supported by the
// shim's dialers; the type exists for addresses and type switches).
@[heap]
pub struct UnixAddr {
pub mut:
	name string
	net  string
}

pub fn (a &UnixAddr) network() string {
	return a.net
}

pub fn (a &UnixAddr) str() string {
	if isnil(a) {
		return '<nil>'
	}
	return a.name
}

// UnixConn is net.UnixConn. go2v has no unix-socket client yet: DialUnix
// fails, so callers take their error path (godbus falls back).
@[heap]
pub struct UnixConn {
mut:
	fd int = -1
}

fn unix_unsupported(op string) IError {
	return &OpError{
		op:   op
		net:  'unix'
		err_: error('go2v: unix sockets are not supported')
	}
}

pub fn dial_unix(network string, laddr &UnixAddr, raddr &UnixAddr) !&UnixConn {
	return unix_unsupported('dial')
}

pub fn (mut c UnixConn) read(mut b []u8) !int {
	return unix_unsupported('read')
}

pub fn (mut c UnixConn) write(b []u8) !int {
	return unix_unsupported('write')
}

pub fn (mut c UnixConn) close() ! {}

pub fn (mut c UnixConn) read_msg_unix(mut b []u8, mut oob []u8) !(int, int, int, &UnixAddr) {
	return unix_unsupported('read')
}

pub fn (mut c UnixConn) write_msg_unix(b []u8, oob []u8, addr &UnixAddr) !(int, int) {
	return unix_unsupported('write')
}

// DNSError is net.DNSError.
pub struct DNSError {
pub mut:
	unwrap_err   IError = none
	err_         string
	name         string
	server       string
	is_timeout   bool
	is_temporary bool
	is_not_found bool
}

pub fn (e &DNSError) msg() string {
	if isnil(e) {
		return '<nil>'
	}
	mut s := 'lookup ' + e.name
	if e.server != '' {
		s += ' on ' + e.server
	}
	return s + ': ' + e.err_
}

pub fn (e &DNSError) code() int {
	return 0
}

pub fn (e &DNSError) unwrap() IError {
	return e.unwrap_err
}

pub fn (e &DNSError) timeout() bool {
	return e.is_timeout
}

pub fn (e &DNSError) temporary() bool {
	return e.is_timeout || e.is_temporary
}
