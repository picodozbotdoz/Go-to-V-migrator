package main

import (
	"fmt"
	"time"
)

type cfg struct {
	Timeout time.Duration
	Retry   time.Duration
}

func main() {
	d := 1500 * time.Millisecond
	fmt.Println(d, d.Seconds(), d.Milliseconds())
	fmt.Println(time.Duration(90)*time.Second, 2*time.Hour+3*time.Minute, time.Duration(0), 1500*time.Microsecond, 42*time.Nanosecond)
	c := cfg{Timeout: 30 * time.Second}
	if c.Retry == 0 {
		c.Retry = c.Timeout / 10
	}
	fmt.Printf("%v %s %d\n", c.Retry, c.Timeout, int64(c.Retry))
	fmt.Println(d.String(), time.Duration(-2500)*time.Millisecond, d.Truncate(time.Second), d.Round(time.Second))

	start := time.Now()
	time.Sleep(5 * time.Millisecond)
	el := time.Since(start)
	fmt.Println(el >= 5*time.Millisecond, el < 2*time.Second)

	// time.After in a select as a timeout
	never := make(chan int)
	select {
	case <-never:
		fmt.Println("never")
	case <-time.After(10 * time.Millisecond):
		fmt.Println("timeout")
	}

	// Timer stop/reset and a Ticker
	tm := time.NewTimer(time.Hour)
	fmt.Println("stopped", tm.Stop())
	tm.Reset(time.Millisecond)
	<-tm.C
	fmt.Println("timer fired")

	tk := time.NewTicker(2 * time.Millisecond)
	n := 0
	for range tk.C {
		n++
		if n == 3 {
			break
		}
	}
	tk.Stop()
	fmt.Println("ticks", n)

	fired := make(chan bool, 1)
	time.AfterFunc(time.Millisecond, func() { fired <- true })
	fmt.Println("afterfunc", <-fired)

	deadline := start.Add(time.Minute)
	fmt.Println(deadline.After(start), start.Before(deadline), deadline.Sub(start), time.Until(deadline) > 0)
	u := time.Unix(1700000000, 0).UTC()
	fmt.Println(u.Year(), int(u.Month()), u.Day(), u.Hour(), u.Unix(), u.Format(time.RFC3339), u.Format("2006-01-02 15:04:05"))
	fmt.Println(u.Month(), u.Weekday(), u.IsZero(), time.Time{}.IsZero(), u.UnixMilli())
	p, err := time.ParseDuration("1h15m30.5s")
	fmt.Println(p, err)
	_, err = time.ParseDuration("bogus")
	fmt.Println(err)
}
