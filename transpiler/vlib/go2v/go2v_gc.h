// go2v_gc.h: Boehm GC settings and garbage-collected closures for every
// go2v program (included by go2v.v, so V puts it in the program's header
// after gc.h and before any V function).
//
// GC-collected closures (amd64). V allocates closure trampolines in its own
// executable pages and keeps every closure's context in a global map until
// the closure is destroyed, which V only does for closures that do not
// escape. Go code creates escaping closures all the time (log formatters,
// context cancel funcs, callbacks), so a long-running program kept every
// one of them and everything they captured: the picoclaw gateway grew by
// ~1 MB per message. Here a closure is one 32-byte GC object:
// [context][function][trampoline]. A function value points at the
// trampoline inside the object, so the collector (offset 16 registered as a
// valid displacement, heap pages executable) keeps the object and its
// context alive exactly as long as the function value is reachable.
// Define GO2V_V_CLOSURES (-cflags -DGO2V_V_CLOSURES) to keep V's closures.
#if defined(_VGCBOEHM)

// Free-space divisor. V's main sets 1 (collect rarely); 2 trades ~10% more
// GC CPU for a much smaller heap on long-running servers (picoclaw gateway
// RSS after load 87-89 -> 68-76 MB). Set before GC_INIT, so the
// GC_FREE_SPACE_DIVISOR env var still wins at run time.
#ifndef GO2V_GC_DIVISOR
#define GO2V_GC_DIVISOR 2
#endif
#define GC_set_free_space_divisor(x) GC_set_free_space_divisor(GO2V_GC_DIVISOR)

#if defined(__x86_64__) && !defined(GO2V_V_CLOSURES)

// closures run from GC objects: V's main sets 0 before GC_INIT
#define GC_set_pages_executable(x) GC_set_pages_executable(1)

// Every call of V's closure_create_with_data goes to go2v_gc_closure_create;
// V's own definition (its first parameter starts with the token `voidptr`)
// is renamed to builtin__closure__closure_create_with_data_v. The probe
// pastes the first token of the first argument: call sites pass a plain
// function name there.
#define GO2V_CAT_(a, b) a##b
#define GO2V_CAT(a, b) GO2V_CAT_(a, b)
#define GO2V_PICK_(x, n, ...) n
#define GO2V_PICK(...) GO2V_PICK_(__VA_ARGS__, 0, ~)
#define GO2V_PROBE_voidptr ~, 1,
#define GO2V_CC_1 builtin__closure__closure_create_with_data_v
#define GO2V_CC_0 go2v_gc_closure_create
#define builtin__closure__closure_create_with_data(f, d, o) \
	GO2V_CAT(GO2V_CC_, GO2V_PICK(GO2V_CAT(GO2V_PROBE_, f)))(f, d, o)

// sets up V's closure_get_data thunk, which the closure bodies call
void builtin__closure__closure_ensure_initialized(void);

static void *go2v_gc_closure_create(void *func, void *data, _Bool owns_data) {
	static volatile int inited;
	(void)owns_data;
	if (!inited) {
		builtin__closure__closure_ensure_initialized();
		// V's libgc runs without all-interior-pointers: make a pointer to
		// the trampoline (offset 16) keep its object alive
		GC_register_displacement(16);
		inited = 1;
	}
	unsigned char *o = (unsigned char *)GC_malloc(32);
	((void **)o)[0] = data;
	((void **)o)[1] = func;
	unsigned char *c = o + 16;
	// movq xmm15, QWORD PTR [rip-25]   (rip = o+25 -> o+0: the context)
	// jmp QWORD PTR [rip-23]           (rip = o+31 -> o+8: the function)
	// int3
	static const unsigned char code[16] = {0xF3, 0x44, 0x0F, 0x7E, 0x3D, 0xE7, 0xFF, 0xFF, 0xFF,
		0xFF, 0x25, 0xE9, 0xFF, 0xFF, 0xFF, 0xCC};
	__builtin_memcpy(c, code, 16);
	return c;
}

#endif
#endif
