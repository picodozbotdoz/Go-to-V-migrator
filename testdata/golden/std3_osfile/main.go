package main

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// writeAtomic mirrors picoclaw's fileutil.WriteFileAtomic.
func writeAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("mkdir: %w", err)
	}
	tmp, err := os.OpenFile(filepath.Join(dir, fmt.Sprintf(".tmp-%d", os.Getpid())),
		os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return err
	}
	if err := tmp.Sync(); err != nil {
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	ok = true
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		_ = d.Close()
	}
	return nil
}

func main() {
	dir, err := os.MkdirTemp("", "go2v-osfile")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)

	p := filepath.Join(dir, "sub", "a.txt")
	fmt.Println(writeAtomic(p, []byte("one\ntwo\nthree\n"), 0o600))
	st, _ := os.Stat(p)
	fmt.Println(st.Size())

	f, err := os.Open(p)
	if err != nil {
		panic(err)
	}
	sc := bufio.NewScanner(f)
	n := 0
	for sc.Scan() {
		n++
		fmt.Println(n, sc.Text())
	}
	f.Close()
	fmt.Println(f.Close() != nil)

	g, _ := os.Create(filepath.Join(dir, "b.txt"))
	g.WriteString("hello ")
	fmt.Fprintf(g, "%s %d\n", "world", 42)
	w := bufio.NewWriter(g)
	w.WriteString("buffered\n")
	w.Flush()
	g.Close()
	b, _ := os.ReadFile(filepath.Join(dir, "b.txt"))
	fmt.Printf("%q\n", b)

	h, _ := os.Open(filepath.Join(dir, "b.txt"))
	all, err := io.ReadAll(h)
	fmt.Println(len(all), err)
	h.Close()

	_, err = os.Open(filepath.Join(dir, "missing"))
	fmt.Println(os.IsNotExist(err), strings.ReplaceAll(err.Error(), dir, "DIR"))
	_, err = os.OpenFile(p, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	fmt.Println(os.IsExist(err), strings.ReplaceAll(err.Error(), dir, "DIR"))

	t, _ := os.CreateTemp(dir, "x-*.json")
	fmt.Println(strings.HasPrefix(filepath.Base(t.Name()), "x-"), strings.HasSuffix(t.Name(), ".json"))
	t.Close()

	var out io.Writer = os.Stdout
	fmt.Fprintln(out, "to stdout")
	home, err := os.UserHomeDir()
	fmt.Println(home != "", err)
}
