// gc_closure.c: garbage-collected V closures for go2v builds (amd64).
//
// V allocates closure trampolines in its own executable pages and keeps
// every closure's context in a global map until the closure is destroyed,
// which V only does for closures that do not escape. Go code creates
// escaping closures all the time (zerolog formatters, context cancel funcs,
// callbacks), so a long-running go2v program keeps every one of them and
// everything they capture: the picoclaw gateway grew by ~1 MB per message.
//
// Here a closure is one 32-byte GC object: [context][function][trampoline].
// A function value points at the trampoline inside the object, so the
// collector (offset 16 registered as a valid displacement, heap pages
// executable) keeps the object
// and its context alive exactly as long as the function value is reachable.
// build.sh renames V's closure_create_with_data so this one is linked, and
// turns on executable heap pages.
#include <stdint.h>
#include <string.h>

extern void *GC_malloc(size_t);
extern void GC_register_displacement(size_t);
// sets up V's closure_get_data thunk, which the closure bodies call
extern void builtin__closure__closure_ensure_initialized(void);
static volatile int inited;

void *builtin__closure__closure_create_with_data(void *func, void *data, _Bool owns_data) {
	(void)owns_data;
	if (!inited) {
		builtin__closure__closure_ensure_initialized();
		// V's libgc runs without all-interior-pointers: make a pointer to
		// the trampoline (offset 16) keep its object alive
		GC_register_displacement(16);
		inited = 1;
	}
	unsigned char *o = GC_malloc(32);
	((void **)o)[0] = data;
	((void **)o)[1] = func;
	unsigned char *c = o + 16;
	// movq xmm15, QWORD PTR [rip-25]   (rip = o+25 -> o+0: the context)
	static const unsigned char movq[5] = {0xF3, 0x44, 0x0F, 0x7E, 0x3D};
	memcpy(c, movq, 5);
	int32_t d = -25;
	memcpy(c + 5, &d, 4);
	// jmp QWORD PTR [rip-23]           (rip = o+31 -> o+8: the function)
	c[9] = 0xFF;
	c[10] = 0x25;
	d = -23;
	memcpy(c + 11, &d, 4);
	c[15] = 0xCC;
	return c;
}
