// Command go2v transpiles a Go package directory into V source files.
package main

import (
	"flag"
	"fmt"
	"os"
	"strings"

	"github.com/picodozbotdoz/go-to-v-migrator/transpiler"
)

func main() {
	out := flag.String("o", "", "output directory (default: print to stdout)")
	quiet := flag.Bool("q", false, "suppress warnings")
	tags := flag.String("tags", "", "comma-separated extra build tags")
	drop := flag.String("drop-blank", "", "comma-separated import path prefixes whose blank (_) imports are left out")
	flag.Parse()
	if *drop != "" {
		transpiler.DropBlankImports = strings.Split(*drop, ",")
	}
	if *tags != "" {
		transpiler.BuildTags = strings.Split(*tags, ",")
	}
	if flag.NArg() != 1 {
		fmt.Fprintln(os.Stderr, "usage: go2v [-o outdir] <package dir>")
		os.Exit(2)
	}
	res, err := transpiler.TranspileDir(flag.Arg(0))
	if err != nil {
		fmt.Fprintln(os.Stderr, "go2v:", err)
		os.Exit(1)
	}
	if !*quiet {
		for _, w := range res.Warnings {
			fmt.Fprintln(os.Stderr, "warning:", w)
		}
	}
	if *out == "" {
		for name, src := range res.Files {
			fmt.Printf("// ==== %s ====\n%s\n", name, src)
		}
		return
	}
	if err := res.WriteDir(*out); err != nil {
		fmt.Fprintln(os.Stderr, "go2v:", err)
		os.Exit(1)
	}
}
