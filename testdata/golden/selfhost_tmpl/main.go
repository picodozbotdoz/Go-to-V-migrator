// Covered: template rewriting must not re-substitute "$N"/"$*" that appear
// inside substituted arguments (self-hosted go2v renders its own templates).
package main

import (
	"fmt"
	"strings"
)

func main() {
	tpl := "a $0 b $1 c $*"
	args := []string{"X", "Y"}
	out := strings.ReplaceAll(tpl, "$0", args[0])
	out = strings.ReplaceAll(out, "$1", args[1])
	out = strings.ReplaceAll(out, "$*", strings.Join(args, ", "))
	fmt.Println(out)
	fmt.Println(strings.ReplaceAll("no dollar here", "no", "yes"))
	fmt.Printf("%s|%d\n", "$* kept", 3)
}
