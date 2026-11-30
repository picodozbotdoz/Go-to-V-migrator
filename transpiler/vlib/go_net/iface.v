module go_net

#include <ifaddrs.h>
#include <net/if.h>
#include <netinet/in.h>

struct C.sockaddr_in {
	sin_family u16
	sin_addr   C.in_addr
}

struct C.in_addr {
	s_addr u32
}

struct C.sockaddr_in6 {
	sin6_family u16
	sin6_addr   C.in6_addr
}

struct C.in6_addr {
	s6_addr [16]u8
}

struct C.sockaddr {
	sa_family u16
}

struct C.ifaddrs {
	ifa_next    &C.ifaddrs
	ifa_name    &char
	ifa_flags   u32
	ifa_addr    &C.sockaddr
	ifa_netmask &C.sockaddr
}

fn C.getifaddrs(&&C.ifaddrs) int
fn C.freeifaddrs(&C.ifaddrs)
fn C.if_nametoindex(&char) u32

// Interface is net.Interface.
pub struct Interface {
pub mut:
	index         int
	mtu           int
	name          string
	hardware_addr HardwareAddr
	flags         u32
}

fn sockaddr_ip(sa &C.sockaddr) ?IP {
	if isnil(sa) {
		return none
	}
	unsafe {
		if sa.sa_family == u16(C.AF_INET) {
			sin := &C.sockaddr_in(sa)
			b := &u8(&sin.sin_addr)
			return IP([b[0], b[1], b[2], b[3]])
		}
		if sa.sa_family == u16(C.AF_INET6) {
			sin6 := &C.sockaddr_in6(sa)
			mut ip := []u8{len: 16}
			for i in 0 .. 16 {
				ip[i] = sin6.sin6_addr.s6_addr[i]
			}
			return IP(ip)
		}
	}
	return none
}

fn if_addrs(name_filter string) ![]Addr {
	mut head := &C.ifaddrs(unsafe { nil })
	if C.getifaddrs(&head) != 0 {
		return error('route ip+net: getifaddrs failed')
	}
	defer {
		C.freeifaddrs(head)
	}
	mut out := []Addr{}
	mut p := head
	for !isnil(p) {
		name := unsafe { cstring_to_vstring(p.ifa_name) }
		if name_filter == '' || name == name_filter {
			if ip := sockaddr_ip(p.ifa_addr) {
				mut mask := IPMask([]u8{len: ip.len})
				if m := sockaddr_ip(p.ifa_netmask) {
					if m.len == ip.len {
						mask = IPMask(m)
					}
				}
				out << Addr(&IPNet{
					ip:   ip
					mask: mask
				})
			}
		}
		p = p.ifa_next
	}
	return out
}

// interface_addrs is net.InterfaceAddrs: every unicast address as *IPNet.
pub fn interface_addrs() ![]Addr {
	return if_addrs('')
}

// interfaces is net.Interfaces (index, name and flags; mtu and hardware
// address are left zero).
pub fn interfaces() ![]Interface {
	mut head := &C.ifaddrs(unsafe { nil })
	if C.getifaddrs(&head) != 0 {
		return error('route ip+net: getifaddrs failed')
	}
	defer {
		C.freeifaddrs(head)
	}
	mut seen := map[string]bool{}
	mut out := []Interface{}
	mut p := head
	for !isnil(p) {
		name := unsafe { cstring_to_vstring(p.ifa_name) }
		if name !in seen {
			seen[name] = true
			out << Interface{
				index: int(C.if_nametoindex(p.ifa_name))
				name:  name
				flags: p.ifa_flags
			}
		}
		p = p.ifa_next
	}
	return out
}

// addrs is Interface.Addrs.
pub fn (ifi &Interface) addrs() ![]Addr {
	return if_addrs(ifi.name)
}
