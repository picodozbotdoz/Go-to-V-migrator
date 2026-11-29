package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	// Deterministic: every run builds the same tree under a private name in
	// TempDir and removes it again, so printed facts never depend on
	// pre-existing (or leftover) state. A failed ReadDir maps to a V result;
	// the leaf existence check reads back a file (its zero is representable
	// in V) instead of a DirEntry slice.
	root := filepath.Join(os.TempDir(), "go2v_std2_mkdir")
	p := filepath.Join(root, "a", "b")
	err := os.MkdirAll(p, 0o755)
	fmt.Println("mkdir:", err == nil)
	err = os.MkdirAll(p, 0o755)
	fmt.Println("mkdir again:", err == nil)
	leaf := filepath.Join(p, "x.txt")
	werr := os.WriteFile(leaf, []byte("hi"), 0o644)
	fmt.Println("write:", werr == nil)
	ents, rderr := os.ReadDir(p)
	if rderr != nil {
		panic("readdir leaf failed")
	}
	fmt.Println("leaf entries:", len(ents))
	pents, rderr2 := os.ReadDir(filepath.Dir(p))
	if rderr2 != nil {
		panic("readdir parent failed")
	}
	fmt.Println("parent entries:", len(pents))
	os.Remove(leaf)
	os.Remove(p)
	os.Remove(filepath.Dir(p))
	os.Remove(root)
	_, rerr := os.ReadFile(leaf)
	fmt.Println("removed:", rerr != nil)
}
