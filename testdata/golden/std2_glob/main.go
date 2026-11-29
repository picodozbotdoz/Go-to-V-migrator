package main

import (
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	// Glob fold-ins pinned: relative patterns keep cwd-relative results
	// (both runs chdir into the same fixture dir), classes and sorted
	// order hold, and malformed patterns produce Go's ErrBadPattern text.
	root := filepath.Join(os.TempDir(), "go2v_std2_glob")
	fix := filepath.Join(root, "fx")
	if err := os.MkdirAll(fix, 0o755); err != nil {
		panic(err)
	}
	if werr := os.WriteFile(filepath.Join(fix, "a.txt"), []byte("A"), 0o644); werr != nil {
		panic(werr)
	}
	os.WriteFile(filepath.Join(fix, "b.txt"), []byte("B"), 0o644)
	os.WriteFile(filepath.Join(fix, "c.log"), []byte("C"), 0o644)
	if cerr := os.Chdir(fix); cerr != nil {
		panic(cerr)
	}
	ms, gerr := filepath.Glob("*.txt")
	fmt.Println("txt err-nil:", gerr == nil, "list:", ms)
	one, _ := filepath.Glob("a.*")
	fmt.Println("one:", one)
	cls, _ := filepath.Glob("[ab].*")
	fmt.Println("class:", cls)
	bad, berr := filepath.Glob("[a")
	fmt.Println("bad count:", len(bad), "bad err:", berr != nil)
	if berr != nil {
		fmt.Println("bad msg:", berr.Error())
	}
	mok, merr := filepath.Match("a[0-9].txt", "a1.txt")
	fmt.Println("match:", mok, "match err-nil:", merr == nil)
	badM, badMErr := filepath.Match("a[b", "ab")
	fmt.Println("match bad:", badM, "match bad err:", badMErr != nil)

	os.Chdir(root)
	os.Remove(filepath.Join(fix, "a.txt"))
	os.Remove(filepath.Join(fix, "b.txt"))
	os.Remove(filepath.Join(fix, "c.log"))
	os.Remove(fix)
	os.Remove(root)
	fmt.Println("done:", len(ms) == 2)
}
