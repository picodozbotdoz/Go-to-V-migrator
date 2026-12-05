// go2v_drop_init_text runs right after V's _vinit: it drops the resident
// pages of the program's code mapping (MADV_DONTNEED). Package inits and
// reflect descriptor registration touch ~10 MB of code that never runs
// again; the pages that do run are faulted back in from the page cache. The
// code mapping is read-only and never relocated, so nothing is lost.
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <stddef.h>

void go2v_drop_init_text(void) {
	if (getenv("GO2V_KEEP_INIT_TEXT")) return;
	FILE *f = fopen("/proc/self/maps", "r");
	if (!f) return;
	char line[512];
	unsigned long self = (unsigned long)&go2v_drop_init_text;
	while (fgets(line, sizeof line, f)) {
		unsigned long a, b; char perm[5];
		if (sscanf(line, "%lx-%lx %4s", &a, &b, perm) != 3) continue;
		if (self >= a && self < b) {
			if (strcmp(perm, "r-xp") == 0) madvise((void *)a, b - a, MADV_DONTNEED);
			break;
		}
	}
	fclose(f);
}

// go2v_pre_init runs right before _vinit: it grows the GC heap to 12 MB at
// once. Package inits allocate ~10 MB; growing from libgc's small default
// heap collects many times on the way (a fifth of the startup instructions
// of picoclaw), for +2.5 MB idle RSS. GC_INITIAL_HEAP_SIZE still overrides.
extern int GC_expand_hp(size_t);
void go2v_pre_init(void) {
	if (!getenv("GC_INITIAL_HEAP_SIZE")) GC_expand_hp((size_t)12 << 20);
}
