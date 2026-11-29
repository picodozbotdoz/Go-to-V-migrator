package main

import (
	"errors"
	"fmt"
	"os"
	"strconv"
)

var ErrNoConf = errors.New("no configuration")

type config struct {
	dir  string
	mods []string
}

func tmpPath() string {
	t := os.Getenv("TMPDIR")
	if t == "" {
		t = "/tmp"
	}
	return t + "/go2v-errs4-tmp.txt"
}

// mirror of transpiler.go Load(): chained result calls with propagate folds
func load(dir string) (*config, error) {
	if dir == "" {
		return nil, ErrNoConf
	}
	n, err := strconv.Atoi(dir) // stand-in for a fallible source probe
	if err != nil {
		return nil, fmt.Errorf("load %q: %v", dir, ErrNoConf)
	}
	return &config{dir: dir, mods: []string{"m" + fmt.Sprint(n)}}, nil
}

// mirror of transpiler.go addShim(): single-LHS if-init fold
func addShimLike(name string) error {
	if err := ensureShim(name); err != nil {
		return fmt.Errorf("shim %s: %v", name, err)
	}
	return nil
}

func ensureShim(name string) error {
	if name == "" {
		return errors.New("empty shim")
	}
	return nil
}

// mirror of load.go hasShim(): err == nil used as a boolean value
func hasFile(path string) bool {
	_, err := os.ReadFile(path)
	return err == nil
}

// mirror of load.go type-checking: err checked ANDed with another condition
func checkMode(path string, mode int) string {
	_, err := os.ReadFile(path)
	if err != nil && mode == 1 {
		return "strict-fail"
	}
	if err != nil {
		return "soft-fail"
	}
	return "ok"
}

// mirror of transpiler.go resolveEmbedPatterns: err ORed with another
// condition in a fold-style early return
func checkEither(path string, min int) string {
	b, err := os.ReadFile(path)
	if err != nil || len(b) < min {
		return "reject"
	}
	return "accept:" + string(b)
}

// mirror of Result.WriteDir(): std write with wrapped error, read back
func writeOut(content string) error {
	p := tmpPath()
	if err := os.WriteFile(p, []byte(content), 0o755); err != nil {
		return fmt.Errorf("write: %v", err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return fmt.Errorf("read: %v", err)
	}
	if string(b) != content {
		return errors.New("mismatch")
	}
	return nil
}

// mirror of cmd/go2v main(): error body exits the program
func mustParse(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		fmt.Println("fatal parse:", s)
		os.Exit(1)
	}
	return n
}

func main() {
	c, err := load("42")
	if err != nil {
		fmt.Println("load failed:", err == nil)
		return
	}
	fmt.Println("loaded", c.dir, c.mods)
	_, err = load("")
	fmt.Println("empty:", err != nil)
	_, err = load("zz")
	fmt.Println("bad:", err != nil)
	fmt.Println("shims:", addShimLike("go2v"), addShimLike("") == nil)
	fmt.Println("has:", hasFile("no-such-errs4-file.txt"))
	fmt.Println("mode:", checkMode("no-such-errs4-file.txt", 1), checkMode("no-such-errs4-file.txt", 2))
	fmt.Println("either:", checkEither("no-such-errs4-file.txt", 1))
	fmt.Println("write:", writeOut("payload") == nil)
	fmt.Println("must:", mustParse("31"))
}
