// Shim for Go's net/netip: the Addr value type (net/url uses ParseAddr
// since Go 1.24.13 to validate bracketed IPv6 hosts).
module go_net_netip

import go_net

pub struct Addr {
pub:
	ip   []u8 // 4 or 16 bytes; empty is the zero Addr
	zone_ string
}

pub fn parse_addr(s string) !Addr {
	if s.contains(':') {
		mut host := s
		mut zone := ''
		if i := s.index('%') {
			host = s[..i]
			zone = s[i + 1..]
			if zone == '' {
				return error('ParseAddr("${s}"): zone must be a non-empty string')
			}
		}
		ip := go_net.parse_ip(host)
		if ip.len != 16 {
			return error('ParseAddr("${s}"): unable to parse IP')
		}
		return Addr{
			ip:   ip.clone()
			zone_: zone
		}
	}
	if s.contains('%') {
		return error('ParseAddr("${s}"): IPv4 address cannot have a zone')
	}
	ip := go_net.parse_ip(s)
	if ip.len == 0 || !s.contains('.') {
		return error('ParseAddr("${s}"): unable to parse IP')
	}
	return Addr{
		ip: ip.to4().clone()
	}
}

pub fn must_parse_addr(s string) Addr {
	return parse_addr(s) or { panic(err.msg()) }
}

pub fn (a Addr) is_valid() bool {
	return a.ip.len != 0
}

pub fn (a Addr) is4() bool {
	return a.ip.len == 4
}

pub fn (a Addr) is6() bool {
	return a.ip.len == 16
}

pub fn (a Addr) is4_in6() bool {
	return a.ip.len == 16 && go_net.IP(a.ip).to4().len == 4
}

pub fn (a Addr) unmap() Addr {
	if a.is4_in6() {
		return Addr{
			ip: go_net.IP(a.ip).to4().clone()
		}
	}
	return a
}

pub fn (a Addr) zone() string {
	return a.zone_
}

pub fn (a Addr) bit_len() int {
	return a.ip.len * 8
}

pub fn (a Addr) is_loopback() bool {
	return go_net.IP(a.ip).is_loopback()
}

pub fn (a Addr) is_private() bool {
	return go_net.IP(a.ip).is_private()
}

pub fn (a Addr) is_unspecified() bool {
	return go_net.IP(a.ip).is_unspecified()
}

pub fn (a Addr) str() string {
	if a.ip.len == 0 {
		return 'invalid IP'
	}
	mut s := ''
	if a.is4_in6() {
		s = '::ffff:' + go_net.IP(a.ip).to4().str()
	} else {
		s = go_net.IP(a.ip).str()
	}
	if a.zone_ != '' {
		s += '%' + a.zone_
	}
	return s
}

pub fn (a Addr) as_slice() []u8 {
	return a.ip.clone()
}

pub fn (a Addr) as16() [16]u8 {
	mut r := [16]u8{}
	if a.ip.len == 4 {
		r[10] = 0xff
		r[11] = 0xff
		for i in 0 .. 4 {
			r[12 + i] = a.ip[i]
		}
	} else if a.ip.len == 16 {
		for i in 0 .. 16 {
			r[i] = a.ip[i]
		}
	}
	return r
}

pub fn addr_from_slice(s []u8) (Addr, bool) {
	if s.len != 4 && s.len != 16 {
		return Addr{}, false
	}
	return Addr{
		ip: s.clone()
	}, true
}

pub fn (a Addr) is_link_local_unicast() bool {
	if a.ip.len == 4 {
		return a.ip[0] == 169 && a.ip[1] == 254
	}
	return a.ip.len == 16 && a.ip[0] == 0xfe && a.ip[1] & 0xc0 == 0x80
}

pub fn (a Addr) is_multicast() bool {
	if a.ip.len == 4 {
		return a.ip[0] & 0xf0 == 0xe0
	}
	return a.ip.len == 16 && a.ip[0] == 0xff
}

// Prefix is netip.Prefix: an address and a prefix length.
pub struct Prefix {
pub:
	ip_   Addr
	bits_ int = -1
}

pub fn parse_prefix(s string) !Prefix {
	i := s.last_index('/') or { return error('netip.ParsePrefix("${s}"): no \'/\'') }
	ip := parse_addr(s[..i]) or { return error('netip.ParsePrefix("${s}"): ${err.msg()}') }
	if ip.zone_ != '' {
		return error('netip.ParsePrefix("${s}"): IPv6 zones cannot be present in a prefix')
	}
	bs := s[i + 1..]
	if bs.len == 0 || bs.len > 3 || !bs.is_int() || (bs.len > 1 && bs[0] == `0`) {
		return error('netip.ParsePrefix("${s}"): bad bits after slash: "${bs}"')
	}
	bits := bs.int()
	if bits > ip.bit_len() {
		return error('netip.ParsePrefix("${s}"): prefix length out of range')
	}
	return Prefix{
		ip_:   ip
		bits_: bits
	}
}

pub fn must_parse_prefix(s string) Prefix {
	return parse_prefix(s) or { panic(err.msg()) }
}

pub fn (p Prefix) addr() Addr {
	return p.ip_
}

pub fn (p Prefix) bits() int {
	return p.bits_
}

pub fn (p Prefix) is_valid() bool {
	return p.bits_ >= 0 && p.ip_.is_valid() && p.bits_ <= p.ip_.bit_len()
}

// contains reports whether ip is in p (no 4-in-6 matching, like Go).
pub fn (p Prefix) contains(ip Addr) bool {
	if !p.is_valid() || ip.zone_ != '' || ip.ip.len != p.ip_.ip.len {
		return false
	}
	mut n := p.bits_
	for i in 0 .. ip.ip.len {
		if n <= 0 {
			break
		}
		m := if n >= 8 { u8(0xff) } else { u8(0xff) << (8 - n) }
		if ip.ip[i] & m != p.ip_.ip[i] & m {
			return false
		}
		n -= 8
	}
	return true
}

pub fn (p Prefix) str() string {
	if !p.is_valid() {
		return 'invalid Prefix'
	}
	return p.ip_.str() + '/' + p.bits_.str()
}
