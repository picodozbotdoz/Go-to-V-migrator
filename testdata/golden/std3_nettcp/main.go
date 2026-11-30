package main

import (
	"bufio"
	"fmt"
	"net"
	"strings"
	"sync"
	"time"
)

func serve(ln net.Listener, wg *sync.WaitGroup) {
	defer wg.Done()
	for i := 0; i < 2; i++ {
		c, err := ln.Accept()
		if err != nil {
			fmt.Println("accept:", err)
			return
		}
		r := bufio.NewReader(c)
		line, _ := r.ReadString('\n')
		fmt.Fprintf(c, "echo %s", strings.ToUpper(line))
		c.Close()
	}
}

func main() {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	addr := ln.Addr().String()
	host, port, _ := net.SplitHostPort(addr)
	fmt.Println(host, port != "0", ln.Addr().Network())

	var wg sync.WaitGroup
	wg.Add(1)
	go serve(ln, &wg)

	for _, msg := range []string{"hello", "picoclaw"} {
		d := &net.Dialer{Timeout: 2 * time.Second}
		c, err := d.Dial("tcp", addr)
		if err != nil {
			panic(err)
		}
		c.SetDeadline(time.Now().Add(5 * time.Second))
		c.Write([]byte(msg + "\n"))
		buf := make([]byte, 64)
		n, err := c.Read(buf)
		fmt.Printf("%q %v %v\n", buf[:n], err, c.RemoteAddr().String() == addr)
		c.Close()
	}
	wg.Wait()
	ln.Close()
	_, err = ln.Accept()
	fmt.Println(err != nil)
	_, err = net.Listen("udp", ":0")
	fmt.Println(err)
	ips, err := net.LookupIP("127.0.0.1")
	fmt.Println(ips, err)
}
