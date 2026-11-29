// Covered: go:embed - embed.FS variables (ReadFile, fs.ReadDir, fs.Stat),
// compile-time embedding into string, and go:embed's hidden-file rules.
package main

import (
	"embed"
	"fmt"
	"io/fs"
)

//go:embed data
var data embed.FS

//go:embed all:data
var alldata embed.FS

//go:embed data/hello.txt
var hello string

//go:embed data/sub/nested.txt
var nested []byte

func main() {
	b, err := data.ReadFile("data/hello.txt")
	fmt.Println(string(b), err)
	fmt.Printf("string form: %q\n", hello)
	fmt.Println("bytes form:", string(nested), len(nested))

	ents, err := fs.ReadDir(data, "data")
	fmt.Println(err)
	for _, e := range ents {
		fmt.Println("entry:", e.Name())
	}
	sub, _ := fs.ReadDir(data, "data/sub")
	for _, e := range sub {
		nb, _ := fs.ReadFile(data, "data/sub/"+e.Name())
		fmt.Println("nested:", e.Name(), string(nb))
	}
	_, err = fs.Stat(data, "data/hello.txt")
	fmt.Println("stat ok:", err == nil)
	_, err = fs.Stat(data, "data/.hidden")
	fmt.Println("stat hidden:", err != nil)
	_, err = data.ReadFile("data/nope.txt")
	fmt.Println("read missing:", err != nil)
	all, _ := fs.ReadDir(alldata, "data")
	fmt.Println("all count:", len(all))
}
