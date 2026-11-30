package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
	"syscall"
)

func main() {
	out, err := exec.Command("echo", "hello", "world").Output()
	fmt.Printf("%q %v\n", string(out), err)

	cmd := exec.Command("sh", "-c", "echo out; echo err 1>&2; exit 3")
	var so, se bytes.Buffer
	cmd.Stdout = &so
	cmd.Stderr = &se
	err = cmd.Run()
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		fmt.Println("exit", ee.ExitCode())
	}
	fmt.Printf("%q %q\n", so.String(), se.String())

	c2 := exec.Command("cat")
	c2.Stdin = strings.NewReader("piped in\n")
	b, err := c2.CombinedOutput()
	fmt.Printf("%q %v\n", string(b), err)

	c3 := exec.Command("sh", "-c", "echo $FOO")
	c3.Env = append(os.Environ(), "FOO=bar")
	c3.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	b, _ = c3.Output()
	fmt.Print(string(b))

	_, err = exec.LookPath("definitely-not-a-cmd-xyz")
	fmt.Println(err != nil)
	fmt.Println(syscall.SIGTERM, syscall.Signal(9))
	var e error = syscall.ECONNREFUSED
	fmt.Println(errors.Is(e, syscall.ECONNREFUSED), e)
}
