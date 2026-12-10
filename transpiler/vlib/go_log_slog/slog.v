// Shim for Go's log/slog package: Level, Kind, Value, Attr, Record, the
// Handler interface, Logger and a default text handler on stderr. Values
// keep one field per kind instead of Go's packed representation.
module go_log_slog

import strings
import go2v
import go_context
import go_time
import go_io

pub type Level = int

pub const level_debug = Level(-4)
pub const level_info = Level(0)
pub const level_warn = Level(4)
pub const level_error = Level(8)

fn level_part(base string, d int) string {
	if d == 0 {
		return base
	}
	if d > 0 {
		return '${base}+${d}'
	}
	return '${base}${d}'
}

pub fn (l Level) str() string {
	if l < level_info {
		return level_part('DEBUG', int(l - level_debug))
	}
	if l < level_warn {
		return level_part('INFO', int(l - level_info))
	}
	if l < level_error {
		return level_part('WARN', int(l - level_warn))
	}
	return level_part('ERROR', int(l - level_error))
}

pub fn (l Level) level() Level {
	return l
}

pub fn (l Level) marshal_text() ![]u8 {
	return l.str().bytes()
}

pub fn (l Level) marshal_json() ![]u8 {
	return ('"' + l.str() + '"').bytes()
}

// unmarshal_text parses DEBUG/INFO/WARN/ERROR with an optional +N/-N offset.
pub fn (mut l Level) unmarshal_text(data []u8) ! {
	s := data.bytestr()
	mut name := s
	mut off := 0
	i := s.index_any('+-')
	if i >= 0 {
		name = s[..i]
		off = s[i..].int()
	}
	base := match name.to_upper() {
		'DEBUG' { level_debug }
		'INFO' { level_info }
		'WARN' { level_warn }
		'ERROR' { level_error }
		else { return error('slog: level string ${s}: unknown name') }
	}
	l = Level(int(base) + off)
}

pub type Kind = int

pub const kind_any = Kind(0)
pub const kind_bool = Kind(1)
pub const kind_duration = Kind(2)
pub const kind_float64 = Kind(3)
pub const kind_int64 = Kind(4)
pub const kind_string = Kind(5)
pub const kind_time = Kind(6)
pub const kind_uint64 = Kind(7)
pub const kind_group = Kind(8)
pub const kind_log_valuer = Kind(9)

const kind_names = ['Any', 'Bool', 'Duration', 'Float64', 'Int64', 'String', 'Time', 'Uint64',
	'Group', 'LogValuer']

pub fn (k Kind) str() string {
	if k >= 0 && int(k) < kind_names.len {
		return kind_names[int(k)]
	}
	return '<unknown slog.Kind>'
}

pub interface LogValuer {
	log_value() Value
}

pub struct Value {
pub mut:
	k  Kind
	s  string
	i  i64
	u  u64
	f  f64
	b  bool
	t  go_time.Time_
	g  []Attr
	a  go2v.Any = go2v.Any(go2v.Nil{})
	lv ?LogValuer
}

pub struct Attr {
pub mut:
	key   string
	value Value
}

pub fn string_value(v string) Value {
	return Value{
		k: kind_string
		s: v
	}
}

pub fn int_value(v int) Value {
	return Value{
		k: kind_int64
		i: i64(v)
	}
}

pub fn int64_value(v i64) Value {
	return Value{
		k: kind_int64
		i: v
	}
}

pub fn uint64_value(v u64) Value {
	return Value{
		k: kind_uint64
		u: v
	}
}

pub fn float64_value(v f64) Value {
	return Value{
		k: kind_float64
		f: v
	}
}

pub fn bool_value(v bool) Value {
	return Value{
		k: kind_bool
		b: v
	}
}

pub fn duration_value(v go_time.Duration_) Value {
	return Value{
		k: kind_duration
		i: i64(v)
	}
}

pub fn time_value(v go_time.Time_) Value {
	return Value{
		k: kind_time
		t: v
	}
}

pub fn group_value(as_ ...Attr) Value {
	mut kept := []Attr{}
	for a in as_ {
		if !(a.value.k == kind_group && a.value.g.len == 0) {
			kept << a
		}
	}
	return Value{
		k: kind_group
		g: kept
	}
}

pub fn any_value(v go2v.Any) Value {
	if v is string {
		return string_value(v)
	}
	if v is int {
		return int64_value(i64(v))
	}
	if v is i64 {
		return int64_value(v)
	}
	if v is i8 {
		return int64_value(i64(v))
	}
	if v is i16 {
		return int64_value(i64(v))
	}
	if v is i32 {
		return int64_value(i64(v))
	}
	if v is u8 {
		return uint64_value(u64(v))
	}
	if v is u16 {
		return uint64_value(u64(v))
	}
	if v is u32 {
		return uint64_value(u64(v))
	}
	if v is u64 {
		return uint64_value(v)
	}
	if v is f64 {
		return float64_value(v)
	}
	if v is f32 {
		return float64_value(f64(v))
	}
	if v is bool {
		return bool_value(v)
	}
	if v is go_time.Duration_ {
		return duration_value(v)
	}
	if v is go_time.Time_ {
		return time_value(v)
	}
	if v is []Attr {
		return group_value(...v)
	}
	if v is Kind {
		return Value{
			a: v
		}
	}
	if v is Value {
		return v
	}
	if v is LogValuer {
		return Value{
			k:  kind_log_valuer
			lv: v
			a:  v
		}
	}
	return Value{
		a: v
	}
}

pub fn (v Value) kind() Kind {
	return v.k
}

pub fn (v Value) any_() go2v.Any {
	return match v.k {
		kind_string { go2v.Any(v.s) }
		kind_int64 { go2v.Any(v.i) }
		kind_uint64 { go2v.Any(v.u) }
		kind_float64 { go2v.Any(v.f) }
		kind_bool { go2v.Any(v.b) }
		kind_duration { go2v.Any(go_time.Duration_(v.i)) }
		kind_time { go2v.Any(v.t) }
		kind_group { go2v.Any(v.g) }
		else { v.a }
	}
}

fn kind_panic(want string, v Value) {
	panic('Value kind is ${v.k}, not ${want}')
}

pub fn (v Value) int64() i64 {
	if v.k != kind_int64 {
		kind_panic('Int64', v)
	}
	return v.i
}

pub fn (v Value) uint64() u64 {
	if v.k != kind_uint64 {
		kind_panic('Uint64', v)
	}
	return v.u
}

pub fn (v Value) float64() f64 {
	if v.k != kind_float64 {
		kind_panic('Float64', v)
	}
	return v.f
}

pub fn (v Value) bool_() bool {
	if v.k != kind_bool {
		kind_panic('Bool', v)
	}
	return v.b
}

pub fn (v Value) duration() go_time.Duration_ {
	if v.k != kind_duration {
		kind_panic('Duration', v)
	}
	return go_time.Duration_(v.i)
}

pub fn (v Value) time_() go_time.Time_ {
	if v.k != kind_time {
		kind_panic('Time', v)
	}
	return v.t
}

pub fn (v Value) group() []Attr {
	if v.k != kind_group {
		kind_panic('Group', v)
	}
	return v.g
}

pub fn (v Value) log_valuer() LogValuer {
	return v.lv or { panic('Value kind is ${v.k}, not LogValuer') }
}

// resolve calls LogValue on a LogValuer repeatedly (at most 100 times).
pub fn (v Value) resolve() Value {
	mut cur := v
	for _ in 0 .. 100 {
		if cur.k != kind_log_valuer {
			return cur
		}
		lv := cur.lv or { return cur }
		cur = lv.log_value()
	}
	return string_value('LogValue called too many times on Value of type ...')
}

pub fn (v Value) str() string {
	return match v.k {
		kind_string { v.s }
		kind_int64 { v.i.str() }
		kind_uint64 { v.u.str() }
		kind_float64 { go2v.fmt_any_fallback(go2v.Any(v.f), `v`, false) }
		kind_bool { v.b.str() }
		kind_duration { go_time.Duration_(v.i).str() }
		kind_time { v.t.str() }
		kind_group { '[' + v.g.map(it.str()).join(' ') + ']' }
		else { go2v.fmt_any_fallback(v.a, `v`, true) }
	}
}

pub fn (a Attr) str() string {
	return '${a.key}=${a.value.str()}'
}

pub fn string_(key string, v string) Attr {
	return Attr{key, string_value(v)}
}

pub fn int_(key string, v int) Attr {
	return Attr{key, int_value(v)}
}

pub fn int64(key string, v i64) Attr {
	return Attr{key, int64_value(v)}
}

pub fn uint64(key string, v u64) Attr {
	return Attr{key, uint64_value(v)}
}

pub fn float64(key string, v f64) Attr {
	return Attr{key, float64_value(v)}
}

pub fn bool_(key string, v bool) Attr {
	return Attr{key, bool_value(v)}
}

pub fn duration(key string, v go_time.Duration_) Attr {
	return Attr{key, duration_value(v)}
}

pub fn time_(key string, v go_time.Time_) Attr {
	return Attr{key, time_value(v)}
}

pub fn any_(key string, v go2v.Any) Attr {
	return Attr{key, any_value(v)}
}

pub fn group(key string, args ...go2v.Any) Attr {
	return Attr{key, group_value(...args_to_attrs(args))}
}

const bad_key = '!BADKEY'

fn args_to_attrs(args []go2v.Any) []Attr {
	mut out := []Attr{}
	mut i := 0
	for i < args.len {
		x := args[i]
		if x is Attr {
			out << x
			i++
			continue
		}
		if x is string {
			if i + 1 < args.len {
				out << Attr{x, any_value(args[i + 1])}
				i += 2
				continue
			}
			out << Attr{bad_key, string_value(x)}
			i++
			continue
		}
		out << Attr{bad_key, any_value(x)}
		i++
	}
	return out
}

pub struct Record {
pub mut:
	time_   go_time.Time_
	message string
	level   Level
	pc      usize
	attrs_  []Attr
}

pub fn new_record(t go_time.Time_, level Level, msg string, pc usize) Record {
	return Record{
		time_:   t
		message: msg
		level:   level
		pc:      pc
	}
}

pub fn (r Record) attrs(f fn (Attr) bool) {
	for a in r.attrs_ {
		if !f(a) {
			return
		}
	}
}

pub fn (r Record) num_attrs() int {
	return r.attrs_.len
}

pub fn (mut r Record) add_attrs(as_ ...Attr) {
	for a in as_ {
		if !(a.value.k == kind_group && a.value.g.len == 0) {
			r.attrs_ << a
		}
	}
}

pub fn (mut r Record) add(args ...go2v.Any) {
	r.add_attrs(...args_to_attrs(args))
}

pub fn (r Record) clone() Record {
	mut c := r
	c.attrs_ = r.attrs_.clone()
	return c
}

pub interface Handler {
mut:
	enabled(ctx go_context.Context, level Level) bool
	handle(ctx go_context.Context, r Record) !
	with_attrs(attrs []Attr) Handler
	with_group(name string) Handler
}

// TextHandler is the default handler: `date time LEVEL msg k=v ...` on
// stderr, like slog's defaultHandler over the log package.
@[heap]
pub struct TextHandler {
pub mut:
	attrs  []Attr
	prefix string
	min    Level
	// set by new_text_handler: slog.TextHandler's key=value format on w
	w     ?go_io.Writer
	level ?Leveler
}

// Leveler is slog.Leveler.
pub interface Leveler {
	level() Level
}

// HandlerOptions is slog.HandlerOptions.
pub struct HandlerOptions {
pub mut:
	add_source   bool
	level        ?Leveler
	replace_attr ?fn ([]string, Attr) Attr
}

// new_text_handler is slog.NewTextHandler.
pub fn new_text_handler(w go_io.Writer, opts &HandlerOptions) &TextHandler {
	mut h := &TextHandler{
		w: w
	}
	if !isnil(opts) {
		h.level = opts.level
	}
	return h
}

fn text_quote(s string) string {
	if s.len == 0 {
		return '""'
	}
	for c in s {
		if c <= ` ` || c == `=` || c == `"` || c >= 0x7f {
			return '"' + s.replace('\\', '\\\\').replace('"', '\\"').replace('\n', '\\n').replace('\t', '\\t') + '"'
		}
	}
	return s
}

pub fn (h &TextHandler) enabled(ctx go_context.Context, level Level) bool {
	if lv := h.level {
		return level >= lv.level()
	}
	return level >= h.min
}

fn (h &TextHandler) put(mut b strings.Builder, a Attr, prefix string) {
	v := a.value.resolve()
	if v.k == kind_group {
		for g in v.g {
			h.put(mut b, g, prefix + a.key + '.')
		}
		return
	}
	b.write_string(' ' + prefix + a.key + '=' + v.str())
}

pub fn (mut h TextHandler) handle(ctx go_context.Context, r Record) ! {
	if mut w := h.w {
		mut b := strings.new_builder(64)
		if !r.time_.is_zero() {
			b.write_string('time=' + r.time_.format('2006-01-02T15:04:05.000Z07:00') + ' ')
		}
		b.write_string('level=' + r.level.str() + ' msg=' + text_quote(r.message))
		for a in h.attrs {
			v := a.value.resolve()
			b.write_string(' ' + a.key + '=' + text_quote(v.str()))
		}
		for a in r.attrs_ {
			v := a.value.resolve()
			b.write_string(' ' + h.prefix + a.key + '=' + text_quote(v.str()))
		}
		b.write_string('\n')
		w.write(b.str().bytes())!
		return
	}
	mut b := strings.new_builder(64)
	b.write_string(r.level.str() + ' ' + r.message)
	for a in h.attrs {
		h.put(mut b, a, '')
	}
	for a in r.attrs_ {
		h.put(mut b, a, h.prefix)
	}
	go2v.log_print(b.str())
}

pub fn (h &TextHandler) with_attrs(attrs []Attr) Handler {
	mut h2 := &TextHandler{
		attrs:  h.attrs.clone()
		prefix: h.prefix
		min:    h.min
		w:      h.w
		level:  h.level
	}
	for a in attrs {
		h2.attrs << Attr{h.prefix + a.key, a.value}
	}
	return h2
}

pub fn (h &TextHandler) with_group(name string) Handler {
	return &TextHandler{
		attrs:  h.attrs.clone()
		prefix: h.prefix + name + '.'
		min:    h.min
		w:      h.w
		level:  h.level
	}
}

@[heap]
pub struct Logger {
pub mut:
	h Handler
}

pub fn new(h Handler) &Logger {
	return &Logger{
		h: h
	}
}

pub fn (l &Logger) handler() Handler {
	return l.h
}

pub fn (l &Logger) enabled(ctx go_context.Context, level Level) bool {
	mut h := l.h
	return h.enabled(ctx, level)
}

pub fn (l &Logger) with(args ...go2v.Any) &Logger {
	if args.len == 0 {
		return l
	}
	mut h := l.h
	return &Logger{
		h: h.with_attrs(args_to_attrs(args))
	}
}

pub fn (l &Logger) with_group(name string) &Logger {
	if name == '' {
		return l
	}
	mut h := l.h
	return &Logger{
		h: h.with_group(name)
	}
}

fn (l &Logger) emit(ctx go_context.Context, level Level, msg string, args []go2v.Any) {
	mut h := l.h
	if !h.enabled(ctx, level) {
		return
	}
	mut r := new_record(go_time.now(), level, msg, 0)
	r.add_attrs(...args_to_attrs(args))
	h.handle(ctx, r) or {}
}

pub fn (l &Logger) log_(ctx go_context.Context, level Level, msg string, args ...go2v.Any) {
	l.emit(ctx, level, msg, args)
}

pub fn (l &Logger) log_attrs(ctx go_context.Context, level Level, msg string, attrs ...Attr) {
	mut h := l.h
	if !h.enabled(ctx, level) {
		return
	}
	mut r := new_record(go_time.now(), level, msg, 0)
	r.add_attrs(...attrs)
	h.handle(ctx, r) or {}
}

pub fn (l &Logger) debug(msg string, args ...go2v.Any) {
	l.emit(go_context.background(), level_debug, msg, args)
}

pub fn (l &Logger) info(msg string, args ...go2v.Any) {
	l.emit(go_context.background(), level_info, msg, args)
}

pub fn (l &Logger) warn(msg string, args ...go2v.Any) {
	l.emit(go_context.background(), level_warn, msg, args)
}

pub fn (l &Logger) error_(msg string, args ...go2v.Any) {
	l.emit(go_context.background(), level_error, msg, args)
}

pub fn (l &Logger) debug_context(ctx go_context.Context, msg string, args ...go2v.Any) {
	l.emit(ctx, level_debug, msg, args)
}

pub fn (l &Logger) info_context(ctx go_context.Context, msg string, args ...go2v.Any) {
	l.emit(ctx, level_info, msg, args)
}

pub fn (l &Logger) warn_context(ctx go_context.Context, msg string, args ...go2v.Any) {
	l.emit(ctx, level_warn, msg, args)
}

pub fn (l &Logger) error_context(ctx go_context.Context, msg string, args ...go2v.Any) {
	l.emit(ctx, level_error, msg, args)
}

__global slog_default_logger = &Logger{
	h: &TextHandler{}
}

pub fn default_() &Logger {
	return slog_default_logger
}

pub fn default() &Logger {
	return slog_default_logger
}

pub fn set_default(l &Logger) {
	slog_default_logger = l
}

pub fn debug(msg string, args ...go2v.Any) {
	slog_default_logger.emit(go_context.background(), level_debug, msg, args)
}

pub fn info(msg string, args ...go2v.Any) {
	slog_default_logger.emit(go_context.background(), level_info, msg, args)
}

pub fn warn(msg string, args ...go2v.Any) {
	slog_default_logger.emit(go_context.background(), level_warn, msg, args)
}

pub fn error_(msg string, args ...go2v.Any) {
	slog_default_logger.emit(go_context.background(), level_error, msg, args)
}

pub fn log_(ctx go_context.Context, level Level, msg string, args ...go2v.Any) {
	slog_default_logger.emit(ctx, level, msg, args)
}

pub fn with(args ...go2v.Any) &Logger {
	return slog_default_logger.with(...args)
}

// go2v_stringer marks fmt.Stringer implementers (see go2v.Stringer).
pub fn (_ Level) go2v_stringer() {}

// go2v_any_anchor makes V generate the go2v.Any conversions of these
// types (needed when an interface holding them converts to go2v.Any).
pub fn go2v_any_anchor() []go2v.Any {
	return [go2v.Any(Level(0))]
}

// DiscardHandler (slog.DiscardHandler) drops every record.
@[heap]
pub struct DiscardHandlerT {}

pub fn (h &DiscardHandlerT) enabled(ctx go_context.Context, level Level) bool {
	return false
}

pub fn (mut h DiscardHandlerT) handle(ctx go_context.Context, r Record) ! {
}

pub fn (h &DiscardHandlerT) with_attrs(attrs []Attr) Handler {
	return &DiscardHandlerT{}
}

pub fn (h &DiscardHandlerT) with_group(name string) Handler {
	return &DiscardHandlerT{}
}

pub const discard_handler = Handler(&DiscardHandlerT{})

// V 0.5.3 dispatches interface methods only to types some reachable code
// casts to the interface: keep go2v's dynamic Stringer checks working.
fn go2v_keep_shim_casts() {
	_ = go2v.Stringer(Level(0))
}

const go2v_keep_shim_casts_ref = voidptr(go2v_keep_shim_casts)
