// gcclo.c: GC-collected closures (see go2v_gc.h), compiled on its own.
#if defined(__x86_64__)
#include <stddef.h>

void *GC_malloc(size_t);
void GC_register_displacement(size_t);
void closure__closure_ensure_initialized(void);

void *go2v_gc_closure_create(void *func, void *data, _Bool owns_data) {
	static volatile int inited;
	(void)owns_data;
	if (!inited) {
		closure__closure_ensure_initialized();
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
