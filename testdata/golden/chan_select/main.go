package main

import "fmt"

// produce sends one value so the receive arm below is ready while the other
// channel stays empty: the select pick is deterministic.
func produce(out chan int) {
	out <- 5
}

// receiver takes from r and acknowledges, so the send arm of the final
// select fires as soon as the receiver is waiting.
func receiver(r chan int, ack chan string) {
	ack <- fmt.Sprintf("receiver got %d", <-r)
}

func main() {
	// select between two receive arms, exactly one ready
	ready := make(chan int)
	idle := make(chan int)
	go produce(ready)
	select {
	case v := <-ready:
		fmt.Println("ready", v)
	case v := <-idle:
		fmt.Println("idle", v)
	}

	// select with default while both channels are empty
	a := make(chan int)
	b := make(chan int)
	select {
	case v := <-a:
		fmt.Println("a", v)
	case v := <-b:
		fmt.Println("b", v)
	default:
		fmt.Println("default with empty")
	}

	// send arm ready (buffered with space) beats the empty receive arm
	s := make(chan int, 1)
	select {
	case s <- 3:
		fmt.Println("sent 3")
	case v := <-a:
		fmt.Println("got", v)
	default:
		fmt.Println("unexpected")
	}
	fmt.Println("s holds", <-s)

	// send arm blocked because the buffer is full -> default
	t := make(chan int, 1)
	t <- 1
	select {
	case t <- 2:
		fmt.Println("sent 2")
	default:
		fmt.Println("buffer full, took default")
	}

	// select in a loop with default draining a buffered channel
	ch := make(chan int, 3)
	ch <- 1
	ch <- 2
	ch <- 3
	sum := 0
loop:
	for {
		select {
		case v := <-ch:
			sum += v
		default:
			break loop
		}
	}
	fmt.Println("drained sum", sum)

	// send arm completing against a waiting receiver
	r := make(chan int)
	ack := make(chan string)
	go receiver(r, ack)
	select {
	case r <- 77:
		fmt.Println("send arm fired")
	}
	fmt.Println(<-ack)
}
