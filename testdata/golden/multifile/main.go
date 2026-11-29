package main

import "fmt"

func main() {
	inv := NewInventory()
	inv.Add("apple", 3)
	inv.Add("pear", 2)
	inv.Add("apple", 1)
	fmt.Println(inv.Count("apple"), inv.Count("pear"), inv.Total())
	fmt.Println(describe(inv))
}
