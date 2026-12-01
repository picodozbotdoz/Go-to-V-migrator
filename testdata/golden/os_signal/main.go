package main

import (
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"
)

func main() {
	c := make(chan os.Signal, 1)
	signal.Notify(c, os.Interrupt, syscall.SIGTERM)
	p, err := os.FindProcess(os.Getpid())
	if err != nil {
		fmt.Println("find:", err)
		return
	}
	for _, s := range []os.Signal{syscall.SIGTERM, os.Interrupt} {
		if err := p.Signal(s); err != nil {
			fmt.Println("signal:", err)
		}
		select {
		case got := <-c:
			fmt.Println("got", got, got == s)
		case <-time.After(2 * time.Second):
			fmt.Println("timeout")
		}
	}
	signal.Stop(c)
	fmt.Println(os.Interrupt, os.Kill)
}
