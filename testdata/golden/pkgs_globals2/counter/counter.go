// Package counter owns an exported package-level variable that other
// packages both write and read (V: pub accessor pair over a __global).
package counter

// Total is the shared counter; main stores, compounds and increments it.
var Total = 1

// Label is a string global stores overwrite wholesale.
var Label = "start"

func init() {
	Total = 7
}

// Bump adds one.
func Bump() {
	Total++
}

// SetLabel renames the label.
func SetLabel(s string) {
	Label = s
}
