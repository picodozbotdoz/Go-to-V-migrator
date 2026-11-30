package main

import (
	"fmt"
	"log"
)

// Shapes found in picoclaw's pkg/events and x/sys/unix.

type Event struct {
	Kind string
	N    int
}

type Filter func(Event) bool

type Channel interface {
	Filter(filter Filter) Channel
	Match(e Event) bool
}

type channel struct {
	filters []Filter
}

func (c channel) Filter(filter Filter) Channel {
	fs := append([]Filter{}, c.filters...)
	if filter != nil {
		fs = append(fs, filter)
	}
	return channel{filters: fs}
}

func (c channel) Match(e Event) bool {
	for _, f := range c.filters {
		if !f(e) {
			return false
		}
	}
	return true
}

type result struct {
	delivered, dropped int
	closed             bool
}

type sub struct {
	closing chan struct{}
	ch      chan Event
}

func (s *sub) enqueue(e Event) result {
	select {
	case <-s.closing:
		return result{closed: true}
	default:
	}

	select {
	case s.ch <- e:
		return result{delivered: 1}
	default:
		return result{dropped: 1}
	}
}

type dmName struct {
	Dev  uint64
	Name [0]byte
	Pad  [2]byte
}

func main() {
	var c Channel = channel{}
	c = c.Filter(func(e Event) bool { return e.Kind == "msg" }).Filter(nil).Filter(func(e Event) bool { return e.N > 1 })
	fmt.Println(c.Match(Event{"msg", 2}), c.Match(Event{"msg", 1}), c.Match(Event{"x", 5}))

	s := &sub{closing: make(chan struct{}), ch: make(chan Event, 1)}
	fmt.Println(s.enqueue(Event{"a", 1}), s.enqueue(Event{"b", 2}))
	close(s.closing)
	fmt.Println(s.enqueue(Event{"c", 3}))

	d := dmName{Dev: 7}
	fmt.Println(d, len(d.Name))
	fmt.Printf("%v %+v\n", d.Name, d)

	if false {
		log.Printf("never %d", 1)
	}
}
