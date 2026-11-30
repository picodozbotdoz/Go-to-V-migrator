package main

import "fmt"

type msg struct {
	id   int
	body string
}

func drain(ch chan int) []int {
	var out []int
	for {
		select {
		case v, ok := <-ch:
			if !ok {
				return out
			}
			out = append(out, v)
		default:
			return out
		}
	}
}

func main() {
	// closed channel with default: Go fires the receive arm, not default
	done := make(chan struct{})
	close(done)
	select {
	case <-done:
		fmt.Println("done fired")
	default:
		fmt.Println("default (wrong)")
	}

	// comma-ok on a buffered closed channel drains values first
	ch := make(chan int, 3)
	ch <- 1
	ch <- 2
	close(ch)
	fmt.Println(drain(ch))

	// blocking comma-ok select
	c2 := make(chan string, 1)
	c2 <- "x"
	close(c2)
	for i := 0; i < 2; i++ {
		select {
		case s, ok := <-c2:
			fmt.Printf("got %q ok=%v\n", s, ok)
		}
	}

	// send arm with a composite value, plus break inside select
	mc := make(chan msg, 1)
	select {
	case mc <- msg{id: 7, body: "seven"}:
		fmt.Println("sent struct")
		if len(mc) == 1 {
			break
		}
		fmt.Println("not reached")
	default:
		fmt.Println("full")
	}
	m := <-mc
	fmt.Println(m.id, m.body)

	// select inside a loop: continue targets the loop, break the select
	work := make(chan int, 5)
	for i := 0; i < 5; i++ {
		work <- i
	}
	close(work)
	sum := 0
	for n := 0; n < 10; n++ {
		select {
		case v, ok := <-work:
			if !ok {
				continue
			}
			if v == 3 {
				break
			}
			sum += v
		default:
		}
	}
	fmt.Println("sum", sum)

	// receive into an existing variable with assignment
	var got int
	var ok bool
	q := make(chan int, 1)
	q <- 42
	select {
	case got, ok = <-q:
	default:
	}
	fmt.Println(got, ok)

	// nil-free empty-select-with-default count
	empty := make(chan int)
	misses := 0
	for i := 0; i < 3; i++ {
		select {
		case <-empty:
		case empty <- i:
		default:
			misses++
		}
	}
	fmt.Println("misses", misses)
}
