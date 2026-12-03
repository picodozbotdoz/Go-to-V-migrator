package main

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
)

func main() {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		panic(err)
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/raw", func(w http.ResponseWriter, r *http.Request) {
		_, isF := w.(http.Flusher)
		h, ok := w.(http.Hijacker)
		fmt.Println("flusher", isF, "hijacker", ok)
		if !ok {
			http.Error(w, "no hijack", 500)
			return
		}
		conn, brw, err := h.Hijack()
		if err != nil {
			fmt.Println("hijack error", err)
			return
		}
		fmt.Println("buffered", brw.Reader.Buffered())
		brw.WriteString("HTTP/1.1 101 Switching Protocols\r\nUpgrade: echo\r\n\r\n")
		brw.Flush()
		line, _ := brw.ReadString('\n')
		conn.Write([]byte("echo: " + line))
		conn.Close()
	})
	srv := &http.Server{Handler: mux}
	go srv.Serve(ln)

	c, err := net.Dial("tcp", ln.Addr().String())
	if err != nil {
		panic(err)
	}
	fmt.Fprintf(c, "GET /raw HTTP/1.1\r\nHost: x\r\nConnection: Upgrade\r\nUpgrade: echo\r\n\r\n")
	br := bufio.NewReader(c)
	for {
		l, err := br.ReadString('\n')
		if err != nil || l == "\r\n" {
			break
		}
		fmt.Printf("resp %q\n", strings.TrimSpace(l))
	}
	fmt.Fprintf(c, "ping\n")
	rest, _ := io.ReadAll(br)
	fmt.Printf("got %q\n", rest)
	c.Close()
}
