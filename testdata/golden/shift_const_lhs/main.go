package main

import "fmt"

// zstd's fseEncoder.allocCtable: tableSize := 1 << s.actualTableLog with a
// uint8 count; the constant takes int (the expression's type), not uint8.
type enc struct{ actualTableLog uint8 }

func main() {
	s := enc{actualTableLog: 8}
	tableSize := 1 << s.actualTableLog
	var u32 uint32 = 1 << s.actualTableLog
	k := uint8(3)
	m := 0xff >> k
	var big int64 = 1 << (s.actualTableLog * 4)
	fmt.Println(tableSize, u32, m, big, (1<<s.actualTableLog)-1)
}
