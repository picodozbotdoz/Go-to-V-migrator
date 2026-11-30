package main

import (
	"fmt"
	"net/netip"
	"net/url"
)

func main() {
	for _, s := range []string{"1.2.3.4", "::1", "fe80::1%eth0", "::ffff:10.0.0.1", "bad", "1.2.3", "2001:db8::68"} {
		a, err := netip.ParseAddr(s)
		if err != nil {
			fmt.Println(s, "error", err != nil)
			continue
		}
		fmt.Println(s, a, a.Is4(), a.Is6(), a.Is4In6(), a.Unmap(), a.Zone(), a.BitLen(), a.IsLoopback(), a.IsValid())
	}
	var z netip.Addr
	fmt.Println(z.IsValid())
	for _, raw := range []string{"http://[::1]:8080/x", "http://example.com/a?b=c"} {
		u, err := url.Parse(raw)
		if err != nil {
			fmt.Println("parse error")
			continue
		}
		fmt.Println(u.Host, u.Hostname(), u.Port(), u.Path)
	}
}
