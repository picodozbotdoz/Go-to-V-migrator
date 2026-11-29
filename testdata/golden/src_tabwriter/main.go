// Exercises the translated text/tabwriter package with deterministic output.
package main

import (
	"bytes"
	"fmt"
	"text/tabwriter"
)

func render(input string, minwidth, tabwidth, padding int, padchar byte, flags uint) string {
	var buf bytes.Buffer
	w := tabwriter.NewWriter(&buf, minwidth, tabwidth, padding, padchar, flags)
	if _, err := w.Write([]byte(input)); err != nil {
		fmt.Println("write error:", err)
	}
	if err := w.Flush(); err != nil {
		fmt.Println("flush error:", err)
	}
	return buf.String()
}

func main() {
	table := "name\tqty\tprice\n" +
		"apple\t2\t1.50\n" +
		"banana\t12\t0.75\n" +
		"cherry\t145\t12.25\n"

	fmt.Print(render(table, 0, 0, 2, ' ', 0))
	fmt.Println("---")
	fmt.Print(render(table, 4, 0, 3, ' ', 0))
	fmt.Println("---")
	// right alignment
	fmt.Print(render(table, 0, 0, 2, ' ', tabwriter.AlignRight))
	fmt.Println("---")
	// debug flag puts bars between columns
	fmt.Print(render("a\tbb\tccc\n", 1, 0, 1, ' ', tabwriter.Debug))
	fmt.Println("---")
	// tab padding keeps left alignment and uses tabs
	fmt.Print(render("x\ty\nlonger\tz\n", 2, 4, 1, '\t', 0))
	fmt.Println("---")
	// vertical tabs: soft cells, discarded when empty with the flag
	fmt.Print(render("a\v1\tb\n\vtwo\tc\n", 0, 0, 1, ' ', tabwriter.DiscardEmptyColumns))
	fmt.Println("---")
	// without the flag soft cells keep their column
	fmt.Print(render("a\v1\tb\n\vtwo\tc\n", 0, 0, 1, ' ', 0))
	fmt.Println("---")
	// formfeed terminates the column block
	fmt.Print(render("aa\tbb\ncc\tdd\fee\tff\n", 0, 0, 1, ' ', 0))
	fmt.Println("---")
	// escaped segment via 0xff bytes
	fmt.Print(render("a\t\xffign\tored\xff\tb\n", 0, 0, 1, ' ', tabwriter.StripEscape))
	fmt.Println("---")
	fmt.Print(render("a\t\xffign\tored\xff\tb\n", 0, 0, 1, ' ', 0))
	fmt.Println("---")
	// Write returns the number of bytes consumed
	var buf bytes.Buffer
	w := tabwriter.NewWriter(&buf, 0, 0, 1, ' ', 0)
	n, err := w.Write([]byte("hello\tworld\n"))
	fmt.Println(n, err, buf.String() != "")
	err = w.Flush()
	fmt.Println("flushed:", err == nil)
	fmt.Print(buf.String())
}
