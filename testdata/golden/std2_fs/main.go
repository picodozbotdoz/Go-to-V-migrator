package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	// os.ReadDir returns []fs.DirEntry sorted by name; the V mapping is a
	// sorted []string of names and DirEntry.Name renders as the string
	// itself. The leaf existence check reads a file (a []byte zero is
	// representable in V) rather than a DirEntry slice.
	dir := filepath.Join(os.TempDir(), "go2v_std2_fs")
	err := os.MkdirAll(dir, 0o755)
	fmt.Println("mkdir:", err == nil)
	werr := os.WriteFile(filepath.Join(dir, "b.txt"), []byte("B"), 0o644)
	fmt.Println("write:", werr == nil)
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("A"), 0o644)
	ents, rderr := os.ReadDir(dir)
	if rderr != nil {
		panic("readdir failed")
	}
	fmt.Println("count:", len(ents))
	for _, e := range ents {
		fmt.Println("entry:", e.Name())
	}
	os.Remove(filepath.Join(dir, "a.txt"))
	os.Remove(filepath.Join(dir, "b.txt"))
	os.Remove(dir)
	_, rerr := os.ReadFile(filepath.Join(dir, "a.txt"))
	fmt.Println("removed:", rerr != nil)
}
