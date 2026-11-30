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
