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
#if defined(_VGCBOEHM) || defined(CUSTOM_DEFINE_gcboehm)

// Free-space divisor. V's main sets 1 (collect rarely); 2 trades ~10% more
// GC CPU for a much smaller heap on long-running servers (picoclaw gateway
// RSS after load 87-89 -> 68-76 MB). Set before GC_INIT, so the
// GC_FREE_SPACE_DIVISOR env var still wins at run time.
#ifndef GO2V_GC_DIVISOR
#define GO2V_GC_DIVISOR 2
#endif
// V 0.5.3 includes this header before its own GC prototypes: the argument
// is pasted so `size_t` (the prototype) stays and V's `1` becomes ours
#define GO2V_FSD_size_t size_t
#define GO2V_FSD_1 GO2V_GC_DIVISOR
#define GC_set_free_space_divisor(x) GC_set_free_space_divisor(GO2V_FSD_##x)

#if defined(__x86_64__) && !defined(GO2V_V_CLOSURES)

// closures run from GC objects: V's main sets 0 before GC_INIT
#define GO2V_PE_int int
#define GO2V_PE_0 1
#define GO2V_PE_1 1
#define GC_set_pages_executable(x) GC_set_pages_executable(GO2V_PE_##x)

// Every call of V's closure_create_with_data goes to go2v_gc_closure_create;
// V's own definition and prototype (first parameter `void* func`) keep
// their name. Call sites pass a function name or `(void*)name`: a leading
// paren is probed first (pasting onto `(` is invalid), then the first token.
#define GO2V_CAT_(a, b) a##b
#define GO2V_CAT(a, b) GO2V_CAT_(a, b)
#define GO2V_PICK_(x, n, ...) n
#define GO2V_PICK(...) GO2V_PICK_(__VA_ARGS__, 0, ~)
#define GO2V_PAREN_PROBE(...) ~, 1,
#define GO2V_PROBE_void ~, 1,
#define GO2V_PROBE_voidptr ~, 1,
#define GO2V_CCP_1(f) 0
#define GO2V_CCP_0(f) GO2V_PICK(GO2V_CAT(GO2V_PROBE_, f))
#define GO2V_CC_SEL(f) GO2V_CAT(GO2V_CCP_, GO2V_PICK(GO2V_PAREN_PROBE f))(f)
#define GO2V_CC_1 closure__closure_create_with_data
#define GO2V_CC_0 go2v_gc_closure_create
#define closure__closure_create_with_data(f, d, o) \
	GO2V_CAT(GO2V_CC_, GO2V_CC_SEL(f))(f, d, o)

// sets up V's closure_get_data thunk, which the closure bodies call
void closure__closure_ensure_initialized(void);

// defined in gcclo.c: V 0.5.3 splits the program C (-parallel-cc) only
// when the native headers hold no definitions with static storage
void *go2v_gc_closure_create(void *func, void *data, _Bool owns_data);

#endif
#endif
