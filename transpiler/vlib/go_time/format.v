module go_time

pub const layout = '01/02 03:04:05PM \'06 -0700'
pub const ansic = 'Mon Jan _2 15:04:05 2006'
pub const unix_date = 'Mon Jan _2 15:04:05 MST 2006'
pub const rfc822 = '02 Jan 06 15:04 MST'
pub const rfc822_z = '02 Jan 06 15:04 -0700'
pub const rfc850 = 'Monday, 02-Jan-06 15:04:05 MST'
pub const rfc1123 = 'Mon, 02 Jan 2006 15:04:05 MST'
pub const rfc1123_z = 'Mon, 02 Jan 2006 15:04:05 -0700'
pub const rfc3339 = '2006-01-02T15:04:05Z07:00'
pub const rfc3339_nano = '2006-01-02T15:04:05.999999999Z07:00'
pub const kitchen = '3:04PM'
pub const stamp = 'Jan _2 15:04:05'
pub const stamp_milli = 'Jan _2 15:04:05.000'
pub const date_time = '2006-01-02 15:04:05'
pub const date_only = '2006-01-02'
pub const time_only = '15:04:05'

enum Std {
	none
	long_month
	month
	num_month
	zero_month
	long_weekday
	weekday
	day
	under_day
	zero_day
	under_year_day
	zero_year_day
	hour
	hour12
	zero_hour12
	minute
	zero_minute
	second
	zero_second
	long_year
	year
	pm
	lpm
	tz
	iso8601_tz
	iso8601_seconds_tz
	iso8601_short_tz
	iso8601_colon_tz
	iso8601_colon_seconds_tz
	num_tz
	num_seconds_tz
	num_short_tz
	num_colon_tz
	num_colon_seconds_tz
	frac_second0
	frac_second9
}

struct Chunk {
	prefix string
	std    Std
	digits int // fractional-second digits
	suffix string
}

fn starts_with_lower(s string) bool {
	return s.len > 0 && s[0] >= `a` && s[0] <= `z`
}

fn is_digit_at(s string, i int) bool {
	return i < s.len && s[i] >= `0` && s[i] <= `9`
}

// next_std_chunk is Go's nextStdChunk: the prefix before the first layout
// element, the element and the rest of the layout.
fn next_std_chunk(layout_ string) Chunk {
	l := layout_
	for i := 0; i < l.len; i++ {
		c := l[i]
		match c {
			`J` {
				if l.len >= i + 3 && l[i..i + 3] == 'Jan' {
					if l.len >= i + 7 && l[i..i + 7] == 'January' {
						return Chunk{l[..i], .long_month, 0, l[i + 7..]}
					}
					if !starts_with_lower(l[i + 3..]) {
						return Chunk{l[..i], .month, 0, l[i + 3..]}
					}
				}
			}
			`M` {
				if l.len >= i + 3 {
					if l[i..i + 3] == 'Mon' {
						if l.len >= i + 6 && l[i..i + 6] == 'Monday' {
							return Chunk{l[..i], .long_weekday, 0, l[i + 6..]}
						}
						if !starts_with_lower(l[i + 3..]) {
							return Chunk{l[..i], .weekday, 0, l[i + 3..]}
						}
					}
					if l[i..i + 3] == 'MST' {
						return Chunk{l[..i], .tz, 0, l[i + 3..]}
					}
				}
			}
			`0` {
				if l.len >= i + 2 && l[i + 1] >= `1` && l[i + 1] <= `6` {
					std := [Std.none, .zero_month, .zero_day, .zero_hour12, .zero_minute, .zero_second,
						.year][int(l[i + 1] - `0`)]
					return Chunk{l[..i], std, 0, l[i + 2..]}
				}
				if l.len >= i + 3 && l[i + 1] == `0` && l[i + 2] == `2` {
					return Chunk{l[..i], .zero_year_day, 0, l[i + 3..]}
				}
			}
			`1` {
				if l.len >= i + 2 && l[i + 1] == `5` {
					return Chunk{l[..i], .hour, 0, l[i + 2..]}
				}
				return Chunk{l[..i], .num_month, 0, l[i + 1..]}
			}
			`2` {
				if l.len >= i + 4 && l[i..i + 4] == '2006' {
					return Chunk{l[..i], .long_year, 0, l[i + 4..]}
				}
				return Chunk{l[..i], .day, 0, l[i + 1..]}
			}
			`_` {
				if l.len >= i + 2 && l[i + 1] == `2` {
					if l.len >= i + 5 && l[i + 1..i + 5] == '2006' {
						return Chunk{l[..i + 1], .long_year, 0, l[i + 5..]}
					}
					return Chunk{l[..i], .under_day, 0, l[i + 2..]}
				}
				if l.len >= i + 4 && l[i + 1] == `_` && l[i + 2] == `_` && l[i + 3] == `2` {
					return Chunk{l[..i], .under_year_day, 0, l[i + 4..]}
				}
			}
			`3` {
				return Chunk{l[..i], .hour12, 0, l[i + 1..]}
			}
			`4` {
				return Chunk{l[..i], .minute, 0, l[i + 1..]}
			}
			`5` {
				return Chunk{l[..i], .second, 0, l[i + 1..]}
			}
			`P` {
				if l.len >= i + 2 && l[i + 1] == `M` {
					return Chunk{l[..i], .pm, 0, l[i + 2..]}
				}
			}
			`p` {
				if l.len >= i + 2 && l[i + 1] == `m` {
					return Chunk{l[..i], .lpm, 0, l[i + 2..]}
				}
			}
			`-` {
				if l.len >= i + 9 && l[i..i + 9] == '-07:00:00' {
					return Chunk{l[..i], .num_colon_seconds_tz, 0, l[i + 9..]}
				}
				if l.len >= i + 7 && l[i..i + 7] == '-070000' {
					return Chunk{l[..i], .num_seconds_tz, 0, l[i + 7..]}
				}
				if l.len >= i + 6 && l[i..i + 6] == '-07:00' {
					return Chunk{l[..i], .num_colon_tz, 0, l[i + 6..]}
				}
				if l.len >= i + 5 && l[i..i + 5] == '-0700' {
					return Chunk{l[..i], .num_tz, 0, l[i + 5..]}
				}
				if l.len >= i + 3 && l[i..i + 3] == '-07' {
					return Chunk{l[..i], .num_short_tz, 0, l[i + 3..]}
				}
			}
			`Z` {
				if l.len >= i + 9 && l[i..i + 9] == 'Z07:00:00' {
					return Chunk{l[..i], .iso8601_colon_seconds_tz, 0, l[i + 9..]}
				}
				if l.len >= i + 7 && l[i..i + 7] == 'Z070000' {
					return Chunk{l[..i], .iso8601_seconds_tz, 0, l[i + 7..]}
				}
				if l.len >= i + 6 && l[i..i + 6] == 'Z07:00' {
					return Chunk{l[..i], .iso8601_colon_tz, 0, l[i + 6..]}
				}
				if l.len >= i + 5 && l[i..i + 5] == 'Z0700' {
					return Chunk{l[..i], .iso8601_tz, 0, l[i + 5..]}
				}
				if l.len >= i + 3 && l[i..i + 3] == 'Z07' {
					return Chunk{l[..i], .iso8601_short_tz, 0, l[i + 3..]}
				}
			}
			`.`, `,` {
				if i + 1 < l.len && (l[i + 1] == `0` || l[i + 1] == `9`) {
					ch := l[i + 1]
					mut j := i + 1
					for j < l.len && l[j] == ch {
						j++
					}
					if !is_digit_at(l, j) {
						std := if ch == `0` { Std.frac_second0 } else { Std.frac_second9 }
						return Chunk{l[..i], std, j - (i + 1), l[j..]}
					}
				}
			}
			else {}
		}
	}
	return Chunk{l, .none, 0, ''}
}

fn pad(v i64, width int, padc u8) string {
	mut s := (if v < 0 { -v } else { v }).str()
	for s.len < width {
		s = padc.ascii_str() + s
	}
	if v < 0 {
		s = '-' + s
	}
	return s
}

fn zone_name(t Time_) string {
	l := t.location()
	if l.name == 'Local' || l.name == '' {
		if l.offset == 0 {
			return 'UTC'
		}
		return ''
	}
	return l.name
}

// format is Time_.Format for Go reference layouts.
pub fn (t Time_) format(layout_ string) string {
	mut out := []u8{}
	year, month, day := t.date()
	hour_, min, sec := t.clock()
	off := t.zone_off()
	mut l := layout_
	for l != '' {
		ch := next_std_chunk(l)
		out << ch.prefix.bytes()
		if ch.std == .none {
			break
		}
		l = ch.suffix
		match ch.std {
			.none {}
			.year {
				out << pad(i64(year % 100), 2, `0`).bytes()
			}
			.long_year {
				out << pad(i64(year), 4, `0`).bytes()
			}
			.month {
				out << long_month_names[int(month) - 1][..3].bytes()
			}
			.long_month {
				out << long_month_names[int(month) - 1].bytes()
			}
			.num_month {
				out << int(month).str().bytes()
			}
			.zero_month {
				out << pad(i64(int(month)), 2, `0`).bytes()
			}
			.weekday {
				out << long_day_names[int(t.weekday())][..3].bytes()
			}
			.long_weekday {
				out << long_day_names[int(t.weekday())].bytes()
			}
			.day {
				out << day.str().bytes()
			}
			.under_day {
				out << pad(i64(day), 2, ` `).bytes()
			}
			.zero_day {
				out << pad(i64(day), 2, `0`).bytes()
			}
			.under_year_day {
				out << pad(i64(t.year_day()), 3, ` `).bytes()
			}
			.zero_year_day {
				out << pad(i64(t.year_day()), 3, `0`).bytes()
			}
			.hour {
				out << pad(i64(hour_), 2, `0`).bytes()
			}
			.hour12 {
				mut hr := hour_ % 12
				if hr == 0 {
					hr = 12
				}
				out << hr.str().bytes()
			}
			.zero_hour12 {
				mut hr := hour_ % 12
				if hr == 0 {
					hr = 12
				}
				out << pad(i64(hr), 2, `0`).bytes()
			}
			.minute {
				out << min.str().bytes()
			}
			.zero_minute {
				out << pad(i64(min), 2, `0`).bytes()
			}
			.second {
				out << sec.str().bytes()
			}
			.zero_second {
				out << pad(i64(sec), 2, `0`).bytes()
			}
			.pm {
				out << (if hour_ >= 12 { 'PM' } else { 'AM' }).bytes()
			}
			.lpm {
				out << (if hour_ >= 12 { 'pm' } else { 'am' }).bytes()
			}
			.iso8601_tz, .iso8601_colon_tz, .iso8601_seconds_tz, .iso8601_short_tz,
			.iso8601_colon_seconds_tz, .num_tz, .num_colon_tz, .num_seconds_tz, .num_short_tz,
			.num_colon_seconds_tz {
				iso := ch.std in [.iso8601_tz, .iso8601_colon_tz, .iso8601_seconds_tz, .iso8601_short_tz,
					.iso8601_colon_seconds_tz]
				if off == 0 && iso {
					out << `Z`
					continue
				}
				mut zone := off / 60
				mut absoff := off
				if zone < 0 {
					out << `-`
					zone = -zone
					absoff = -absoff
				} else {
					out << `+`
				}
				out << pad(i64(zone / 60), 2, `0`).bytes()
				if ch.std in [.iso8601_colon_tz, .num_colon_tz, .iso8601_colon_seconds_tz,
					.num_colon_seconds_tz] {
					out << `:`
				}
				if ch.std != .num_short_tz && ch.std != .iso8601_short_tz {
					out << pad(i64(zone % 60), 2, `0`).bytes()
				}
				if ch.std in [.iso8601_seconds_tz, .num_seconds_tz, .num_colon_seconds_tz,
					.iso8601_colon_seconds_tz] {
					if ch.std == .num_colon_seconds_tz || ch.std == .iso8601_colon_seconds_tz {
						out << `:`
					}
					out << pad(i64(absoff % 60), 2, `0`).bytes()
				}
			}
			.tz {
				name := zone_name(t)
				if name != '' {
					out << name.bytes()
				} else {
					mut z := off / 60
					if z < 0 {
						out << `-`
						z = -z
					} else {
						out << `+`
					}
					out << pad(i64(z / 60), 2, `0`).bytes()
					out << pad(i64(z % 60), 2, `0`).bytes()
				}
			}
			.frac_second0, .frac_second9 {
				digits := pad(t.nsec, 9, `0`)
				mut frac := digits[..ch.digits]
				if ch.std == .frac_second9 {
					frac = digits.trim_right('0')
					if frac.len > ch.digits {
						frac = frac[..ch.digits]
					}
					if frac == '' {
						continue
					}
				}
				out << layout_[layout_.len - l.len - ch.digits - 1]
				out << frac.bytes()
			}
		}
	}
	return out.bytestr()
}

struct ParseError {
	Error
	s string
}

fn (e ParseError) msg() string {
	return e.s
}

fn parse_err(layout_ string, value string, elem string, velem string, extra string) IError {
	if extra != '' {
		return IError(ParseError{
			s: 'parsing time ' + quote(value) + extra
		})
	}
	return IError(ParseError{
		s: 'parsing time ' + quote(value) + ' as ' + quote(layout_) + ': cannot parse ' + quote(velem) +
			' as ' + quote(elem)
	})
}

fn get_num(s string, fixed bool, n int) !(int, string) {
	if !is_digit_at(s, 0) {
		return error('bad')
	}
	mut i := 0
	mut v := 0
	for i < s.len && i < n && is_digit_at(s, i) {
		v = v * 10 + int(s[i] - `0`)
		i++
	}
	if fixed && i != n {
		return error('bad')
	}
	return v, s[i..]
}

fn lookup_name(names []string, s string, short bool) !(int, string) {
	for i, nm in names {
		n := if short { nm[..3] } else { nm }
		if s.len >= n.len && s[..n.len].to_lower() == n.to_lower() {
			return i, s[n.len..]
		}
	}
	return error('bad')
}

// parse is time.Parse for the common layout elements.
pub fn parse(layout_ string, value_ string) !Time_ {
	return parse_in(layout_, value_, utc, true)
}

pub fn parse_in_location(layout_ string, value_ string, loc &Location) !Time_ {
	return parse_in(layout_, value_, loc, false)
}

struct Rfc3339Parts {
	year  int
	month int
	day   int
	hour  int
	min   int
	sec   int
	nsec  int
	off   int
	z     bool // 'Z' suffix
}

@[inline]
fn dig2(v string, i int) int {
	a, b := v[i], v[i + 1]
	if a < `0` || a > `9` || b < `0` || b > `9` {
		return -1
	}
	return int(a - `0`) * 10 + int(b - `0`)
}

// rfc3339_fast parses the canonical RFC 3339 form
// (2006-01-02T15:04:05[.frac](Z|+07:00)); anything else is left to the
// general layout-driven parser (as Go's own parseRFC3339 fast path does).
fn rfc3339_fast(v string) ?Rfc3339Parts {
	if v.len < 20 || v[4] != `-` || v[7] != `-` || v[10] != `T` || v[13] != `:` || v[16] != `:` {
		return none
	}
	y1, y2 := dig2(v, 0), dig2(v, 2)
	mo, d, h, mi, sc := dig2(v, 5), dig2(v, 8), dig2(v, 11), dig2(v, 14), dig2(v, 17)
	// same ranges as Go: anything else goes to the general parser, which
	// reports the error
	if y1 < 0 || y2 < 0 || mo < 1 || mo > 12 || d < 1 || h < 0 || h > 23 || mi < 0 || mi > 59
		|| sc < 0 || sc > 59 {
		return none
	}
	mut i := 19
	mut ns := 0
	if v[i] == `.` {
		mut j := i + 1
		for j < v.len && v[j] >= `0` && v[j] <= `9` {
			j++
		}
		if j == i + 1 {
			return none
		}
		ns = frac_nanos(v[i + 1..j])
		i = j
	}
	if i == v.len - 1 && v[i] == `Z` {
		return Rfc3339Parts{y1 * 100 + y2, mo, d, h, mi, sc, ns, 0, true}
	}
	if i + 6 != v.len || (v[i] != `+` && v[i] != `-`) || v[i + 3] != `:` {
		return none
	}
	hh, mm := dig2(v, i + 1), dig2(v, i + 4)
	if hh < 0 || mm < 0 || hh > 24 || mm > 60 {
		return none
	}
	sign := if v[i] == `-` { -1 } else { 1 }
	return Rfc3339Parts{y1 * 100 + y2, mo, d, h, mi, sc, ns, sign * (hh * 3600 + mm * 60), false}
}

fn parse_in(layout_ string, value_ string, loc &Location, utc_default bool) !Time_ {
	if layout_ == rfc3339 || layout_ == rfc3339_nano {
		if p := rfc3339_fast(value_) {
			if p.day <= days_in(Month(p.month), p.year) {
				// same zone choice as the general path below
				if p.z {
					return date(p.year, Month(p.month), p.day, p.hour, p.min, p.sec, p.nsec, utc)
				}
				zl := if p.off == local.offset && !utc_default {
					local
				} else {
					fixed_zone('', p.off)
				}
				return date(p.year, Month(p.month), p.day, p.hour, p.min, p.sec, p.nsec, zl)
			}
		}
	}
	mut l := layout_
	mut v := value_
	mut year := 1
	mut month := 1
	mut day := 1
	mut hour_ := 0
	mut min := 0
	mut sec := 0
	mut nsec := 0
	mut pm_set := false
	mut pm := false
	mut z_off := 0
	mut has_zone := false
	mut zname := ''
	for {
		ch := next_std_chunk(l)
		stdstr := l[ch.prefix.len..l.len - ch.suffix.len]
		if !v.starts_with(ch.prefix) {
			return parse_err(layout_, value_, ch.prefix, v, '')
		}
		v = v[ch.prefix.len..]
		if ch.std == .none {
			if v.len != 0 {
				return parse_err(layout_, value_, '', '', ': extra text: ' + quote(v))
			}
			break
		}
		l = ch.suffix
		hold := v
		match ch.std {
			.year {
				if v.len < 2 {
					return parse_err(layout_, value_, stdstr, hold, '')
				}
				y, rest := get_num(v, true, 2) or { return parse_err(layout_, value_, stdstr, hold, '') }
				year = if y >= 69 { y + 1900 } else { y + 2000 }
				v = rest
			}
			.long_year {
				y, rest := get_num(v, true, 4) or { return parse_err(layout_, value_, stdstr, hold, '') }
				year = y
				v = rest
			}
			.month, .long_month {
				m, rest := lookup_name(long_month_names, v, ch.std == .month) or {
					return parse_err(layout_, value_, stdstr, hold, '')
				}
				month = m + 1
				v = rest
			}
			.num_month, .zero_month {
				m, rest := get_num(v, ch.std == .zero_month, 2) or {
					return parse_err(layout_, value_, stdstr, hold, '')
				}
				if m < 1 || m > 12 {
					return parse_err(layout_, value_, '', '', ': month out of range')
				}
				month = m
				v = rest
			}
			.weekday, .long_weekday {
				_, rest := lookup_name(long_day_names, v, ch.std == .weekday) or {
					return parse_err(layout_, value_, stdstr, hold, '')
				}
				v = rest
			}
			.day, .under_day, .zero_day {
				if ch.std == .under_day && v.len > 0 && v[0] == ` ` {
					v = v[1..]
				}
				d, rest := get_num(v, ch.std == .zero_day, 2) or {
					return parse_err(layout_, value_, stdstr, hold, '')
				}
				day = d
				v = rest
			}
			.hour {
				h, rest := get_num(v, false, 2) or { return parse_err(layout_, value_, stdstr, hold, '') }
				if h > 23 {
					return parse_err(layout_, value_, '', '', ': hour out of range')
				}
				hour_ = h
				v = rest
			}
			.hour12, .zero_hour12 {
				h, rest := get_num(v, ch.std == .zero_hour12, 2) or {
					return parse_err(layout_, value_, stdstr, hold, '')
				}
				hour_ = h
				v = rest
			}
			.minute, .zero_minute {
				m, rest := get_num(v, ch.std == .zero_minute, 2) or {
					return parse_err(layout_, value_, stdstr, hold, '')
				}
				if m > 59 {
					return parse_err(layout_, value_, '', '', ': minute out of range')
				}
				min = m
				v = rest
			}
			.second, .zero_second {
				s, rest := get_num(v, ch.std == .zero_second, 2) or {
					return parse_err(layout_, value_, stdstr, hold, '')
				}
				if s > 59 {
					return parse_err(layout_, value_, '', '', ': second out of range')
				}
				sec = s
				v = rest
				// a fractional second in the value even if not in the layout
				if v.len >= 2 && (v[0] == `.` || v[0] == `,`) && is_digit_at(v, 1) {
					nx := next_std_chunk(l)
					if nx.prefix == '' && (nx.std == .frac_second0 || nx.std == .frac_second9) {
						continue
					}
					mut j := 1
					for j < v.len && is_digit_at(v, j) {
						j++
					}
					nsec = frac_nanos(v[1..j])
					v = v[j..]
				}
			}
			.pm, .lpm {
				if v.len < 2 {
					return parse_err(layout_, value_, stdstr, hold, '')
				}
				p := v[..2].to_upper()
				if p == 'PM' {
					pm = true
				} else if p != 'AM' {
					return parse_err(layout_, value_, stdstr, hold, '')
				}
				pm_set = true
				v = v[2..]
			}
			.iso8601_tz, .iso8601_colon_tz, .iso8601_seconds_tz, .iso8601_short_tz,
			.iso8601_colon_seconds_tz, .num_tz, .num_short_tz, .num_colon_tz, .num_seconds_tz,
			.num_colon_seconds_tz {
				iso := ch.std in [.iso8601_tz, .iso8601_colon_tz, .iso8601_seconds_tz, .iso8601_short_tz,
					.iso8601_colon_seconds_tz]
				if iso && v.len >= 1 && v[0] == `Z` {
					v = v[1..]
					has_zone = true
					zname = 'UTC'
					z_off = 0
					continue
				}
				if v.len < 3 || (v[0] != `+` && v[0] != `-`) {
					return parse_err(layout_, value_, stdstr, hold, '')
				}
				sign := if v[0] == `-` { -1 } else { 1 }
				hh, r1 := get_num(v[1..], true, 2) or { return parse_err(layout_, value_, stdstr, hold, '') }
				mut rest := r1
				mut mm := 0
				mut ss := 0
				colon := ch.std in [.iso8601_colon_tz, .iso8601_colon_seconds_tz, .num_colon_tz,
					.num_colon_seconds_tz]
				if ch.std != .num_short_tz && ch.std != .iso8601_short_tz {
					// Go: the colon forms need the colon, the others reject it
					if colon {
						if rest.len == 0 || rest[0] != `:` {
							return parse_err(layout_, value_, stdstr, hold, '')
						}
						rest = rest[1..]
					}
					mm, rest = get_num(rest, true, 2) or {
						return parse_err(layout_, value_, stdstr, hold, '')
					}
				}
				if ch.std in [.iso8601_seconds_tz, .num_seconds_tz, .num_colon_seconds_tz,
					.iso8601_colon_seconds_tz] {
					if colon {
						if rest.len == 0 || rest[0] != `:` {
							return parse_err(layout_, value_, stdstr, hold, '')
						}
						rest = rest[1..]
					}
					ss, rest = get_num(rest, true, 2) or {
						return parse_err(layout_, value_, stdstr, hold, '')
					}
				}
				if hh > 24 || mm > 60 || ss > 60 {
					return parse_err(layout_, value_, '', '', ': time zone offset out of range')
				}
				z_off = sign * (hh * 3600 + mm * 60 + ss)
				has_zone = true
				v = rest
			}
			.tz {
				mut j := 0
				for j < v.len && v[j] >= `A` && v[j] <= `Z` {
					j++
				}
				if j < 3 {
					return parse_err(layout_, value_, stdstr, hold, '')
				}
				zname = v[..j]
				v = v[j..]
			}
			.frac_second0, .frac_second9 {
				// Go: .999 needs a separator and at least one digit, else
				// the fraction is omitted and the separator stays in v
				if ch.std == .frac_second9 && (v.len < 2 || !is_digit_at(v, 1)) {
					continue
				}
				if v.len < 1 || (v[0] != `.` && v[0] != `,`) {
					if ch.std == .frac_second9 {
						continue
					}
					return parse_err(layout_, value_, stdstr, hold, '')
				}
				mut j := 1
				for j < v.len && is_digit_at(v, j) {
					j++
				}
				if ch.std == .frac_second0 && j - 1 != ch.digits {
					return parse_err(layout_, value_, stdstr, hold, '')
				}
				nsec = frac_nanos(v[1..j])
				v = v[j..]
			}
			else {
				return parse_err(layout_, value_, stdstr, hold, '')
			}
		}
	}
	if pm_set {
		if pm && hour_ < 12 {
			hour_ += 12
		} else if !pm && hour_ == 12 {
			hour_ = 0
		}
	}
	if day < 1 || day > days_in(Month(month), year) {
		return parse_err(layout_, value_, '', '', ': day out of range')
	}
	if has_zone {
		mut zl := fixed_zone(zname, z_off)
		if z_off == 0 && zname == 'UTC' {
			zl = utc
		} else if z_off == local.offset && !utc_default {
			zl = local
		} else if zname == '' {
			zl = fixed_zone('', z_off)
		}
		return date(year, Month(month), day, hour_, min, sec, nsec, zl)
	}
	if zname != '' {
		if zname == 'UTC' {
			return date(year, Month(month), day, hour_, min, sec, nsec, utc)
		}
		return date(year, Month(month), day, hour_, min, sec, nsec, fixed_zone(zname, 0))
	}
	return date(year, Month(month), day, hour_, min, sec, nsec, loc)
}

fn frac_nanos(digits string) int {
	mut ns := 0
	for i in 0 .. 9 {
		ns *= 10
		if i < digits.len {
			ns += int(digits[i] - `0`)
		}
	}
	return ns
}

fn days_in(m Month, year int) int {
	if m == 2 {
		if (year % 4 == 0 && year % 100 != 0) || year % 400 == 0 {
			return 29
		}
		return 28
	}
	return [31, 28, 31, 30, 31, 30, 31, 31, 30, 31, 30, 31][int(m) - 1]
}

// append_format is Time.AppendFormat.
pub fn (t Time_) append_format(b []u8, layout string) []u8 {
	mut out := b.clone()
	out << t.format(layout).bytes()
	return out
}
