package main

import (
	"fmt"
	"net"
)

func main() {
	for _, s := range []string{"192.168.1.10", "10.0.0.1", "::1", "2001:db8::68", "fe80::1:2:3:4", "::ffff:1.2.3.4", "2001:db8:0:0:1:0:0:1", "bad", "256.1.1.1", "1:2:3:4:5:6:7:8", "::"} {
		ip := net.ParseIP(s)
		fmt.Println(s, ip, ip == nil, ip.To4() != nil, ip.IsLoopback(), ip.IsPrivate())
	}
	ip, n, err := net.ParseCIDR("172.16.5.4/12")
	fmt.Println(ip, n, err, n.Contains(net.ParseIP("172.31.0.1")), n.Contains(net.ParseIP("172.32.0.1")))
	_, n6, err := net.ParseCIDR("2001:db8::/32")
	fmt.Println(n6, err, n6.Contains(net.ParseIP("2001:db8:1::5")))
	_, _, err = net.ParseCIDR("1.2.3.4/33")
	fmt.Println(err)
	fmt.Println(net.IPv4(8, 8, 4, 4), net.CIDRMask(20, 32), net.IPv4(1, 2, 3, 4).Equal(net.ParseIP("1.2.3.4")))
	ones, bits := net.CIDRMask(20, 32).Size()
	fmt.Println(ones, bits, net.IPv4(10, 1, 2, 3).Mask(net.CIDRMask(8, 32)))
	mac, err := net.ParseMAC("00:1A:2b:3c:4d:5e")
	fmt.Println(mac, err)
	h, p, err := net.SplitHostPort("example.com:443")
	fmt.Println(h, p, err)
	h, p, err = net.SplitHostPort("[::1]:8080")
	fmt.Println(h, p, err)
	_, _, err = net.SplitHostPort("example.com")
	fmt.Println(err)
	_, _, err = net.SplitHostPort("a:b:c")
	fmt.Println(err)
	fmt.Println(net.JoinHostPort("::1", "80"), net.JoinHostPort("localhost", "8080"))
	var nilIP net.IP
	fmt.Println(nilIP.String(), len(nilIP))
}
