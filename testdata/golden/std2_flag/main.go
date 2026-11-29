package main

import (
	"flag"
	"fmt"
)

func main() {
	// flag.Parse reads os.Args; the golden runs without arguments, so every
	// flag keeps its default. V needs -enable-globals because the flag
	// table is go_flag module state. Dereferences are read into locals
	// first: V 0.5.2 double-derefs *p inside println argument lists.
	out := flag.String("o", "", "output directory")
	count := flag.Int("n", 3, "count")
	quiet := flag.Bool("q", false, "suppress warnings")
	var name string
	var verbose bool
	var level int
	flag.StringVar(&name, "name", "world", "a name")
	flag.BoolVar(&verbose, "v", true, "be verbose")
	flag.IntVar(&level, "level", 2, "level")
	flag.Parse()
	ov := *out
	cv := *count
	qv := *quiet
	fmt.Println("out:", ov, "count:", cv, "quiet:", qv)
	fmt.Println("name:", name, "verbose:", verbose, "level:", level)
	fmt.Println("narg:", flag.NArg())
	fmt.Println("arg0:", flag.Arg(0), "arg1:", flag.Arg(1))
	fmt.Println("args:", flag.Args())
}
