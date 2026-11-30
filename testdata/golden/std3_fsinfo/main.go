package main

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

func main() {
	dir, err := os.MkdirTemp("", "go2v-fsinfo")
	if err != nil {
		panic(err)
	}
	defer os.RemoveAll(dir)

	os.MkdirAll(filepath.Join(dir, "sub"), 0o750)
	os.WriteFile(filepath.Join(dir, "b.txt"), []byte("hello"), 0o640)
	os.WriteFile(filepath.Join(dir, "a.md"), []byte("# x\n"), 0o600)

	ents, err := os.ReadDir(dir)
	fmt.Println(len(ents), err)
	for _, e := range ents {
		info, err := e.Info()
		if err != nil {
			panic(err)
		}
		fmt.Println(e.Name(), e.IsDir(), e.Type().IsDir(), info.Size() > 0 || e.IsDir(), info.Mode().Perm(), info.Mode())
	}

	fi, err := os.Stat(filepath.Join(dir, "b.txt"))
	fmt.Println(fi.Name(), fi.Size(), fi.IsDir(), fi.Mode().IsRegular(), err)
	age := time.Since(fi.ModTime())
	fmt.Println(age < time.Hour, age > -time.Hour)

	di, _ := os.Stat(dir + "/sub/")
	fmt.Println(di.Name(), di.IsDir(), di.Mode().IsDir(), di.Mode()&os.ModeDir != 0)

	_, err = os.Stat(filepath.Join(dir, "nope"))
	fmt.Println(os.IsNotExist(err), strings.ReplaceAll(err.Error(), dir, "DIR"))
	_, err = os.ReadDir(filepath.Join(dir, "nope"))
	fmt.Println(os.IsNotExist(err), strings.ReplaceAll(err.Error(), dir, "DIR"))

	f, _ := os.Open(filepath.Join(dir, "a.md"))
	st, err := f.Stat()
	fmt.Println(st.Name(), st.Size(), err)
	f.Close()

	var md []string
	for _, e := range ents {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") {
			md = append(md, e.Name())
		}
	}
	fmt.Println(md)
}
