// Package counter holds an exported package-level variable that is mutated
// by its own package; other packages read it across the module boundary.
package counter

// Total counts bumps; started non-zero by init.
var Total = 1

// Label is a string global adjusted during initialisation.
var Label = "unset"

func init() {
	Total = 7
	Label = "ready"
}

// Bump increments Total.
func Bump() {
	Total++
}
