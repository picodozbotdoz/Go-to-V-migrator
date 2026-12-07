// Shim for Go's reflect package.
//
// Go reflection needs run-time type information V does not keep, so go2v
// generates a descriptor (RType) for every type a translated package
// declares or uses, and registers it under its V type index at module init
// (see transpiler/reflect.go). Values are a descriptor plus a pointer to
// the bytes of the value; struct fields are reached by their C offsets,
// slices through V's uniform array header, and everything type-specific
// (zeroing, boxing into go2v.Any, map access, interface conversion) goes
// through small functions stored in the descriptor.
module go_reflect

import go2v
import strings
import sync

pub type Kind = u64

pub const invalid = Kind(0)

const kind_names = ['invalid', 'bool', 'int', 'int8', 'int16', 'int32', 'int64', 'uint', 'uint8',
	'uint16', 'uint32', 'uint64', 'uintptr', 'float32', 'float64', 'complex64', 'complex128',
	'array', 'chan', 'func', 'interface', 'map', 'ptr', 'slice', 'string', 'struct',
	'unsafe.Pointer']

const k_bool = Kind(1)
const k_int = Kind(2)
const k_int8 = Kind(3)
const k_int16 = Kind(4)
const k_int32 = Kind(5)
const k_int64 = Kind(6)
const k_uint = Kind(7)
const k_uint8 = Kind(8)
const k_uint16 = Kind(9)
const k_uint32 = Kind(10)
const k_uint64 = Kind(11)
const k_uintptr = Kind(12)
const k_float32 = Kind(13)
const k_float64 = Kind(14)
const k_array = Kind(17)
const k_chan = Kind(18)
const k_func = Kind(19)
const k_interface = Kind(20)
const k_map = Kind(21)
const k_ptr = Kind(22)
const k_slice = Kind(23)
const k_string = Kind(24)
const k_struct = Kind(25)
const k_unsafe_pointer = Kind(26)

pub fn (k Kind) str() string {
	if int(k) < kind_names.len {
		if k == k_ptr {
			return 'ptr'
		}
		return kind_names[int(k)]
	}
	return 'kind' + u64(k).str()
}

pub fn (k Kind) go2v_stringer() {}

// RField describes one struct field.
pub struct RField {
pub:
	name     string
	pkg_path string // empty for exported fields
	typ      int    // V type index of the field type
	offset   int
	tag      string
	embedded bool
}

// fields_of unpacks generated field descriptors: per field
// "name\x1fpkg_path\x1ftag\x1fembedded\x1e" in packed, and the type index
// and offset pairs in nums.
pub fn fields_of(packed string, nums []int) []RField {
	mut out := []RField{cap: nums.len / 2}
	mut start := 0
	mut i := 0
	for j in 0 .. packed.len {
		if packed[j] != 0x1e {
			continue
		}
		parts := packed[start..j].split('\x1f')
		out << RField{
			name:     parts[0]
			pkg_path: parts[1]
			typ:      nums[2 * i]
			offset:   nums[2 * i + 1]
			tag:      parts[2]
			embedded: parts[3] == '1'
		}
		start = j + 1
		i++
	}
	return out
}

// fields_ is the field list of a struct descriptor, unpacked on first use.
fn (t &RType) fields_() []RField {
	if t.fpacked == '' {
		return t.fields
	}
	fields_mu.lock()
	if !t.funpacked {
		unsafe {
			mut m := t
			m.fields = fields_of(t.fpacked, t.fnums)
			m.funpacked = true
		}
	}
	fields_mu.unlock()
	return t.fields
}

// RType is the descriptor of one Go type. Function fields are filled by
// the generated registration code for the kinds that need them.
@[heap]
pub struct RType {
pub mut:
	kind      Kind
	idx       int // V type index of the value form
	box_idx   int // pointers: type index of the go2v pointer box in interfaces
	name_     string
	pkg_path_ string
	str_      string
	size      int
	elem_idx  int
	key_idx   int
	len_      int
	fields    []RField
	// generated struct descriptors give the packed form (see fields_of);
	// fields_() unpacks it on first use, not at program start
	fpacked   string
	fnums     []int
	funpacked bool
	methods   []string // exported method signatures "Name(params) results", sorted
	comparable_ bool
	// fn fields of hand-written descriptors (generated ones use the *_id
	// fields below): one pointer instead of 12 per descriptor keeps ~1 MB
	// of the ~9,000 descriptors out of the scanned heap
	fns &RFns = unsafe { nil }
	// generated descriptors set rtd (the module dispatcher) and the *_id
	// fields instead of the fn fields
	rtd          RtDispatch = unsafe { nil }
	zero_fn_id   int
	to_any_id    int
	from_any_id  int
	map_len_id   int
	map_get_id   int
	map_set_id   int
	map_del_id   int
	map_keys_id  int
	map_new_id   int
	iface_get_id int
	iface_set_id int
	call0_id     int
	opaque    bool // any_desc: a V-native value held as its Any
	ptr_to    int // index of the pointer type *T when registered
	slice_of  int // index of []T when registered
}

// RFns holds the fn fields of a hand-written descriptor.
pub struct RFns {
pub mut:
	zero_fn   fn (voidptr)                    = unsafe { nil }
	to_any    fn (voidptr) go2v.Any           = unsafe { nil }
	from_any  fn (go2v.Any, voidptr)          = unsafe { nil }
	map_len   fn (voidptr) int                = unsafe { nil }
	map_get   fn (voidptr, voidptr, voidptr) bool = unsafe { nil }
	map_set   fn (voidptr, voidptr, voidptr)  = unsafe { nil }
	map_del   fn (voidptr, voidptr)           = unsafe { nil }
	map_keys  fn (voidptr) []voidptr          = unsafe { nil }
	map_new   fn (voidptr)                    = unsafe { nil }
	iface_get fn (voidptr) go2v.Any           = unsafe { nil }
	iface_set fn (voidptr, go2v.Any) bool     = unsafe { nil }
	// call0 calls an exported zero-argument method by name on the value
	// at p (none: no such method); results are boxed
	call0     fn (voidptr, string) ?[]go2v.Any = unsafe { nil }
}

// type_reg is indexed by V type index (dense small ints): a plain array is
// much cheaper than a map for the thousands of descriptors registered at
// startup. type_by_name is filled lazily from named_pending on the first
// lookup by name (rare: synthesized pointer/slice/array descriptors), so
// read it only through name_get. named_pending holds at most one entry per
// registered descriptor (all of which type_keep keeps alive anyway).
// type_reg's buffer is pointer-free GC memory: it has a slot for every V
// type index up to the largest registered one (~200k slots, 2 MB for
// picoclaw), almost all empty. As a scanned array it was marked on every
// collection and counted twice in Boehm's collection trigger, which let
// the heap grow by 4 MB more; type_keep keeps the descriptors alive.
__global type_reg = unsafe { &voidptr(nil) }
__global type_reg_len = 0
__global type_keep = []&RType{}
__global type_by_name = map[string]&RType{}
__global named_pending = []&RType{}
__global name_scans = 0
__global unlinked = []&RType{}
__global fields_mu = &sync.Mutex{}
// reg_mu guards the registry (type_reg, type_keep, named_pending, unlinked,
// type_by_name): descriptors are also registered and synthesized at run
// time, from any goroutine (any_desc, pointer_to, slice_of, ...).
__global reg_mu = &sync.Mutex{}

// RtRes carries a dispatcher result.
pub struct RtRes {
pub:
	any  go2v.Any = go2v.Any(go2v.Nil{})
	n    int
	b    bool
	ptrs []voidptr
	anys []go2v.Any
	ok   bool
}

pub type RtDispatch = fn (int, voidptr, voidptr, voidptr, go2v.Any, string) RtRes

// Dispatch methods: a descriptor either carries the fn field (set by
// hand-written descriptors) or an id into its module's dispatcher rtd. They
// replace closures that register used to build for every descriptor, which
// made program start-up slow (closure creation at init for every type).
__global rt_nil = go2v.Any(go2v.Nil{})

@[inline]
fn (d &RType) rt(id int, p voidptr, q voidptr, r voidptr, a go2v.Any, s string) RtRes {
	return d.rtd(id, p, q, r, a, s)
}

fn (d &RType) has_zero() bool {
	return (d.fns != unsafe { nil } && d.fns.zero_fn != unsafe { nil }) || d.zero_fn_id != 0
}

fn (d &RType) zero_(p voidptr) {
	if (d.fns != unsafe { nil } && d.fns.zero_fn != unsafe { nil }) {
		d.fns.zero_fn(p)
	} else if d.zero_fn_id != 0 {
		d.rt(d.zero_fn_id, p, unsafe { nil }, unsafe { nil }, rt_nil, '')
	}
}

fn (d &RType) has_to_any() bool {
	return (d.fns != unsafe { nil } && d.fns.to_any != unsafe { nil }) || d.to_any_id != 0
}

fn (d &RType) to_any_(p voidptr) go2v.Any {
	if (d.fns != unsafe { nil } && d.fns.to_any != unsafe { nil }) {
		return d.fns.to_any(p)
	}
	return d.rt(d.to_any_id, p, unsafe { nil }, unsafe { nil }, rt_nil, '').any
}

fn (d &RType) has_from_any() bool {
	return (d.fns != unsafe { nil } && d.fns.from_any != unsafe { nil }) || d.from_any_id != 0
}

fn (d &RType) from_any_(a go2v.Any, p voidptr) {
	if (d.fns != unsafe { nil } && d.fns.from_any != unsafe { nil }) {
		d.fns.from_any(a, p)
	} else {
		d.rt(d.from_any_id, p, unsafe { nil }, unsafe { nil }, a, '')
	}
}

fn (d &RType) map_len_(p voidptr) int {
	if (d.fns != unsafe { nil } && d.fns.map_len != unsafe { nil }) {
		return d.fns.map_len(p)
	}
	return d.rt(d.map_len_id, p, unsafe { nil }, unsafe { nil }, rt_nil, '').n
}

fn (d &RType) map_get_(p voidptr, q voidptr, r voidptr) bool {
	if (d.fns != unsafe { nil } && d.fns.map_get != unsafe { nil }) {
		return d.fns.map_get(p, q, r)
	}
	return d.rt(d.map_get_id, p, q, r, rt_nil, '').b
}

fn (d &RType) map_set_(p voidptr, q voidptr, r voidptr) {
	if (d.fns != unsafe { nil } && d.fns.map_set != unsafe { nil }) {
		d.fns.map_set(p, q, r)
	} else {
		d.rt(d.map_set_id, p, q, r, rt_nil, '')
	}
}

fn (d &RType) map_del_(p voidptr, q voidptr) {
	if (d.fns != unsafe { nil } && d.fns.map_del != unsafe { nil }) {
		d.fns.map_del(p, q)
	} else {
		d.rt(d.map_del_id, p, q, unsafe { nil }, rt_nil, '')
	}
}

fn (d &RType) map_keys_(p voidptr) []voidptr {
	if (d.fns != unsafe { nil } && d.fns.map_keys != unsafe { nil }) {
		return d.fns.map_keys(p)
	}
	return d.rt(d.map_keys_id, p, unsafe { nil }, unsafe { nil }, rt_nil, '').ptrs
}

fn (d &RType) map_new_(p voidptr) {
	if (d.fns != unsafe { nil } && d.fns.map_new != unsafe { nil }) {
		d.fns.map_new(p)
	} else {
		d.rt(d.map_new_id, p, unsafe { nil }, unsafe { nil }, rt_nil, '')
	}
}

fn (d &RType) iface_get_(p voidptr) go2v.Any {
	if (d.fns != unsafe { nil } && d.fns.iface_get != unsafe { nil }) {
		return d.fns.iface_get(p)
	}
	return d.rt(d.iface_get_id, p, unsafe { nil }, unsafe { nil }, rt_nil, '').any
}

fn (d &RType) iface_set_(p voidptr, a go2v.Any) bool {
	if (d.fns != unsafe { nil } && d.fns.iface_set != unsafe { nil }) {
		return d.fns.iface_set(p, a)
	}
	return d.rt(d.iface_set_id, p, unsafe { nil }, unsafe { nil }, a, '').b
}

fn (d &RType) has_call0() bool {
	return (d.fns != unsafe { nil } && d.fns.call0 != unsafe { nil }) || d.call0_id != 0
}

fn (d &RType) call0_(p voidptr, s string) ?[]go2v.Any {
	if (d.fns != unsafe { nil } && d.fns.call0 != unsafe { nil }) {
		return d.fns.call0(p, s)
	}
	r := d.rt(d.call0_id, p, unsafe { nil }, unsafe { nil }, rt_nil, s)
	if !r.ok {
		return none
	}
	return r.anys
}

// register records d (first registration of an index wins).
pub fn register(d &RType) {
	reg_mu.lock()
	defer {
		reg_mu.unlock()
	}
	if d.idx != 0 && !reg_has(d.idx) {
		reg_set(d.idx, d)
	}
	if d.box_idx != 0 && !reg_has(d.box_idx) {
		reg_set(d.box_idx, d)
	}
	if d.str_ != '' {
		named_pending << d
	}
	if d.kind == k_ptr || d.kind == k_slice {
		if !link_one(d) {
			unlinked << d
		}
	}
}

@[inline]
fn reg_has(idx int) bool {
	return idx > 0 && idx < type_reg_len && unsafe { type_reg[idx] } != unsafe { nil }
}

fn reg_get(idx int) ?&RType {
	if reg_has(idx) {
		return unsafe { &RType(type_reg[idx]) }
	}
	return none
}

fn reg_set(idx int, d &RType) {
	if idx >= type_reg_len {
		// the first table has 1<<18 slots (2 MB): type indexes reach ~200k, so
		// big programs never regrow and copy
		mut n := if type_reg_len == 0 { 1 << 18 } else { type_reg_len }
		for n <= idx {
			n *= 2
		}
		size := n * int(sizeof(voidptr))
		unsafe {
			nb := &voidptr(malloc_noscan(size))
			vmemset(nb, 0, size)
			if type_reg_len > 0 {
				vmemcpy(nb, type_reg, type_reg_len * int(sizeof(voidptr)))
			}
			type_reg = nb
		}
		type_reg_len = n
	}
	unsafe {
		type_reg[idx] = voidptr(d)
	}
	if type_keep.len == 0 || voidptr(type_keep.last()) != voidptr(d) {
		type_keep << d
	}
}

// name_get looks a descriptor up by its Go type string (registered ones win
// over synthesized ones, as with eager registration).
// The first few misses scan named_pending linearly (first registered wins,
// as in the full flush), so a handful of lookups at init do not build the
// map of all ~10k names; later misses flush it once.
fn name_get(key string) ?&RType {
	if d := type_by_name[key] {
		return d
	}
	if named_pending.len == 0 {
		return none
	}
	name_scans++
	if name_scans <= 32 {
		for d in named_pending {
			if d.str_ == key {
				type_by_name[key] = d
				return d
			}
		}
		return none
	}
	for d in named_pending {
		if d.str_ !in type_by_name {
			type_by_name[d.str_] = d
		}
	}
	named_pending.clear()
	if d := type_by_name[key] {
		return d
	}
	return none
}

// link_one sets the element's ptr_to/slice_of (false: element not yet
// registered).
fn link_one(d &RType) bool {
	if e := reg_get(d.elem_idx) {
		unsafe {
			mut em := e
			if d.kind == k_ptr {
				em.ptr_to = d.idx
			} else {
				em.slice_of = d.idx
			}
		}
		return true
	}
	return false
}

// link fills ptr_to/slice_of for descriptors registered before their
// element. Every module init calls it: only the still unlinked descriptors
// are visited (walking the whole registry each time was quadratic).
fn link() {
	if unlinked.len == 0 {
		return
	}
	mut rest := []&RType{}
	for d in unlinked {
		if !link_one(d) {
			rest << d
		}
	}
	unlinked = unsafe { rest }
}

// by_idx is the descriptor registered for V type index idx.
pub fn by_idx(idx int) &RType {
	if d := reg_get(idx) {
		return d
	}
	panic('reflect: no type information for V type index ${idx} (go2v did not register it)')
}

// known_idx: go2v registered type information for V type index idx.
pub fn known_idx(idx int) bool {
	return reg_has(idx)
}

fn opt_idx(idx int) ?&RType {
	if d := reg_get(idx) {
		return d
	}
	return none
}

// ---- Type ----

// Type is reflect.Type; &RType is its only implementer.
pub interface Type {
	kind() Kind
	name() string
	str() string
	pkg_path() string
	size() usize
	elem() Type
	key() Type
	len() int
	num_field() int
	field(i int) StructField
	field_by_name(name string) (StructField, bool)
	field_by_index(index []int) StructField
	num_method() int
	num_in() int
	num_out() int
	in_(i int) Type
	out(i int) Type
	is_variadic() bool
	implements_(u Type) bool
	assignable_to(u Type) bool
	convertible_to(u Type) bool
	comparable() bool
	bits() int
	go2v_rtype() &RType
}

pub fn (t &RType) go2v_rtype() &RType {
	return t
}

// func signatures are not described: funcs report no parameters
pub fn (t &RType) num_in() int {
	return 0
}

pub fn (t &RType) num_out() int {
	return 0
}

pub fn (t &RType) in_(i int) Type {
	panic('reflect: Type.In is not supported by go2v')
}

pub fn (t &RType) out(i int) Type {
	panic('reflect: Type.Out is not supported by go2v')
}

pub fn (t &RType) is_variadic() bool {
	return false
}

pub fn (t &RType) go2v_stringer() {}

pub fn (t &RType) kind() Kind {
	return t.kind
}

pub fn (t &RType) name() string {
	return t.name_
}

pub fn (t &RType) str() string {
	return t.str_
}

pub fn (t &RType) pkg_path() string {
	return t.pkg_path_
}

pub fn (t &RType) size() usize {
	return usize(t.size)
}

pub fn (t &RType) bits() int {
	return t.size * 8
}

pub fn (t &RType) elem() Type {
	match t.kind {
		k_ptr, k_slice, k_array, k_map, k_chan {
			return Type(by_idx(t.elem_idx))
		}
		else {
			panic('reflect: Elem of invalid type ${t.str_}')
		}
	}
}

pub fn (t &RType) key() Type {
	if t.kind != k_map {
		panic('reflect: Key of non-map type ${t.str_}')
	}
	return Type(by_idx(t.key_idx))
}

pub fn (t &RType) len() int {
	if t.kind != k_array {
		panic('reflect: Len of non-array type ${t.str_}')
	}
	return t.len_
}

pub fn (t &RType) num_field() int {
	if t.kind != k_struct {
		panic('reflect: NumField of non-struct type ${t.str_}')
	}
	return t.fields_().len
}

// StructTag is reflect.StructTag.
pub type StructTag = string

// StructField is reflect.StructField.
pub struct StructField {
pub mut:
	name      string
	pkg_path  string
	type_     Type = Type(&RType{})
	tag       StructTag
	offset    usize
	index     []int
	anonymous bool
}

pub fn (f StructField) is_exported() bool {
	return f.pkg_path == ''
}

pub fn (t &RType) field(i int) StructField {
	if t.kind != k_struct {
		panic('reflect: Field of non-struct type ${t.str_}')
	}
	if i < 0 || i >= t.fields_().len {
		panic('reflect: Field index out of bounds')
	}
	f := t.fields_()[i]
	return StructField{
		name:      f.name
		pkg_path:  f.pkg_path
		type_:     Type(by_idx(f.typ))
		tag:       StructTag(f.tag)
		offset:    usize(f.offset)
		index:     [i]
		anonymous: f.embedded
	}
}

pub fn (t &RType) field_by_name(name string) (StructField, bool) {
	if t.kind != k_struct {
		panic('reflect: FieldByName of non-struct type ${t.str_}')
	}
	for i, f in t.fields_() {
		if f.name == name {
			return t.field(i), true
		}
	}
	// promoted through embedded structs (breadth-first like Go)
	for i, f in t.fields_() {
		if f.embedded {
			mut et := by_idx(f.typ)
			if et.kind == k_ptr {
				et = by_idx(et.elem_idx)
			}
			if et.kind == k_struct {
				mut sf, ok := et.field_by_name(name)
				if ok {
					mut idx := [i]
					idx << sf.index
					sf.index = idx
					return sf, true
				}
			}
		}
	}
	return StructField{}, false
}

pub fn (t &RType) num_method() int {
	return t.methods.len
}

pub fn (t &RType) implements_(u Type) bool {
	ut := u.go2v_rtype()
	if ut.kind != k_interface {
		panic('reflect: non-interface type passed to Type.Implements')
	}
	if t.kind == k_interface {
		for m in ut.methods {
			if m !in t.methods {
				return false
			}
		}
		return true
	}
	for m in ut.methods {
		if m !in t.methods {
			return false
		}
	}
	return true
}

pub fn (t &RType) assignable_to(u Type) bool {
	ut := u.go2v_rtype()
	if ut.idx == t.idx {
		return true
	}
	if ut.kind == k_interface {
		return t.implements_(u)
	}
	// identical underlying types where one side is unnamed
	return (t.name_ == '' || ut.name_ == '') && t.kind == ut.kind && t.kind !in [k_struct, k_interface]
		&& t.elem_idx == ut.elem_idx && t.key_idx == ut.key_idx
}

pub fn (t &RType) convertible_to(u Type) bool {
	ut := u.go2v_rtype()
	if t.assignable_to(u) {
		return true
	}
	if is_numeric(t.kind) && is_numeric(ut.kind) {
		return true
	}
	if t.kind == k_string && ut.kind == k_string {
		return true
	}
	if t.kind == k_slice && ut.kind == k_string {
		e := by_idx(t.elem_idx)
		return e.kind == k_uint8 || e.kind == k_int32
	}
	if t.kind == k_string && ut.kind == k_slice {
		e := by_idx(ut.elem_idx)
		return e.kind == k_uint8 || e.kind == k_int32
	}
	return t.kind == ut.kind && t.kind !in [k_struct, k_interface] && t.elem_idx == ut.elem_idx
}

pub fn (t &RType) comparable() bool {
	return t.comparable_
}

fn is_numeric(k Kind) bool {
	return (k >= k_int && k <= k_float64)
}

// ---- StructTag ----

pub fn (tag StructTag) get(key string) string {
	v, _ := tag.lookup(key)
	return v
}

// lookup follows Go's StructTag.Lookup parsing exactly.
pub fn (tag StructTag) lookup(key string) (string, bool) {
	mut s := string(tag)
	for s != '' {
		mut i := 0
		for i < s.len && s[i] == ` ` {
			i++
		}
		s = s[i..]
		if s == '' {
			break
		}
		i = 0
		for i < s.len && s[i] > ` ` && s[i] != `:` && s[i] != `"` && s[i] != 0x7f {
			i++
		}
		if i == 0 || i + 1 >= s.len || s[i] != `:` || s[i + 1] != `"` {
			break
		}
		name := s[..i]
		s = s[i + 1..]
		i = 1
		for i < s.len && s[i] != `"` {
			if s[i] == `\\` {
				i++
			}
			i++
		}
		if i >= s.len {
			break
		}
		qvalue := s[..i + 1]
		s = s[i + 1..]
		if key == name {
			return unquote(qvalue), true
		}
	}
	return '', false
}

fn unquote(q string) string {
	inner := q[1..q.len - 1]
	if !inner.contains('\\') {
		return inner
	}
	mut b := strings.new_builder(inner.len)
	mut i := 0
	for i < inner.len {
		c := inner[i]
		if c == `\\` && i + 1 < inner.len {
			i++
			match inner[i] {
				`n` { b.write_u8(`\n`) }
				`t` { b.write_u8(`\t`) }
				`r` { b.write_u8(`\r`) }
				else { b.write_u8(inner[i]) }
			}
		} else {
			b.write_u8(c)
		}
		i++
	}
	return b.str()
}

// ---- Value ----

const flag_ro = 1 // obtained through an unexported field
const flag_addr = 2 // addressable (settable unless ro)

// Value is reflect.Value: a descriptor and a pointer to the value's bytes.
pub struct Value {
pub:
	typ  &RType = unsafe { nil }
	ptr  voidptr
	flag int
	// a method value from method_by_name: receiver type and method name
	mrecv &RType = unsafe { nil }
	mname string
}

fn heap_copy(d &RType, p voidptr) voidptr {
	n := if d.size > 0 { d.size } else { 1 }
	q := unsafe { malloc(n) }
	unsafe { vmemcpy(q, p, d.size) }
	return q
}

fn new_zero(d &RType) voidptr {
	n := if d.size > 0 { d.size } else { 1 }
	q := unsafe { vcalloc(n) }
	d.zero_(q)
	return q
}

// value_from_any unpacks the dynamic value of a (not addressable).
fn value_from_any(a go2v.Any) Value {
	if a is go2v.Nil {
		return Value{}
	}
	d := any_desc(a)
	p := new_zero(d)
	d.unbox_into(a, p)
	return Value{
		typ: d
		ptr: p
	}
}

pub fn value_of(a go2v.Any) Value {
	return value_from_any(a)
}

pub fn type_of(a go2v.Any) Type {
	if a is go2v.Nil {
		return Type(&RType{})
	}
	return Type(any_desc(a))
}

// any_desc is the descriptor of a's dynamic type. V-native values go2v has
// no descriptor for (V's error() behind errors.New, shim error structs) get
// an opaque one: a field-less struct whose storage is the Any itself, so
// ValueOf(err).Kind()/Type()/Interface() work (Reasonix's transport
// diagnostics reflect on every error).
fn any_desc(a go2v.Any) &RType {
	idx := go2v.any_tix(a)
	if d := reg_get(idx) {
		return d
	}
	if !go2v.is_error(a) {
		return by_idx(idx) // panics with the index
	}
	d := &RType{
		kind:   k_struct
		idx:    idx
		opaque: true
		str_:   a.type_name()
		size:   int(sizeof(go2v.Any))
		fns:    &RFns{
			zero_fn:  fn (p voidptr) {
				store[go2v.Any](p, go2v.Any(go2v.Nil{}))
			}
			to_any:   fn (p voidptr) go2v.Any {
				return load[go2v.Any](p)
			}
			from_any: fn (a go2v.Any, p voidptr) {
				store[go2v.Any](p, a)
			}
		}
	}
	reg_mu.lock()
	defer {
		reg_mu.unlock()
	}
	if d0 := reg_get(idx) {
		return d0
	}
	reg_set(idx, d)
	return d
}

// type_of_idx is TypeOf for a statically known type (no boxing).
pub fn type_of_idx(idx int) Type {
	return Type(by_idx(idx))
}

// type_of_nil reports whether t is the nil Type TypeOf(nil) returns.
pub fn (v Value) must_valid(op string) {
	if isnil(v.typ) {
		panic('reflect: call of reflect.Value.${op} on zero Value')
	}
}

pub fn (v Value) is_valid() bool {
	return !isnil(v.typ)
}

pub fn (v Value) kind() Kind {
	if isnil(v.typ) {
		return invalid
	}
	return v.typ.kind
}

pub fn (v Value) type_() Type {
	v.must_valid('Type')
	return Type(v.typ)
}

pub fn (v Value) can_set() bool {
	return v.flag & flag_addr != 0 && v.flag & flag_ro == 0
}

pub fn (v Value) can_addr() bool {
	return v.flag & flag_addr != 0
}

pub fn (v Value) can_interface() bool {
	return v.flag & flag_ro == 0
}

fn (v Value) must_set(op string) {
	v.must_valid(op)
	if v.flag & flag_ro != 0 {
		panic('reflect: reflect.Value.${op} using value obtained using unexported field')
	}
	if v.flag & flag_addr == 0 {
		panic('reflect: reflect.Value.${op} using unaddressable value')
	}
}

fn (v Value) must_kind(op string, k Kind) {
	v.must_valid(op)
	if v.typ.kind != k {
		panic('reflect: call of reflect.Value.${op} on ${v.typ.kind} Value')
	}
}

pub fn (v Value) interface_() go2v.Any {
	v.must_valid('Interface')
	if v.typ.kind == k_interface {
		return v.typ.iface_get_(v.ptr)
	}
	return v.typ.box(v.ptr)
}

pub fn (v Value) elem() Value {
	v.must_valid('Elem')
	match v.typ.kind {
		k_ptr {
			p := unsafe { *(&voidptr(v.ptr)) }
			if p == unsafe { nil } {
				return Value{}
			}
			return Value{
				typ:  by_idx(v.typ.elem_idx)
				ptr:  p
				flag: flag_addr | (v.flag & flag_ro)
			}
		}
		k_interface {
			a := v.typ.iface_get_(v.ptr)
			mut r := value_from_any(a)
			return Value{
				typ:  r.typ
				ptr:  r.ptr
				flag: v.flag & flag_ro
			}
		}
		else {
			panic('reflect: call of reflect.Value.Elem on ${v.typ.kind} Value')
		}
	}
}

pub fn indirect(v Value) Value {
	if v.kind() != k_ptr {
		return v
	}
	return v.elem()
}

pub fn (v Value) is_nil() bool {
	v.must_valid('IsNil')
	match v.typ.kind {
		k_ptr, k_func, k_chan, k_unsafe_pointer {
			return unsafe { *(&voidptr(v.ptr)) } == unsafe { nil }
		}
		k_slice {
			arr := unsafe { &array(v.ptr) }
			return arr.data == unsafe { nil }
		}
		k_map {
			return false // V maps have no nil state
		}
		k_interface {
			a := v.typ.iface_get_(v.ptr)
			return a is go2v.Nil
		}
		else {
			panic('reflect: call of reflect.Value.IsNil on ${v.typ.kind} Value')
		}
	}
}

pub fn (v Value) is_zero() bool {
	v.must_valid('IsZero')
	match v.typ.kind {
		k_bool {
			return !v.bool_()
		}
		k_int, k_int8, k_int16, k_int32, k_int64 {
			return v.int_() == 0
		}
		k_uint, k_uint8, k_uint16, k_uint32, k_uint64, k_uintptr {
			return v.uint() == 0
		}
		k_float32, k_float64 {
			return v.float() == 0
		}
		k_string {
			return v.len() == 0
		}
		k_slice, k_ptr, k_interface, k_func, k_chan {
			return v.is_nil()
		}
		k_map {
			return v.len() == 0
		}
		k_array {
			for i in 0 .. v.typ.len_ {
				if !v.index(i).is_zero() {
					return false
				}
			}
			return true
		}
		k_struct {
			for i in 0 .. v.typ.fields_().len {
				if !v.field(i).is_zero() {
					return false
				}
			}
			return true
		}
		else {
			return false
		}
	}
}

// ---- scalars ----

pub fn (v Value) bool_() bool {
	v.must_kind('Bool', k_bool)
	return unsafe { *(&bool(v.ptr)) }
}

pub fn (v Value) int_() i64 {
	v.must_valid('Int')
	match v.typ.kind {
		k_int, k_int8, k_int16, k_int32, k_int64 {
			return match v.typ.size {
				1 { i64(unsafe { *(&i8(v.ptr)) }) }
				2 { i64(unsafe { *(&i16(v.ptr)) }) }
				4 { i64(unsafe { *(&i32(v.ptr)) }) }
				else { unsafe { *(&i64(v.ptr)) } }
			}
		}
		else {
			panic('reflect: call of reflect.Value.Int on ${v.typ.kind} Value')
		}
	}
}

pub fn (v Value) uint() u64 {
	v.must_valid('Uint')
	match v.typ.kind {
		k_uint, k_uint8, k_uint16, k_uint32, k_uint64, k_uintptr {
			return match v.typ.size {
				1 { u64(unsafe { *(&u8(v.ptr)) }) }
				2 { u64(unsafe { *(&u16(v.ptr)) }) }
				4 { u64(unsafe { *(&u32(v.ptr)) }) }
				else { unsafe { *(&u64(v.ptr)) } }
			}
		}
		else {
			panic('reflect: call of reflect.Value.Uint on ${v.typ.kind} Value')
		}
	}
}

pub fn (v Value) float() f64 {
	v.must_valid('Float')
	match v.typ.kind {
		k_float32 { return f64(unsafe { *(&f32(v.ptr)) }) }
		k_float64 { return unsafe { *(&f64(v.ptr)) } }
		else { panic('reflect: call of reflect.Value.Float on ${v.typ.kind} Value') }
	}
}

// str is Value.String: the string, or "<T Value>" for other kinds.
pub fn (v Value) str() string {
	if isnil(v.typ) {
		return '<invalid Value>'
	}
	if v.typ.kind == k_string {
		return unsafe { *(&string(v.ptr)) }
	}
	return '<' + v.typ.str_ + ' Value>'
}

pub fn (v Value) bytes() []u8 {
	v.must_kind('Bytes', k_slice)
	return unsafe { *(&[]u8(v.ptr)) }
}

pub fn (v Value) set_bool(x bool) {
	v.must_set('SetBool')
	v.must_kind('SetBool', k_bool)
	unsafe {
		*(&bool(v.ptr)) = x
	}
}

pub fn (v Value) set_int(x i64) {
	v.must_set('SetInt')
	match v.typ.kind {
		k_int, k_int8, k_int16, k_int32, k_int64 {
			unsafe {
				match v.typ.size {
					1 { *(&i8(v.ptr)) = i8(x) }
					2 { *(&i16(v.ptr)) = i16(x) }
					4 { *(&i32(v.ptr)) = i32(x) }
					else { *(&i64(v.ptr)) = x }
				}
			}
		}
		else {
			panic('reflect: call of reflect.Value.SetInt on ${v.typ.kind} Value')
		}
	}
}

pub fn (v Value) set_uint(x u64) {
	v.must_set('SetUint')
	match v.typ.kind {
		k_uint, k_uint8, k_uint16, k_uint32, k_uint64, k_uintptr {
			unsafe {
				match v.typ.size {
					1 { *(&u8(v.ptr)) = u8(x) }
					2 { *(&u16(v.ptr)) = u16(x) }
					4 { *(&u32(v.ptr)) = u32(x) }
					else { *(&u64(v.ptr)) = x }
				}
			}
		}
		else {
			panic('reflect: call of reflect.Value.SetUint on ${v.typ.kind} Value')
		}
	}
}

pub fn (v Value) set_float(x f64) {
	v.must_set('SetFloat')
	match v.typ.kind {
		k_float32 {
			unsafe {
				*(&f32(v.ptr)) = f32(x)
			}
		}
		k_float64 {
			unsafe {
				*(&f64(v.ptr)) = x
			}
		}
		else {
			panic('reflect: call of reflect.Value.SetFloat on ${v.typ.kind} Value')
		}
	}
}

pub fn (v Value) set_string(x string) {
	v.must_set('SetString')
	v.must_kind('SetString', k_string)
	unsafe {
		*(&string(v.ptr)) = x
	}
}

pub fn (v Value) set_bytes(x []u8) {
	v.must_set('SetBytes')
	v.must_kind('SetBytes', k_slice)
	unsafe {
		*(&[]u8(v.ptr)) = x
	}
}

pub fn (v Value) overflow_int(x i64) bool {
	bits := u64(v.typ.size * 8)
	if bits >= 64 {
		return false
	}
	trunc := (x << (64 - bits)) >> (64 - bits)
	return x != trunc
}

pub fn (v Value) overflow_uint(x u64) bool {
	bits := u64(v.typ.size * 8)
	if bits >= 64 {
		return false
	}
	trunc := (x << (64 - bits)) >> (64 - bits)
	return x != trunc
}

pub fn (v Value) overflow_float(x f64) bool {
	if v.typ.kind == k_float32 {
		ax := if x < 0 { -x } else { x }
		return ax > 3.40282346638528859811704183484516925440e+38 && ax != ax + 1
	}
	return false
}

// set assigns x (assignable to v's type) to v.
pub fn (v Value) set(x Value) {
	v.must_set('Set')
	x.must_valid('Set')
	if v.typ.kind == k_interface {
		if !v.typ.iface_set_(v.ptr, x.interface_()) {
			panic('reflect.Set: value of type ${x.typ.str_} is not assignable to type ${v.typ.str_}')
		}
		return
	}
	unsafe { vmemcpy(v.ptr, x.ptr, v.typ.size) }
}

pub fn zero(t Type) Value {
	d := t.go2v_rtype()
	return Value{
		typ: d
		ptr: new_zero(d)
	}
}

pub fn new(t Type) Value {
	d := t.go2v_rtype()
	pd := pointer_desc(d)
	cell := unsafe { malloc(int(sizeof(voidptr))) }
	unsafe {
		*(&voidptr(cell)) = new_zero(d)
	}
	return Value{
		typ: pd
		ptr: cell
	}
}

// pointer_desc is the descriptor of *T (synthesized when go2v did not
// register one; such values cannot be boxed into interfaces).
fn pointer_desc(d &RType) &RType {
	if d.ptr_to != 0 {
		return by_idx(d.ptr_to)
	}
	key := '*' + d.str_
	reg_mu.lock()
	if pd := name_get(key) {
		reg_mu.unlock()
		return pd
	}
	pd := &RType{
		kind:     k_ptr
		str_:     key
		size:     int(sizeof(voidptr))
		elem_idx: d.idx
		comparable_: true
	}
	type_by_name[key] = pd
	reg_mu.unlock()
	return pd
}

pub fn pointer_to(t Type) Type {
	return Type(pointer_desc(t.go2v_rtype()))
}

pub fn ptr_to(t Type) Type {
	return pointer_to(t)
}

pub fn (v Value) addr() Value {
	if v.flag & flag_addr == 0 {
		panic('reflect.Value.Addr of unaddressable value')
	}
	cell := unsafe { malloc(int(sizeof(voidptr))) }
	unsafe {
		*(&voidptr(cell)) = v.ptr
	}
	return Value{
		typ:  pointer_desc(v.typ)
		ptr:  cell
		flag: v.flag & flag_ro
	}
}

pub fn (v Value) unsafe_pointer() voidptr {
	return v.pointer()
}

pub fn (v Value) pointer() voidptr {
	match v.typ.kind {
		k_ptr, k_func, k_chan, k_unsafe_pointer, k_map {
			return unsafe { *(&voidptr(v.ptr)) }
		}
		k_slice {
			arr := unsafe { &array(v.ptr) }
			return arr.data
		}
		else {
			panic('reflect: call of reflect.Value.Pointer on ${v.typ.kind} Value')
		}
	}
}

pub fn (v Value) unsafe_addr() voidptr {
	return v.ptr
}

// ---- structs ----

pub fn (v Value) num_field() int {
	v.must_kind('NumField', k_struct)
	return v.typ.fields_().len
}

pub fn (v Value) field(i int) Value {
	v.must_kind('Field', k_struct)
	if i < 0 || i >= v.typ.fields_().len {
		panic('reflect: Field index out of range')
	}
	f := v.typ.fields_()[i]
	mut fl := v.flag
	if f.pkg_path != '' {
		fl |= flag_ro
	}
	return Value{
		typ:  by_idx(f.typ)
		ptr:  unsafe { voidptr(u64(v.ptr) + u64(f.offset)) }
		flag: fl
	}
}

pub fn (v Value) field_by_index(index []int) Value {
	mut r := v
	for k, i in index {
		if k > 0 && r.kind() == k_ptr {
			r = r.elem()
		}
		r = r.field(i)
	}
	return r
}

pub fn (v Value) field_by_name(name string) Value {
	v.must_kind('FieldByName', k_struct)
	f, ok := v.typ.field_by_name(name)
	if !ok {
		return Value{}
	}
	return v.field_by_index(f.index)
}

// ---- slices, arrays, strings ----

pub fn (v Value) len() int {
	v.must_valid('Len')
	match v.typ.kind {
		k_slice {
			return unsafe { &array(v.ptr) }.len
		}
		k_string {
			s := unsafe { *(&string(v.ptr)) }
			return s.len
		}
		k_array {
			return v.typ.len_
		}
		k_map {
			return v.typ.map_len_(v.ptr)
		}
		k_ptr {
			e := by_idx(v.typ.elem_idx)
			if e.kind == k_array {
				return e.len_
			}
		}
		else {}
	}
	panic('reflect: call of reflect.Value.Len on ${v.typ.kind} Value')
}

pub fn (v Value) cap() int {
	match v.typ.kind {
		k_slice {
			return unsafe { &array(v.ptr) }.cap
		}
		k_array {
			return v.typ.len_
		}
		else {
			panic('reflect: call of reflect.Value.Cap on ${v.typ.kind} Value')
		}
	}
}

pub fn (v Value) index(i int) Value {
	v.must_valid('Index')
	match v.typ.kind {
		k_slice {
			arr := unsafe { &array(v.ptr) }
			if i < 0 || i >= arr.len {
				panic('reflect: slice index out of range')
			}
			e := by_idx(v.typ.elem_idx)
			return Value{
				typ:  e
				ptr:  unsafe { voidptr(u64(arr.data) + u64(i) * u64(arr.element_size)) }
				flag: flag_addr | (v.flag & flag_ro)
			}
		}
		k_array {
			if i < 0 || i >= v.typ.len_ {
				panic('reflect: array index out of range')
			}
			e := by_idx(v.typ.elem_idx)
			// lowered arrays ([N]T kept as V slices) carry an array header
			if v.typ.size == int(sizeof([]u8)) && e.size * v.typ.len_ != v.typ.size {
				arr := unsafe { &array(v.ptr) }
				return Value{
					typ:  e
					ptr:  unsafe { voidptr(u64(arr.data) + u64(i) * u64(arr.element_size)) }
					flag: v.flag
				}
			}
			return Value{
				typ:  e
				ptr:  unsafe { voidptr(u64(v.ptr) + u64(i) * u64(e.size)) }
				flag: v.flag
			}
		}
		k_string {
			s := unsafe { *(&string(v.ptr)) }
			b := new_zero(by_idx(typeof[u8]().idx))
			unsafe {
				*(&u8(b)) = s[i]
			}
			return Value{
				typ: by_idx(typeof[u8]().idx)
				ptr: b
			}
		}
		else {
			panic('reflect: call of reflect.Value.Index on ${v.typ.kind} Value')
		}
	}
}

pub fn make_slice(t Type, len int, cap int) Value {
	d := t.go2v_rtype()
	if d.kind != k_slice {
		panic('reflect.MakeSlice of non-slice type')
	}
	e := by_idx(d.elem_idx)
	p := new_zero(d)
	mut arr := unsafe { &array(p) }
	// the slice zero value (go2v-generated zero_fn) set element_size
	es := if arr.element_size > 0 { arr.element_size } else { panic('reflect: slice type without element size') }
	c := if cap > len { cap } else { len }
	arr.data = unsafe { vcalloc((if c > 0 { c } else { 1 }) * es) }
	arr.len = len
	arr.cap = c
	for i in 0 .. len {
		if e.has_zero() {
			e.zero_(unsafe { voidptr(u64(arr.data) + u64(i * es)) })
		}
	}
	return Value{
		typ: d
		ptr: p
	}
}

// append is reflect.Append.
pub fn append(s Value, xs ...Value) Value {
	s.must_kind('Append', k_slice)
	p := heap_copy(s.typ, s.ptr)
	mut arr := unsafe { &array(p) }
	e := by_idx(s.typ.elem_idx)
	if arr.element_size == 0 {
		panic('reflect: slice type without element size')
	}
	// never write into the caller's backing array beyond its length
	old_len := arr.len
	mut fresh := unsafe { vcalloc((old_len + xs.len + 4) * arr.element_size) }
	if old_len > 0 {
		unsafe { vmemcpy(fresh, arr.data, old_len * arr.element_size) }
	}
	arr.data = fresh
	arr.cap = old_len + xs.len + 4
	arr.offset = 0
	for x in xs {
		dst := Value{
			typ:  e
			ptr:  unsafe { voidptr(u64(arr.data) + u64(arr.len * arr.element_size)) }
			flag: flag_addr
		}
		arr.len++
		dst.set(x)
	}
	return Value{
		typ: s.typ
		ptr: p
	}
}

pub fn append_slice(s Value, t Value) Value {
	mut xs := []Value{}
	for i in 0 .. t.len() {
		xs << t.index(i)
	}
	return append(s, ...xs)
}

pub fn copy_(dst Value, src Value) int {
	n := if dst.len() < src.len() { dst.len() } else { src.len() }
	for i in 0 .. n {
		dst.index(i).set(src.index(i))
	}
	return n
}

pub fn (v Value) set_len(n int) {
	v.must_set('SetLen')
	mut arr := unsafe { &array(v.ptr) }
	if n > arr.cap {
		panic('reflect: slice length out of range in SetLen')
	}
	arr.len = n
}

pub fn (v Value) slice(i int, j int) Value {
	match v.typ.kind {
		k_slice {
			src := unsafe { &array(v.ptr) }
			p := heap_copy(v.typ, v.ptr)
			mut arr := unsafe { &array(p) }
			arr.data = unsafe { voidptr(u64(src.data) + u64(i * src.element_size)) }
			arr.len = j - i
			arr.cap = src.cap - i
			return Value{
				typ: v.typ
				ptr: p
			}
		}
		k_string {
			s := unsafe { *(&string(v.ptr)) }
			r := s[i..j]
			p := new_zero(v.typ)
			unsafe {
				*(&string(p)) = r
			}
			return Value{
				typ: v.typ
				ptr: p
			}
		}
		else {
			panic('reflect: call of reflect.Value.Slice on ${v.typ.kind} Value')
		}
	}
}

// ---- maps ----

pub fn make_map(t Type) Value {
	return make_map_with_size(t, 0)
}

pub fn make_map_with_size(t Type, n int) Value {
	d := t.go2v_rtype()
	if d.kind != k_map {
		panic('reflect.MakeMap of non-map type')
	}
	p := new_zero(d)
	d.map_new_(p)
	return Value{
		typ: d
		ptr: p
	}
}

pub fn (v Value) map_index(key Value) Value {
	v.must_kind('MapIndex', k_map)
	vt := by_idx(v.typ.elem_idx)
	out := new_zero(vt)
	k := key.converted_for(by_idx(v.typ.key_idx))
	if !v.typ.map_get_(v.ptr, k.ptr, out) {
		return Value{}
	}
	return Value{
		typ: vt
		ptr: out
	}
}

// converted_for re-types an interface-held key for a map whose key type
// is an interface.
fn (v Value) converted_for(d &RType) Value {
	if d.kind == k_interface && v.typ.kind != k_interface {
		p := new_zero(d)
		d.iface_set_(p, v.interface_())
		return Value{
			typ: d
			ptr: p
		}
	}
	return v
}

pub fn (v Value) set_map_index(key Value, elem Value) {
	v.must_kind('SetMapIndex', k_map)
	k := key.converted_for(by_idx(v.typ.key_idx))
	if !elem.is_valid() {
		v.typ.map_del_(v.ptr, k.ptr)
		return
	}
	e := elem.converted_for(by_idx(v.typ.elem_idx))
	v.typ.map_set_(v.ptr, k.ptr, e.ptr)
}

pub fn (v Value) map_keys() []Value {
	v.must_kind('MapKeys', k_map)
	kt := by_idx(v.typ.key_idx)
	mut out := []Value{}
	for p in v.typ.map_keys_(v.ptr) {
		out << Value{
			typ: kt
			ptr: p
		}
	}
	return out
}

// MapIter is reflect.MapIter.
@[heap]
pub struct MapIter {
mut:
	m    Value
	keys []Value
	i    int = -1
}

pub fn (v Value) map_range() &MapIter {
	return &MapIter{
		m:    v
		keys: v.map_keys()
	}
}

pub fn (mut it MapIter) next() bool {
	it.i++
	return it.i < it.keys.len
}

pub fn (it &MapIter) key() Value {
	return it.keys[it.i]
}

pub fn (it &MapIter) value() Value {
	return it.m.map_index(it.keys[it.i])
}

pub fn (mut it MapIter) reset(v Value) {
	it.m = v
	it.keys = v.map_keys()
	it.i = -1
}

// ---- conversion ----

pub fn (v Value) convert(t Type) Value {
	d := t.go2v_rtype()
	if d.idx == v.typ.idx {
		return v
	}
	p := new_zero(d)
	r := Value{
		typ:  d
		ptr:  p
		flag: flag_addr
	}
	match true {
		d.kind == k_interface {
			d.iface_set_(p, v.interface_())
		}
		is_numeric(d.kind) && is_numeric(v.typ.kind) {
			if d.kind >= k_float32 {
				r.set_float(v.as_f64())
			} else if d.kind >= k_uint {
				r.set_uint(u64(v.as_i64()))
			} else {
				r.set_int(v.as_i64())
			}
		}
		d.kind == k_string && v.typ.kind == k_slice {
			e := by_idx(v.typ.elem_idx)
			if e.kind == k_uint8 {
				r.set_string(v.bytes().bytestr())
			} else {
				runes := unsafe { *(&[]rune(v.ptr)) }
				r.set_string(runes.string())
			}
		}
		d.kind == k_slice && v.typ.kind == k_string {
			e := by_idx(d.elem_idx)
			if e.kind == k_uint8 {
				r.set_bytes(v.str().bytes())
			} else {
				unsafe {
					*(&[]rune(p)) = v.str().runes()
				}
			}
		}
		else {
			unsafe { vmemcpy(p, v.ptr, d.size) }
		}
	}
	return Value{
		typ: d
		ptr: p
	}
}

fn (v Value) as_i64() i64 {
	match v.typ.kind {
		k_float32, k_float64 { return i64(v.float()) }
		k_uint, k_uint8, k_uint16, k_uint32, k_uint64, k_uintptr { return i64(v.uint()) }
		else { return v.int_() }
	}
}

fn (v Value) as_f64() f64 {
	match v.typ.kind {
		k_float32, k_float64 { return v.float() }
		k_uint, k_uint8, k_uint16, k_uint32, k_uint64, k_uintptr { return f64(v.uint()) }
		else { return f64(v.int_()) }
	}
}

pub fn (v Value) can_int() bool {
	return v.kind() >= k_int && v.kind() <= k_int64
}

pub fn (v Value) can_uint() bool {
	return v.kind() >= k_uint && v.kind() <= k_uintptr
}

pub fn (v Value) can_float() bool {
	return v.kind() == k_float32 || v.kind() == k_float64
}

pub fn (v Value) num_method() int {
	return v.typ.methods.len
}

// ---- DeepEqual ----

pub fn deep_equal(x go2v.Any, y go2v.Any) bool {
	if x is go2v.Nil || y is go2v.Nil {
		return x is go2v.Nil && y is go2v.Nil
	}
	a := value_of(x)
	b := value_of(y)
	if a.typ.idx != b.typ.idx {
		return false
	}
	return deep_value_equal(a, b, 0)
}

fn deep_value_equal(a Value, b Value, depth int) bool {
	if !a.is_valid() || !b.is_valid() {
		return a.is_valid() == b.is_valid()
	}
	if a.typ.idx != b.typ.idx || depth > 100 {
		return false
	}
	match a.typ.kind {
		k_array {
			for i in 0 .. a.len() {
				if !deep_value_equal(a.index(i), b.index(i), depth + 1) {
					return false
				}
			}
			return true
		}
		k_slice {
			if a.is_nil() != b.is_nil() || a.len() != b.len() {
				return false
			}
			if a.pointer() == b.pointer() {
				return true
			}
			for i in 0 .. a.len() {
				if !deep_value_equal(a.index(i), b.index(i), depth + 1) {
					return false
				}
			}
			return true
		}
		k_interface {
			if a.is_nil() || b.is_nil() {
				return a.is_nil() == b.is_nil()
			}
			x, y := a.typ.iface_get_(a.ptr), b.typ.iface_get_(b.ptr)
			tx, ty := go2v.any_tix(x), go2v.any_tix(y)
			if !known_idx(tx) || !known_idx(ty) || by_idx(tx).opaque || by_idx(ty).opaque {
				// V-native dynamic types (errors.New is V's error()) have no
				// descriptor: same type and, for errors, the same message
				if tx != ty {
					return false
				}
				if go2v.is_error(x) && go2v.is_error(y) {
					return go2v.to_error(x).msg() == go2v.to_error(y).msg()
				}
				return go2v.ikey(x) == go2v.ikey(y)
			}
			return deep_value_equal(a.elem(), b.elem(), depth + 1)
		}
		k_ptr {
			if a.pointer() == b.pointer() {
				return true
			}
			if a.is_nil() || b.is_nil() {
				return false
			}
			return deep_value_equal(a.elem(), b.elem(), depth + 1)
		}
		k_struct {
			for i in 0 .. a.num_field() {
				if !deep_value_equal(a.field(i), b.field(i), depth + 1) {
					return false
				}
			}
			return true
		}
		k_map {
			if a.len() != b.len() {
				return false
			}
			for k in a.map_keys() {
				bv := b.map_index(k)
				if !bv.is_valid() || !deep_value_equal(a.map_index(k), bv, depth + 1) {
					return false
				}
			}
			return true
		}
		k_string {
			return a.str() == b.str()
		}
		k_func {
			return a.is_nil() && b.is_nil()
		}
		else {
			return unsafe { vmemcmp(a.ptr, b.ptr, a.typ.size) } == 0
		}
	}
}

// ---- basic descriptors ----

fn basic[T](kind Kind, name string) {
	register(&RType{
		kind:        kind
		idx:         typeof[T]().idx
		name_:       name
		str_:        name
		size:        int(sizeof(T))
		comparable_: true
	})
}

// basic_to_any boxes an unnamed basic value (descriptors without to_any).
fn basic_to_any(d &RType, p voidptr) go2v.Any {
	unsafe {
		match d.kind {
			k_bool { return go2v.Any(*(&bool(p))) }
			k_int { return go2v.Any(*(&int(p))) }
			k_int8 { return go2v.Any(*(&i8(p))) }
			k_int16 { return go2v.Any(*(&i16(p))) }
			k_int32 { return go2v.Any(*(&i32(p))) }
			k_int64 { return go2v.Any(*(&i64(p))) }
			k_uint8 { return go2v.Any(*(&u8(p))) }
			k_uint16 { return go2v.Any(*(&u16(p))) }
			k_uint32 { return go2v.Any(*(&u32(p))) }
			k_uint, k_uint64 { return go2v.Any(*(&u64(p))) }
			k_uintptr { return go2v.Any(*(&usize(p))) }
			k_float32 { return go2v.Any(*(&f32(p))) }
			k_float64 { return go2v.Any(*(&f64(p))) }
			k_string { return go2v.Any(*(&string(p))) }
			k_ptr {
				// pointer to an unnamed basic (e.g. *bool of a struct field):
				// V boxes &T under T's index holding the pointer itself
				q := *(&voidptr(p))
				if e := opt_idx(d.elem_idx) {
					match e.kind {
						k_bool { return go2v.Any(&bool(q)) }
						k_int { return go2v.Any(&int(q)) }
						k_int8 { return go2v.Any(&i8(q)) }
						k_int16 { return go2v.Any(&i16(q)) }
						k_int32 { return go2v.Any(&i32(q)) }
						k_int64 { return go2v.Any(&i64(q)) }
						k_uint8 { return go2v.Any(&u8(q)) }
						k_uint16 { return go2v.Any(&u16(q)) }
						k_uint32 { return go2v.Any(&u32(q)) }
						k_uint, k_uint64 { return go2v.Any(&u64(q)) }
						k_float32 { return go2v.Any(&f32(q)) }
						k_float64 { return go2v.Any(&f64(q)) }
						k_string { return go2v.Any(&string(q)) }
						else {}
					}
				}
			}
			else {}
		}
	}
	if d.kind == k_ptr {
		// a pointer V cannot box (to a slice, map or alias: *[]T from
		// v.Addr().Interface()): an opaque holder, so the usual interface
		// probes (TextUnmarshaler, ...) answer no instead of panicking
		return go2v.Any(OpaquePtr{p: unsafe { *(&voidptr(p)) }, idx: d.idx})
	}
	panic('reflect: cannot box a ${d.str_} value into an interface (no go2v type information)')
}

// OpaquePtr stands for a pointer value reflect cannot box as itself.
pub struct OpaquePtr {
pub:
	p   voidptr
	idx int
}

// basic_from_any stores the unnamed basic value held by a at p.
fn basic_from_any(d &RType, a go2v.Any, p voidptr) {
	unsafe {
		match d.kind {
			k_bool { *(&bool(p)) = go2v.unbox[bool](a) }
			k_func { *(&go2v.FnVal(p)) = go2v.unbox[go2v.FnVal](a) }
			k_int { *(&int(p)) = go2v.unbox[int](a) }
			k_int8 { *(&i8(p)) = go2v.unbox[i8](a) }
			k_int16 { *(&i16(p)) = go2v.unbox[i16](a) }
			k_int32 {
				if go2v.any_tix(a) == typeof[rune]().idx {
					*(&rune(p)) = go2v.unbox[rune](a)
				} else {
					*(&i32(p)) = go2v.unbox[i32](a)
				}
			}
			k_int64 { *(&i64(p)) = go2v.unbox[i64](a) }
			k_uint8 { *(&u8(p)) = go2v.unbox[u8](a) }
			k_uint16 { *(&u16(p)) = go2v.unbox[u16](a) }
			k_uint32 { *(&u32(p)) = go2v.unbox[u32](a) }
			k_uint, k_uint64 { *(&u64(p)) = go2v.unbox[u64](a) }
			k_uintptr { *(&usize(p)) = go2v.unbox[usize](a) }
			k_float32 { *(&f32(p)) = go2v.unbox[f32](a) }
			k_float64 { *(&f64(p)) = go2v.unbox[f64](a) }
			k_string { *(&string(p)) = go2v.unbox[string](a) }
			// pointers boxed in Go2vPtrBox* (or stored raw): the pointer itself
			k_ptr {
				k := go2v.ikey(a)
				if a.type_name().contains('Go2vPtrBox') {
					*(&voidptr(p)) = *(&voidptr(k))
				} else {
					*(&voidptr(p)) = k
				}
			}
			else { panic('reflect: cannot unbox ${d.str_}') }
		}
	}
}

fn (d &RType) box(p voidptr) go2v.Any {
	if !d.has_to_any() {
		return basic_to_any(d, p)
	}
	return d.to_any_(p)
}

fn (d &RType) unbox_into(a go2v.Any, p voidptr) {
	if !d.has_from_any() {
		basic_from_any(d, a, p)
		return
	}
	d.from_any_(a, p)
}

fn init() {
	basic[bool](k_bool, 'bool')
	basic[int](k_int, 'int')
	basic[i8](k_int8, 'int8')
	basic[i16](k_int16, 'int16')
	basic[i32](k_int32, 'int32')
	basic[rune](k_int32, 'int32')
	basic[i64](k_int64, 'int64')
	basic[u8](k_uint8, 'uint8')
	basic[u16](k_uint16, 'uint16')
	basic[u32](k_uint32, 'uint32')
	basic[u64](k_uint64, 'uint64')
	basic[usize](k_uintptr, 'uintptr')
	basic[f32](k_float32, 'float32')
	basic[f64](k_float64, 'float64')
	basic[string](k_string, 'string')
	register(&RType{
		kind: k_func
		idx:  typeof[go2v.FnVal]().idx
		str_: 'func()'
		size: int(sizeof(voidptr))
	})
	register(&RType{
		kind:      k_interface
		idx:       typeof[go2v.Any]().idx
		str_:      'interface {}'
		size:      int(sizeof(go2v.Any))
		fns:       &RFns{
			zero_fn:   fn (p voidptr) {
				store[go2v.Any](p, go2v.Any(go2v.Nil{}))
			}
			iface_get: fn (p voidptr) go2v.Any {
				return load[go2v.Any](p)
			}
			iface_set: fn (p voidptr, a go2v.Any) bool {
				store[go2v.Any](p, a)
				return true
			}
			from_any:  fn (a go2v.Any, p voidptr) {
				store[go2v.Any](p, a)
			}
			to_any:    fn (p voidptr) go2v.Any {
				return load[go2v.Any](p)
			}
		}
	})
	// error: reflect.TypeOf((*error)(nil)).Elem()
	register(&RType{
		kind:  k_interface
		idx:   typeof[IError]().idx
		name_: 'error'
		str_:  'error'
		size:  int(sizeof(IError))
		// a nil error is IError(none); reflect sees it as a nil interface
		fns:   &RFns{
			zero_fn:   fn (p voidptr) {
				store[IError](p, IError(none))
			}
			iface_get: fn (p voidptr) go2v.Any {
				return go2v.err_any(load[IError](p))
			}
			iface_set: fn (p voidptr, a go2v.Any) bool {
				if a is go2v.Nil {
					store[IError](p, IError(none))
					return true
				}
				if !go2v.is_error(a) {
					return false
				}
				store[IError](p, go2v.to_error(a))
				return true
			}
			from_any:  fn (a go2v.Any, p voidptr) {
				store[IError](p, if a is go2v.Nil { IError(none) } else { go2v.to_error(a) })
			}
			to_any:    fn (p voidptr) go2v.Any {
				return go2v.err_any(load[IError](p))
			}
		}
	})
}

// link_types resolves cross-references once every module registered.
pub fn link_types() {
	link()
}

// ---- helpers used by go2v-generated descriptors ----

// Cell lets load/store go through a struct: V reads `&I(p)` for an
// interface I as boxing the voidptr p, not as a pointer cast.
struct Cell[T] {
mut:
	v T
}

@[inline]
pub fn load[T](p voidptr) T {
	return unsafe { (&Cell[T](p)).v }
}

@[inline]
pub fn store[T](p voidptr, v T) {
	unsafe {
		mut c := &Cell[T](p)
		c.v = v
	}
}

pub fn map_len_g[K, V](m voidptr) int {
	mm := load[map[K]V](m)
	return mm.len
}

pub fn map_get_g[K, V](m voidptr, k voidptr, out voidptr) bool {
	mm := load[map[K]V](m)
	kk := load[K](k)
	if kk in mm {
		store[V](out, mm[kk])
		return true
	}
	return false
}

pub fn map_set_g[K, V](m voidptr, k voidptr, v voidptr) {
	mut mm := load[map[K]V](m) // maps are reference-like headers
	mm[load[K](k)] = load[V](v)
	store[map[K]V](m, mm)
}

pub fn map_del_g[K, V](m voidptr, k voidptr) {
	mut mm := load[map[K]V](m)
	mm.delete(load[K](k))
	store[map[K]V](m, mm)
}

pub fn map_keys_g[K, V](m voidptr) []voidptr {
	mut out := []voidptr{}
	mm := load[map[K]V](m)
	for k, _ in mm {
		kp := unsafe { malloc(int(sizeof(K))) }
		store[K](kp, k)
		out << kp
	}
	return out
}

pub fn map_new_g[K, V](m voidptr) {
	store[map[K]V](m, map[K]V{})
}

@[inline]
pub fn load_ptr(p voidptr) voidptr {
	return unsafe { *(&voidptr(p)) }
}

@[inline]
pub fn store_ptr(p voidptr, v voidptr) {
	unsafe {
		*(&voidptr(p)) = v
	}
}

// slice_of is reflect.SliceOf: the registered []T, or a synthesized
// descriptor (such values cannot be boxed into interfaces).
pub fn slice_of(t Type) Type {
	d := t.go2v_rtype()
	if d.slice_of != 0 {
		return Type(by_idx(d.slice_of))
	}
	key := '[]' + d.str_
	reg_mu.lock()
	if sd := name_get(key) {
		reg_mu.unlock()
		return Type(sd)
	}
	sd := &RType{
		kind:     k_slice
		str_:     key
		size:     int(sizeof([]u8))
		elem_idx: d.idx
	}
	type_by_name[key] = sd
	reg_mu.unlock()
	return Type(sd)
}

// array_of is reflect.ArrayOf (synthesized descriptor).
pub fn array_of(n int, t Type) Type {
	d := t.go2v_rtype()
	key := '[${n}]' + d.str_
	reg_mu.lock()
	if ad := name_get(key) {
		reg_mu.unlock()
		return Type(ad)
	}
	ad := &RType{
		kind:        k_array
		str_:        key
		size:        n * d.size
		elem_idx:    d.idx
		len_:        n
		comparable_: d.comparable_
	}
	type_by_name[key] = ad
	reg_mu.unlock()
	return Type(ad)
}

// new_at is reflect.NewAt: a Value of type *T pointing at p.
pub fn new_at(t Type, p voidptr) Value {
	cell := unsafe { malloc(int(sizeof(voidptr))) }
	unsafe {
		*(&voidptr(cell)) = p
	}
	return Value{
		typ: pointer_desc(t.go2v_rtype())
		ptr: cell
	}
}

// visible_fields is reflect.VisibleFields: the fields of struct type t,
// with promoted fields of embedded structs following each embedding.
pub fn visible_fields(t Type) []StructField {
	mut out := []StructField{}
	visible_fields_into(t, []int{}, mut out)
	return out
}

fn visible_fields_into(t Type, base []int, mut out []StructField) {
	n := t.num_field()
	for i in 0 .. n {
		mut f := t.field(i)
		mut idx := base.clone()
		idx << i
		f.index = idx
		out << f
		if f.anonymous {
			mut ft := f.type_
			if ft.kind() == k_ptr {
				ft = ft.elem()
			}
			if ft.kind() == k_struct {
				visible_fields_into(ft, idx, mut out)
			}
		}
	}
}

// complex numbers map to their real part (go2v has no complex type).
pub fn (v Value) complex() f64 {
	return v.float()
}

pub fn (v Value) set_complex(x f64) {
	v.set_float(x)
}

const func_desc = &RType{
	kind: k_func
	str_: 'func()'
	size: int(sizeof(voidptr))
}

// method_by_name is Value.MethodByName for zero-argument methods (the
// only form go2v generates call stubs for); otherwise an invalid Value.
pub fn (v Value) method_by_name(name string) Value {
	if isnil(v.typ) || !v.typ.has_call0() {
		return Value{}
	}
	if !v.typ.methods.any(it.starts_with(name + '()')) {
		return Value{}
	}
	return Value{
		typ:   func_desc
		ptr:   v.ptr
		mrecv: v.typ
		mname: name
	}
}

// call is Value.Call on a method value from method_by_name.
pub fn (v Value) call(args []Value) []Value {
	if isnil(v.mrecv) {
		panic('reflect: call of non-method Value (go2v supports method values only)')
	}
	if args.len != 0 {
		panic('reflect: go2v calls zero-argument methods only')
	}
	res := v.mrecv.call0_(v.ptr, v.mname) or { panic('reflect: method ${v.mname} not callable') }
	mut out := []Value{}
	for r in res {
		out << value_of(r)
	}
	return out
}

// SliceHeader and StringHeader mirror V's array and string layouts (not
// Go's), so the unsafe header idioms read and write the right words.
pub struct SliceHeader {
pub mut:
	data         usize
	offset       int
	len          int
	cap          int
	flags        u32
	element_size int = 1
}

pub struct StringHeader {
pub mut:
	data   usize
	len    int
	is_lit int
}

pub fn (v Value) set_zero() {
	v.must_set('SetZero')
	if v.typ.has_zero() {
		v.typ.zero_(v.ptr)
	} else {
		unsafe { vmemset(v.ptr, 0, v.typ.size) }
	}
}

pub fn (t &RType) field_by_index(index []int) StructField {
	mut ft := unsafe { t }
	mut f := StructField{}
	for i, x in index {
		if i > 0 {
			mut nt := f.type_.go2v_rtype()
			if nt.kind == k_ptr {
				nt = nt.elem().go2v_rtype()
			}
			ft = nt
		}
		f = ft.field(x)
	}
	f.index = index.clone()
	return f
}

// grow mirrors reflect.Value.Grow for slices.
pub fn (v Value) grow(n int) {
	v.must_set('Grow')
	mut arr := unsafe { &array(v.ptr) }
	if arr.len + n > arr.cap {
		unsafe { arr.grow_cap(arr.len + n - arr.cap) }
	}
}

// equal mirrors reflect.Value.Equal (by value, through interfaces).
pub fn (v Value) equal(u Value) bool {
	if !v.is_valid() || !u.is_valid() {
		return v.is_valid() == u.is_valid()
	}
	return deep_equal(v.interface_(), u.interface_())
}

// seq2 is reflect.Value.Seq2 for slices, arrays, strings and maps
// (map order is the go2v key order).
pub fn (v Value) seq2() fn (fn (Value, Value) bool) {
	return fn [v] (yield fn (Value, Value) bool) {
		if v.kind() == k_map {
			for k in v.map_keys() {
				if !yield(k, v.map_index(k)) {
					return
				}
			}
			return
		}
		for i in 0 .. v.len() {
			if !yield(value_of(go2v.Any(i)), v.index(i)) {
				return
			}
		}
	}
}

// seq is reflect.Value.Seq for slices, arrays, maps (keys) and ints.
pub fn (v Value) seq() fn (fn (Value) bool) {
	return fn [v] (yield fn (Value) bool) {
		if v.kind() == k_map {
			for k in v.map_keys() {
				if !yield(k) {
					return
				}
			}
			return
		}
		for i in 0 .. v.len() {
			if !yield(value_of(go2v.Any(i))) {
				return
			}
		}
	}
}

// make_func is not supported (no runtime code generation); it is reached
// only when httptrace composes two hooks of the same ClientTrace field.
pub fn make_func(typ Type, f fn ([]Value) []Value) Value {
	panic('reflect.MakeFunc is not supported')
}

// map_of is reflect.MapOf: the registered map type when the program has
// one, else a descriptor that cannot be instantiated.
pub fn map_of(k Type, e Type) Type {
	kd := k.go2v_rtype()
	ed := e.go2v_rtype()
	key := 'map[' + kd.str_ + ']' + ed.str_
	reg_mu.lock()
	if sd := name_get(key) {
		reg_mu.unlock()
		return Type(sd)
	}
	sd := &RType{
		kind:     k_map
		str_:     key
		size:     int(sizeof(voidptr))
		elem_idx: ed.idx
		key_idx:  kd.idx
	}
	type_by_name[key] = sd
	reg_mu.unlock()
	return Type(sd)
}

// type_assert is reflect.TypeAssert (Go 1.25): v's value as a T.
pub fn type_assert[T](v Value) (T, bool) {
	$if T is $interface {
		// an interface T (xml.Marshaler) is not checkable through the
		// boxed type id: report a miss (the caller falls back)
		z := unsafe { [1]T{} }
		return unsafe { *(&T(voidptr(&z[0]))) }, false
	} $else {
		a := v.interface_()
		if go2v.any_tix(a) == typeof[T]().idx {
			return unsafe { (&go2v.Cell[T](go2v.ikey(a))).v }, true
		}
		$if T is $pointer {
			return unsafe { nil }, false
		} $else {
			return T{}, false
		}
	}
}
