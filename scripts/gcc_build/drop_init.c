// go2v_drop_init_text runs right after V's _vinit: it drops the resident
// pages of the program's code mapping (MADV_DONTNEED). Package inits and
// reflect descriptor registration touch ~10 MB of code that never runs
// again; the pages that do run are faulted back in from the page cache. The
// code mapping is read-only and never relocated, so nothing is lost.
// It drops right away (lower peak RSS for short CLI runs) and once more
// 2 s later on a side thread: startup code after the inits (gateway setup)
// also runs only once (gateway idle RSS 52 -> 37 MB).
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include <sys/mman.h>
#include <stddef.h>
#include <pthread.h>
#include <unistd.h>

static void drop_now(void) {
	FILE *f = fopen("/proc/self/maps", "r");
	if (!f) return;
	char line[512];
	unsigned long self = (unsigned long)&drop_now;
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

static void *drop_later(void *arg) {
	(void)arg;
	sleep(2);
	drop_now();
	return NULL;
}

#ifndef GO2V_DROP_INIT
#define GO2V_DROP_INIT 0
#endif

void go2v_drop_init_text(void) {
	// opt-in per build (build.sh DROP_INIT=1): worth it for long-running
	// servers; a short CLI run gains little and pays the page faults
	if (!GO2V_DROP_INIT || getenv("GO2V_KEEP_INIT_TEXT")) return;
	drop_now();
	// a plain pthread: it never allocates from the GC heap
	pthread_t t;
	pthread_attr_t a;
	pthread_attr_init(&a);
	pthread_attr_setdetachstate(&a, PTHREAD_CREATE_DETACHED);
	pthread_attr_setstacksize(&a, 64 << 10);
	pthread_create(&t, &a, drop_later, NULL);
	pthread_attr_destroy(&a);
}

// go2v_pre_init runs right before _vinit: it grows the GC heap to 12 MB at
// once. Package inits allocate ~10 MB; growing from libgc's small default
// heap collects many times on the way (a fifth of the startup instructions
// of picoclaw), for +2.5 MB idle RSS. 12 MB still leaves one collection in
// picoclaw's inits; 24 MB removes it (startup 27.8 -> 23.8 ms CPU) but the
// bigger heap keeps 4.5 MB more RSS after gateway load, and the one-shot
// agent CPU did not move: kept at 12 MB. GC_INITIAL_HEAP_SIZE still overrides.
extern int GC_expand_hp(size_t);
void go2v_pre_init(void) {
	if (!getenv("GC_INITIAL_HEAP_SIZE")) GC_expand_hp((size_t)12 << 20);
}
