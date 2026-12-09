// Shim for Go's time package. Durations are int64 nanoseconds like Go;
// Time_ keeps Go's own representation (seconds since January 1, year 1 UTC,
// plus nanoseconds and a zone offset), so the zero value, Unix conversions,
// formatting and calendar fields match Go exactly. Timers and tickers run
// on spawned threads that deliver on buffered channels like Go's runtime.
module go_time

import time
import go2v
import sync

pub type Duration_ = i64

pub const nanosecond = Duration_(1)
pub const microsecond = Duration_(1000)
pub const millisecond = Duration_(1000000)
pub const second = Duration_(1000000000)
pub const minute = Duration_(60000000000)
pub const hour = Duration_(3600000000000)

pub fn (d Duration_) nanoseconds() i64 {
	return i64(d)
}

pub fn (d Duration_) microseconds() i64 {
	return i64(d) / 1000
}

pub fn (d Duration_) milliseconds() i64 {
	return i64(d) / 1000000
}

pub fn (d Duration_) seconds() f64 {
	sec := i64(d) / i64(second)
	nsec := i64(d) % i64(second)
	return f64(sec) + f64(nsec) / 1e9
}

pub fn (d Duration_) minutes() f64 {
	m := i64(d) / i64(minute)
	nsec := i64(d) % i64(minute)
	return f64(m) + f64(nsec) / (60 * 1e9)
}

pub fn (d Duration_) hours() f64 {
	h := i64(d) / i64(hour)
	nsec := i64(d) % i64(hour)
	return f64(h) + f64(nsec) / (60 * 60 * 1e9)
}

pub fn (d Duration_) abs() Duration_ {
	if d >= 0 {
		return d
	}
	if i64(d) == min_i64 {
		return Duration_(max_i64)
	}
	return -d
}

pub fn (d Duration_) truncate(m Duration_) Duration_ {
	if m <= 0 {
		return d
	}
	return d - d % m
}

fn less_than_half(x Duration_, y Duration_) bool {
	return u64(x) + u64(x) < u64(y)
}

pub fn (d Duration_) round(m Duration_) Duration_ {
	if m <= 0 {
		return d
	}
	mut r := d % m
	if d < 0 {
		r = -r
		if less_than_half(r, m) {
			return d + r
		}
		d1 := d - m + r
		if d1 < d {
			return d1
		}
		return Duration_(min_i64)
	}
	if less_than_half(r, m) {
		return d - r
	}
	d1 := d + m - r
	if d1 > d {
		return d1
	}
	return Duration_(max_i64)
}

// fmt_frac formats the fraction of v/10**prec (e.g., ".12345") into the
// tail of buf, omitting trailing zeros, like Go's fmtFrac.
fn fmt_frac(mut buf []u8, w_ int, v_ u64, prec int) (int, u64) {
	mut w := w_
	mut v := v_
	mut print := false
	for _ in 0 .. prec {
		digit := v % 10
		print = print || digit != 0
		if print {
			w--
			buf[w] = u8(digit) + `0`
		}
		v /= 10
	}
	if print {
		w--
		buf[w] = `.`
	}
	return w, v
}

fn fmt_int(mut buf []u8, w_ int, v_ u64) int {
	mut w := w_
	mut v := v_
	if v == 0 {
		w--
		buf[w] = `0`
	} else {
		for v > 0 {
			w--
			buf[w] = u8(v % 10) + `0`
			v /= 10
		}
	}
	return w
}

// str is Duration_.String, ported from Go.
pub fn (d Duration_) str() string {
	mut buf := []u8{len: 32}
	mut w := buf.len
	mut u := u64(d)
	neg := d < 0
	if neg {
		u = -u
	}
	if u < u64(second) {
		mut prec := 0
		w--
		buf[w] = `s`
		w--
		if u == 0 {
			return '0s'
		} else if u < u64(microsecond) {
			prec = 0
			buf[w] = `n`
		} else if u < u64(millisecond) {
			prec = 3
			// U+00B5 'µ' micro sign == 0xC2 0xB5
			w--
			buf[w] = 0xC2
			buf[w + 1] = 0xB5
		} else {
			prec = 6
			buf[w] = `m`
		}
		w, u = fmt_frac(mut buf, w, u, prec)
		w = fmt_int(mut buf, w, u)
	} else {
		w--
		buf[w] = `s`
		w, u = fmt_frac(mut buf, w, u, 9)
		w = fmt_int(mut buf, w, u % 60)
		u /= 60
		if u > 0 {
			w--
			buf[w] = `m`
			w = fmt_int(mut buf, w, u % 60)
			u /= 60
			if u > 0 {
				w--
				buf[w] = `h`
				w = fmt_int(mut buf, w, u)
			}
		}
	}
	if neg {
		w--
		buf[w] = `-`
	}
	return buf[w..].bytestr()
}

const unit_map = {
	'ns': u64(1)
	'us': u64(1000)
	'µs': u64(1000)
	'μs': u64(1000)
	'ms': u64(1000000)
	's':  u64(1000000000)
	'm':  u64(60000000000)
	'h':  u64(3600000000000)
}

struct DurError {
	Error
	s string
}

fn (e DurError) msg() string {
	return e.s
}

fn dur_err(kind string, orig string) IError {
	return IError(DurError{
		s: 'time: ' + kind + ' ' + quote(orig)
	})
}

fn quote(s string) string {
	mut out := '"'
	for c in s {
		if c == `"` || c == `\\` {
			out += '\\' + c.ascii_str()
		} else {
			out += c.ascii_str()
		}
	}
	return out + '"'
}

// parse_duration is time.ParseDuration, ported from Go.
pub fn parse_duration(s_ string) !Duration_ {
	orig := s_
	mut s := s_
	mut d := u64(0)
	mut neg := false
	if s != '' {
		c := s[0]
		if c == `-` || c == `+` {
			neg = c == `-`
			s = s[1..]
		}
	}
	if s == '0' {
		return Duration_(0)
	}
	if s == '' {
		return dur_err('invalid duration', orig)
	}
	for s != '' {
		mut v := u64(0)
		mut f := u64(0)
		mut scale := f64(1)
		if !(s[0] == `.` || (s[0] >= `0` && s[0] <= `9`)) {
			return dur_err('invalid duration', orig)
		}
		pl := s.len
		mut i := 0
		for i < s.len && s[i] >= `0` && s[i] <= `9` {
			if v > u64(1) << 63 / 10 {
				return dur_err('invalid duration', orig)
			}
			v = v * 10 + u64(s[i] - `0`)
			if v > u64(1) << 63 {
				return dur_err('invalid duration', orig)
			}
			i++
		}
		s = s[i..]
		pre := pl != s.len
		mut post := false
		if s != '' && s[0] == `.` {
			s = s[1..]
			pl2 := s.len
			mut overflow := false
			i = 0
			for i < s.len && s[i] >= `0` && s[i] <= `9` {
				if !overflow {
					if f > u64(1) << 63 / 10 {
						overflow = true
					} else {
						y := f * 10 + u64(s[i] - `0`)
						if y > u64(1) << 63 {
							overflow = true
						} else {
							f = y
							scale *= 10
						}
					}
				}
				i++
			}
			s = s[i..]
			post = pl2 != s.len
		}
		if !pre && !post {
			return dur_err('invalid duration', orig)
		}
		i = 0
		for i < s.len {
			c := s[i]
			if c == `.` || (c >= `0` && c <= `9`) {
				break
			}
			i++
		}
		if i == 0 {
			return dur_err('missing unit in duration', orig)
		}
		u := s[..i]
		s = s[i..]
		unit := unit_map[u] or { return dur_err('unknown unit ' + quote(u) + ' in duration', orig) }
		if v > u64(1) << 63 / unit {
			return dur_err('invalid duration', orig)
		}
		v *= unit
		if f > 0 {
			v += u64(f64(f) * (f64(unit) / scale))
			if v > u64(1) << 63 {
				return dur_err('invalid duration', orig)
			}
		}
		d += v
		if d > u64(1) << 63 {
			return dur_err('invalid duration', orig)
		}
	}
	if neg {
		return -Duration_(d)
	}
	if d > u64(1) << 63 - 1 {
		return dur_err('invalid duration', orig)
	}
	return Duration_(d)
}

pub fn sleep(d Duration_) {
	if d > 0 {
		time.sleep(time.Duration(i64(d)))
	}
}

// ---- Month / Weekday ----

pub type Month = int

pub const january = Month(1)
pub const february = Month(2)
pub const march = Month(3)
pub const april = Month(4)
pub const may = Month(5)
pub const june = Month(6)
pub const july = Month(7)
pub const august = Month(8)
pub const september = Month(9)
pub const october = Month(10)
pub const november = Month(11)
pub const december = Month(12)

const long_month_names = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August',
	'September', 'October', 'November', 'December']
const long_day_names = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']

pub fn (m Month) str() string {
	if m >= 1 && m <= 12 {
		return long_month_names[int(m) - 1]
	}
	return '%!Month(' + int(m).str() + ')'
}

pub type Weekday = int

pub const sunday = Weekday(0)
pub const monday = Weekday(1)
pub const tuesday = Weekday(2)
pub const wednesday = Weekday(3)
pub const thursday = Weekday(4)
pub const friday = Weekday(5)
pub const saturday = Weekday(6)

pub fn (d Weekday) str() string {
	if d >= 0 && d <= 6 {
		return long_day_names[int(d)]
	}
	return '%!Weekday(' + int(d).str() + ')'
}

// ---- Location ----

@[heap]
pub struct Location {
pub:
	name   string
	offset int // seconds east of UTC
}

pub fn (l &Location) str() string {
	return l.name
}

pub const utc = &Location{
	name: 'UTC'
}

pub const local = &Location{
	name:   'Local'
	offset: time.offset()
}

// set_local is `time.Local = l`.
pub fn set_local(l &Location) {
	unsafe {
		*local = *l
	}
}

// load_location supports UTC and Local; other zones need tzdata parsing
// (not implemented) and report an error like Go without tzdata.
pub fn load_location(name string) !&Location {
	match name {
		'', 'UTC' { return utc }
		'Local' { return local }
		else {}
	}
	return error('unknown time zone ' + name)
}

pub fn fixed_zone(name string, offset int) &Location {
	return &Location{
		name:   name
		offset: offset
	}
}

// ---- Time_ ----

const unix_to_internal = i64(62135596800) // seconds from year 1 to 1970

pub struct Time_ {
pub mut:
	sec  i64 // seconds since January 1, year 1 00:00:00 UTC
	nsec i64 // [0, 999999999]
	loc  &Location = unsafe { nil }
}

fn (t Time_) loc() &Location {
	if isnil(t.loc) {
		return utc
	}
	return t.loc
}

fn (t Time_) zone_off() int {
	if isnil(t.loc) {
		return 0
	}
	return t.loc.offset
}

pub fn now() Time_ {
	n := time.utc()
	return Time_{
		sec:  n.unix() + unix_to_internal
		nsec: n.nanosecond
		loc:  local
	}
}

pub fn unix(sec i64, nsec i64) Time_ {
	mut s := sec
	mut n := nsec
	if n < 0 || n >= 1000000000 {
		q := n / 1000000000
		s += q
		n -= q * 1000000000
		if n < 0 {
			n += 1000000000
			s--
		}
	}
	return Time_{
		sec:  s + unix_to_internal
		nsec: n
		loc:  local
	}
}

pub fn unix_milli(msec i64) Time_ {
	return unix(msec / 1000, (msec % 1000) * 1000000)
}

pub fn unix_micro(usec i64) Time_ {
	return unix(usec / 1000000, (usec % 1000000) * 1000)
}

pub fn date(year int, month Month, day int, hour_ int, min int, sec int, nsec int, loc &Location) Time_ {
	// normalize month into [1, 12]
	mut y := i64(year)
	mut m := i64(int(month)) - 1
	y += floor_div(m, 12)
	m = m - floor_div(m, 12) * 12
	days := days_from_civil(y, int(m) + 1, 1) + i64(day) - 1
	total := days * 86400 + i64(hour_) * 3600 + i64(min) * 60 + i64(sec) + floor_div(i64(nsec), 1000000000)
	ns := i64(nsec) - floor_div(i64(nsec), 1000000000) * 1000000000
	return Time_{
		sec:  total + unix_to_internal - loc.offset
		nsec: ns
		loc:  loc
	}
}

fn floor_div(a i64, b i64) i64 {
	mut q := a / b
	if (a % b != 0) && ((a < 0) != (b < 0)) {
		q--
	}
	return q
}

// days_from_civil returns days since 1970-01-01 (proleptic Gregorian).
fn days_from_civil(y_ i64, m int, d int) i64 {
	y := if m <= 2 { y_ - 1 } else { y_ }
	era := floor_div(y, 400)
	yoe := y - era * 400
	mp := if m > 2 { m - 3 } else { m + 9 }
	doy := (153 * mp + 2) / 5 + d - 1
	doe := yoe * 365 + yoe / 4 - yoe / 100 + doy
	return era * 146097 + doe - 719468
}

fn civil_from_days(z_ i64) (i64, int, int) {
	z := z_ + 719468
	era := floor_div(z, 146097)
	doe := z - era * 146097
	yoe := (doe - doe / 1460 + doe / 36524 - doe / 146096) / 365
	y := yoe + era * 400
	doy := doe - (365 * yoe + yoe / 4 - yoe / 100)
	mp := (5 * doy + 2) / 153
	d := int(doy - (153 * mp + 2) / 5 + 1)
	m := if mp < 10 { int(mp) + 3 } else { int(mp) - 9 }
	return if m <= 2 { y + 1 } else { y }, m, d
}

// abs_sec is the local wall-clock seconds since 1970.
fn (t Time_) abs_sec() i64 {
	return t.sec - unix_to_internal + t.zone_off()
}

pub fn (t Time_) date() (int, Month, int) {
	y, m, d := civil_from_days(floor_div(t.abs_sec(), 86400))
	return int(y), Month(m), d
}

pub fn (t Time_) clock() (int, int, int) {
	s := t.abs_sec() - floor_div(t.abs_sec(), 86400) * 86400
	return int(s / 3600), int(s % 3600 / 60), int(s % 60)
}

pub fn (t Time_) year() int {
	y, _, _ := t.date()
	return y
}

pub fn (t Time_) month() Month {
	_, m, _ := t.date()
	return m
}

pub fn (t Time_) day() int {
	_, _, d := t.date()
	return d
}

pub fn (t Time_) hour() int {
	h, _, _ := t.clock()
	return h
}

pub fn (t Time_) minute() int {
	_, m, _ := t.clock()
	return m
}

pub fn (t Time_) second() int {
	_, _, s := t.clock()
	return s
}

pub fn (t Time_) nanosecond() int {
	return int(t.nsec)
}

pub fn (t Time_) weekday() Weekday {
	days := floor_div(t.abs_sec(), 86400)
	// 1970-01-01 was a Thursday
	w := (days + 4) - floor_div(days + 4, 7) * 7
	return Weekday(int(w))
}

pub fn (t Time_) year_day() int {
	y, _, _ := t.date()
	return int(floor_div(t.abs_sec(), 86400) - days_from_civil(i64(y), 1, 1)) + 1
}

pub fn (t Time_) is_zero() bool {
	return t.sec == 0 && t.nsec == 0
}

pub fn (t Time_) unix() i64 {
	return t.sec - unix_to_internal
}

pub fn (t Time_) unix_milli() i64 {
	return t.unix() * 1000 + t.nsec / 1000000
}

pub fn (t Time_) unix_micro() i64 {
	return t.unix() * 1000000 + t.nsec / 1000
}

pub fn (t Time_) unix_nano() i64 {
	return t.unix() * 1000000000 + t.nsec
}

pub fn (t Time_) utc() Time_ {
	return Time_{
		sec:  t.sec
		nsec: t.nsec
		loc:  utc
	}
}

pub fn (t Time_) local() Time_ {
	return Time_{
		sec:  t.sec
		nsec: t.nsec
		loc:  local
	}
}

pub fn (t Time_) in_(loc &Location) Time_ {
	return Time_{
		sec:  t.sec
		nsec: t.nsec
		loc:  loc
	}
}

pub fn (t Time_) location() &Location {
	return t.loc()
}

// zone is Time.Zone: the zone abbreviation and its offset east of UTC.
pub fn (t Time_) zone() (string, int) {
	l := t.loc()
	return l.name, l.offset
}

pub fn (t Time_) add(d Duration_) Time_ {
	mut dsec := i64(d) / 1000000000
	mut nsec := t.nsec + i64(d) % 1000000000
	if nsec >= 1000000000 {
		dsec++
		nsec -= 1000000000
	} else if nsec < 0 {
		dsec--
		nsec += 1000000000
	}
	return Time_{
		sec:  t.sec + dsec
		nsec: nsec
		loc:  t.loc
	}
}

pub fn (t Time_) add_date(years int, months int, days int) Time_ {
	y, m, d := t.date()
	h, mi, s := t.clock()
	return date(y + years, Month(int(m) + months), d + days, h, mi, s, int(t.nsec), t.loc())
}

pub fn (t Time_) sub(u Time_) Duration_ {
	return Duration_((t.sec - u.sec) * 1000000000 + (t.nsec - u.nsec))
}

pub fn (t Time_) after(u Time_) bool {
	return t.sec > u.sec || (t.sec == u.sec && t.nsec > u.nsec)
}

pub fn (t Time_) before(u Time_) bool {
	return t.sec < u.sec || (t.sec == u.sec && t.nsec < u.nsec)
}

pub fn (t Time_) equal(u Time_) bool {
	return t.sec == u.sec && t.nsec == u.nsec
}

pub fn (t Time_) compare(u Time_) int {
	if t.before(u) {
		return -1
	}
	if t.after(u) {
		return 1
	}
	return 0
}

pub fn (t Time_) truncate(d Duration_) Time_ {
	if d <= 0 {
		return t
	}
	ns := i64(d)
	total := (t.sec % (ns / 1000000000 + 1)) // unused for sub-second precision
	_ = total
	mut r := ((t.sec % 1000000000) * 1000000000 + t.nsec) % ns
	if ns % 1000000000 == 0 {
		r = (t.sec % (ns / 1000000000)) * 1000000000 + t.nsec
	}
	return t.add(Duration_(-r))
}

pub fn (t Time_) round(d Duration_) Time_ {
	tr := t.truncate(d)
	if less_than_half(t.sub(tr), d) {
		return tr
	}
	return tr.add(d)
}

pub fn since(t Time_) Duration_ {
	return now().sub(t)
}

pub fn until(t Time_) Duration_ {
	return t.sub(now())
}

// str is Time_.String: "2006-01-02 15:04:05.999999999 -0700 MST".
pub fn (t Time_) str() string {
	return t.format('2006-01-02 15:04:05.999999999 -0700 MST')
}

// ---- Timer / Ticker ----
// All timers and tickers share one scheduler thread with a min-heap of
// deadlines (like Go's runtime timers), instead of one sleeping thread per
// timer: a stopped timer leaves the heap at once, so a Stop/Reset costs a
// heap update and no thread start.

@[heap]
struct TimerNode {
mut:
	when i64 // monotonic ns
	idx  int = -1 // heap index, -1 when not scheduled
	tm   &Timer  = unsafe { nil }
	tk   &Ticker = unsafe { nil }
}

__global gotime_mu = sync.new_mutex()
__global gotime_heap = []&TimerNode{}
__global gotime_wake = sync.new_semaphore()
__global gotime_started = false

@[inline]
fn mono() i64 {
	return i64(time.sys_mono_now())
}

fn heap_swap(i int, j int) {
	gotime_heap[i], gotime_heap[j] = gotime_heap[j], gotime_heap[i]
	gotime_heap[i].idx = i
	gotime_heap[j].idx = j
}

fn heap_up(i0 int) {
	mut i := i0
	for i > 0 {
		p := (i - 1) / 2
		if gotime_heap[p].when <= gotime_heap[i].when {
			break
		}
		heap_swap(i, p)
		i = p
	}
}

fn heap_down(i0 int) {
	mut i := i0
	n := gotime_heap.len
	for {
		l := 2 * i + 1
		if l >= n {
			break
		}
		mut m := l
		if l + 1 < n && gotime_heap[l + 1].when < gotime_heap[l].when {
			m = l + 1
		}
		if gotime_heap[i].when <= gotime_heap[m].when {
			break
		}
		heap_swap(i, m)
		i = m
	}
}

// heap_add schedules n (gotime_mu held) and wakes the scheduler when n
// became the earliest deadline.
fn heap_add(mut n TimerNode, when i64) {
	n.when = when
	n.idx = gotime_heap.len
	gotime_heap << n
	heap_up(n.idx)
	if !gotime_started {
		gotime_started = true
		go2v.go_spawn(timer_loop)
	} else if n.idx == 0 {
		gotime_wake.post()
	}
}

// heap_del unschedules n (gotime_mu held); reports whether it was pending.
fn heap_del(mut n TimerNode) bool {
	i := n.idx
	if i < 0 {
		return false
	}
	last := gotime_heap.len - 1
	if i != last {
		heap_swap(i, last)
	}
	gotime_heap.delete_last()
	n.idx = -1
	if i != last {
		heap_down(i)
		heap_up(i)
	}
	return true
}

fn timer_loop() {
	mut due := []&TimerNode{}
	for {
		gotime_mu.lock()
		cur := mono()
		mut wait := i64(-1)
		for gotime_heap.len > 0 {
			mut n := gotime_heap[0]
			if n.when > cur {
				wait = n.when - cur
				break
			}
			heap_del(mut n)
			if n.tk != unsafe { nil } {
				// keep the ticker's cadence, dropping ticks it fell behind on
				mut next := n.when + i64(n.tk.period)
				if next <= cur {
					next = cur + i64(n.tk.period)
				}
				heap_add(mut n, next)
			}
			due << n
		}
		gotime_mu.unlock()
		for n in due {
			if n.tk != unsafe { nil } {
				_ := n.tk.c.try_push(now())
				go2v.sel_notify()
			} else if f := n.tm.f {
				go2v.go_spawn(f)
			} else {
				_ := n.tm.c.try_push(now())
				go2v.sel_notify()
			}
		}
		if due.len > 0 {
			due.clear()
			continue
		}
		if wait < 0 {
			gotime_wake.wait()
		} else {
			gotime_wake.timed_wait(time.Duration(wait))
		}
	}
}

pub struct Timer {
pub mut:
	c chan Time_
mut:
	f    ?fn ()
	node &TimerNode = unsafe { nil }
}

fn (mut t Timer) arm(d Duration_) {
	gotime_mu.lock()
	if t.node == unsafe { nil } {
		t.node = &TimerNode{
			tm: t
		}
	}
	heap_del(mut t.node)
	heap_add(mut t.node, mono() + i64(d))
	gotime_mu.unlock()
}

pub fn new_timer(d Duration_) &Timer {
	mut t := &Timer{
		c: chan Time_{cap: 1}
	}
	t.arm(d)
	return t
}

pub fn after_func(d Duration_, f fn ()) &Timer {
	mut t := &Timer{
		c: chan Time_{cap: 1}
		f: f
	}
	t.arm(d)
	return t
}

pub fn after(d Duration_) chan Time_ {
	return new_timer(d).c
}

pub fn (mut t Timer) stop() bool {
	if t.node == unsafe { nil } {
		return false
	}
	gotime_mu.lock()
	was := heap_del(mut t.node)
	gotime_mu.unlock()
	return was
}

pub fn (mut t Timer) reset(d Duration_) bool {
	was := t.stop()
	// Go 1.23+: Reset drains a stale value so no old tick is received
	mut tv := Time_{}
	_ := t.c.try_pop(mut tv)
	t.arm(d)
	return was
}

pub struct Ticker {
pub mut:
	c chan Time_
mut:
	period Duration_
	node   &TimerNode = unsafe { nil }
}

pub fn new_ticker(d Duration_) &Ticker {
	if d <= 0 {
		panic('non-positive interval for NewTicker')
	}
	mut t := &Ticker{
		c:      chan Time_{cap: 1}
		period: d
	}
	t.node = &TimerNode{
		tk: t
	}
	gotime_mu.lock()
	heap_add(mut t.node, mono() + i64(d))
	gotime_mu.unlock()
	return t
}

pub fn tick(d Duration_) chan Time_ {
	return new_ticker(d).c
}

pub fn (mut t Ticker) stop() {
	gotime_mu.lock()
	heap_del(mut t.node)
	gotime_mu.unlock()
}

pub fn (mut t Ticker) reset(d Duration_) {
	if d <= 0 {
		panic('non-positive interval for Ticker.Reset')
	}
	gotime_mu.lock()
	t.period = d
	heap_del(mut t.node)
	heap_add(mut t.node, mono() + i64(d))
	gotime_mu.unlock()
}

// go2v_stringer marks fmt.Stringer implementers (see go2v.Stringer).
pub fn (_ Duration_) go2v_stringer() {}

pub fn (_ Month) go2v_stringer() {}

pub fn (_ Weekday) go2v_stringer() {}

// go2v_any_anchor makes V generate the go2v.Any conversions of these
// types (needed when an interface holding them converts to go2v.Any).
pub fn go2v_any_anchor() []go2v.Any {
	return [go2v.Any(Duration_(0)), go2v.Any(Month(0)), go2v.Any(Weekday(0))]
}
pub fn (_ Time_) go2v_stringer() {}

// V 0.5.3 dispatches interface methods only to types some reachable code
// casts to the interface: keep go2v's dynamic Stringer checks working.
fn go2v_keep_shim_casts() {
	_ = go2v.Stringer(Duration_(0))
	_ = go2v.Stringer(Month(1))
	_ = go2v.Stringer(Weekday(0))
	_ = go2v.Stringer(Time_{})
}

const go2v_keep_shim_casts_ref = voidptr(go2v_keep_shim_casts)
