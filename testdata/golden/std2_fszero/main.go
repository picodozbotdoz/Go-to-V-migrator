// Zero values of the io/fs types as mapped onto the go:embed helpers:
// DirEntry is a name string, and fs.ReadDir reports its error with a nil
// result. The FS holds one embedded file so ReadDir on the root succeeds
// deterministically on both sides.
//
// fs.Stat is intentionally absent: its folded or-block materializes the
// zero of the mapped FileInfo interface, and a `var fi fs.FileInfo` /
// `fi == nil` shape is not byte-reproducible either (Go prints true for the
// nil interface; the existence-only bool mapping cannot represent nil).
package main

import (
	"embed"
	"fmt"
	"io/fs"
)

//go:embed data.txt
var fsys embed.FS

func main() {
	// ReadDir error path with the entry slice declared outside a fold.
	var ents []fs.DirEntry
	var rerr error
	ents, rerr = fs.ReadDir(fsys, "missing")
	fmt.Println(rerr != nil, len(ents), ents == nil)

	// the embed.FS var passed through a second ReadDir call: the root
	// contains exactly the one embedded file, sorted
	var names []fs.DirEntry
	var nerr error
	names, nerr = fs.ReadDir(fsys, ".")
	fmt.Println(nerr != nil, len(names))
	for _, n := range names {
		fmt.Println(n.Name())
	}
}
