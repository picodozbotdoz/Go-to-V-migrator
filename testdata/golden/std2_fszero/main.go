// Zero values of the io/fs types as mapped onto embed.FS helpers: DirEntry
// is a name string, embed.FS is go2v.GoEmbedFS, and fs.ReadDir reports its
// error with a nil result. The fs variable holds no embedded data (no
// //go:embed directive), so both Go and V see the same empty filesystem.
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

func main() {
	fsys := embed.FS{}

	// ReadDir error path with the entry slice declared outside a fold.
	var ents []fs.DirEntry
	var rerr error
	ents, rerr = fs.ReadDir(fsys, "missing")
	fmt.Println(rerr != nil, len(ents), ents == nil)

	// the embed.FS var passed through a second ReadDir call; an empty
	// embed.FS has no entries anywhere, so this errors on both sides too
	// (V's helper does not yet synthesize the always-present root ".")
	var names []fs.DirEntry
	var nerr error
	names, nerr = fs.ReadDir(fsys, "missing/deeper")
	fmt.Println(nerr != nil, len(names))
}
