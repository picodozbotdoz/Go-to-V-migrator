// gsched.c: M:N goroutines for go2v builds (x86-64 Linux, linked by build.sh
// when GSCHED=1). A V `spawn` that go2v emits for a Go `go` statement starts
// a green goroutine (G) with its own mmap'd stack instead of an OS thread.
// G's run on a few carrier threads. V's sync.Semaphore (under every channel
// operation, select, WaitGroup and go_time sleep/timers) is replaced by a
// semaphore that parks a G and lets its carrier run other G's; OS threads
// (main, the timer thread) still block on a futex. Anything else that blocks
// (a socket read, accept, a contended pthread mutex, a spin loop) blocks the
// carrier: a monitor thread starts another carrier when a runnable G has
// waited 1 ms while no carrier took work (like Go's sysmon hand-off), so progress
// never depends on a blocked carrier. Idle carriers exit after 2 s.
//
// GC: each carrier tells libgc the stack bottom of the G it runs
// (GC_set_stackbottom, under the allocator lock, which also keeps collections
// out of a switch), and a push_other_roots hook scans the live part
// [saved sp, top) of every G that is not running. G records are
// uncollectable GC objects, so the spawn argument stays reachable.
#define GC_THREADS 1
#define _GNU_SOURCE
#include <gc/gc.h>
#include <gc/gc_mark.h>
#include <pthread.h>
#include <stdint.h>
#include <stdlib.h>
#include <string.h>
#include <errno.h>
#include <time.h>
#include <limits.h>
#include <sys/mman.h>
#include <sys/syscall.h>
#include <linux/futex.h>
#include <unistd.h>
#include <sched.h>
#include <stdio.h>

#define STACK_SIZE (8u << 20) /* same as V's spawn */
#define GUARD 4096
#define KEEP_HOT (64u << 10)  /* stack bytes kept resident in the cache */
#define STACK_CACHE 64
#define HANDOFF_NS 1000000LL
#define IDLE_EXIT_NS 2000000000LL

enum { G_RUNNABLE, G_RUNNING, G_PARKED, G_EXITED };

typedef struct G {
	void *sp;               // saved stack pointer while not running
	char *stk;              // mmap base (guard page first)
	struct GC_stack_base sb; // cold end for libgc
	void *(*fn)(void *);
	void *arg;
	struct G *next;          // run queue
	struct G *anext, *aprev; // all G's (changed under the GC allocator lock)
	volatile int state;
	volatile int *unlock_after; // spinlock to release once switched out
	long long enq_ns;
} G;

typedef struct Carrier {
	void *sched_sp;
	void *gch;
	struct GC_stack_base sb;
	G *cur;
} Carrier;

static __thread Carrier *self_c;
__attribute__((noinline, noipa)) static Carrier *getself(void) { return self_c; }

extern void go2v_gswap(void **save_sp, void *new_sp);
extern void go2v_gentry(void);
__asm__(
	".text\n"
	".globl go2v_gswap\n.type go2v_gswap,@function\n"
	"go2v_gswap:\n"
	"  pushq %rbp\n  pushq %rbx\n  pushq %r12\n  pushq %r13\n  pushq %r14\n  pushq %r15\n"
	"  subq $8, %rsp\n  stmxcsr (%rsp)\n  fnstcw 4(%rsp)\n"
	"  movq %rsp, (%rdi)\n  movq %rsi, %rsp\n"
	"  ldmxcsr (%rsp)\n  fldcw 4(%rsp)\n  addq $8, %rsp\n"
	"  popq %r15\n  popq %r14\n  popq %r13\n  popq %r12\n  popq %rbx\n  popq %rbp\n"
	"  ret\n"
	".size go2v_gswap,.-go2v_gswap\n"
	".globl go2v_gentry\n.type go2v_gentry,@function\n"
	"go2v_gentry:\n"
	"  movq %r12, %rdi\n  andq $-16, %rsp\n  call go2v_gmain\n  ud2\n"
	".size go2v_gentry,.-go2v_gentry\n");

static pthread_mutex_t sl = PTHREAD_MUTEX_INITIALIZER;
static pthread_cond_t ccond; // idle carriers (CLOCK_MONOTONIC)
static pthread_cond_t mcond; // monitor (CLOCK_MONOTONIC)
__attribute__((constructor)) static void gsched_init(void) {
	pthread_condattr_t a;
	pthread_condattr_init(&a);
	pthread_condattr_setclock(&a, CLOCK_MONOTONIC);
	pthread_cond_init(&ccond, &a);
	pthread_cond_init(&mcond, &a);
	pthread_condattr_destroy(&a);
}
static G *rq_head, *rq_tail;
static int n_carriers, n_idle, mon_started, mon_sleeping;
static G *all_g;
static char *stack_cache[STACK_CACHE];
static int n_stack_cache;
static GC_push_other_roots_proc old_push;
static long long mon_deadline; // when the monitor wakes next (0: never)
static long long last_deq_ns;  // last time a carrier took a G (or one was added)

static long long now_ns(void) {
	struct timespec t;
	clock_gettime(CLOCK_MONOTONIC, &t);
	return (long long)t.tv_sec * 1000000000LL + t.tv_nsec;
}
static void abs_ts(struct timespec *ts, long long mono_ns) {
	ts->tv_sec = mono_ns / 1000000000LL;
	ts->tv_nsec = mono_ns % 1000000000LL;
}

// ---- timers for timed semaphore waits of G's (owned by the monitor)
typedef struct W {
	struct W *next, *prev;
	G *g;                 // NULL: an OS thread waiting on done
	volatile int done;    // futex word
	int ok;               // 1: got the semaphore, 0: timed out
	void *sem;
	long long deadline;
	int hidx;             // index in the timer heap, -1 if not there
} W;
static W **th;
static int th_n, th_cap;
static void th_swap(int i, int j) { W *t = th[i]; th[i] = th[j]; th[j] = t; th[i]->hidx = i; th[j]->hidx = j; }
static void th_up(int i) { while (i > 0 && th[(i - 1) / 2]->deadline > th[i]->deadline) { th_swap(i, (i - 1) / 2); i = (i - 1) / 2; } }
static void th_down(int i) {
	for (;;) {
		int l = 2 * i + 1, r = l + 1, m = i;
		if (l < th_n && th[l]->deadline < th[m]->deadline) m = l;
		if (r < th_n && th[r]->deadline < th[m]->deadline) m = r;
		if (m == i) return;
		th_swap(i, m);
		i = m;
	}
}
static void th_add(W *w) {
	if (th_n == th_cap) { th_cap = th_cap ? th_cap * 2 : 64; th = realloc(th, th_cap * sizeof(W *)); }
	th[th_n] = w; w->hidx = th_n++; th_up(w->hidx);
}
static void th_del(W *w) {
	int i = w->hidx;
	if (i < 0) return;
	w->hidx = -1;
	th_n--;
	if (i != th_n) { th[i] = th[th_n]; th[i]->hidx = i; th_up(i); th_down(th[i]->hidx); }
}

// ---- GC roots: the live part of every G stack that is not running
static void push_g_stacks(void) {
	if (old_push) old_push();
	for (G *g = all_g; g; g = g->anext)
		if (g->state != G_RUNNING && g->sp) GC_push_all_eager(g->sp, g->sb.mem_base);
}

static void start_thread(void *(*f)(void *)) {
	pthread_t t;
	pthread_attr_t a;
	pthread_attr_init(&a);
	pthread_attr_setstacksize(&a, 256 << 10);
	pthread_attr_setdetachstate(&a, PTHREAD_CREATE_DETACHED);
	if (pthread_create(&t, &a, f, NULL)) abort();
	pthread_attr_destroy(&a);
}

static void *carrier_main(void *);
static void *monitor_main(void *);

// enqueue a runnable G (sl held)
static void rq_push_locked(G *g) {
	g->state = G_RUNNABLE;
	g->next = NULL;
	g->enq_ns = now_ns();
	if (rq_tail) rq_tail->next = g; else rq_head = g;
	rq_tail = g;
	if (n_idle > 0) pthread_cond_signal(&ccond);
	// the monitor watches every queued G: a signalled idle carrier may still
	// pick a G that blocks it before it gets to this one
	if (mon_sleeping && (mon_deadline == 0 || mon_deadline > g->enq_ns + HANDOFF_NS)) pthread_cond_signal(&mcond);
}
static void ready(G *g) {
	pthread_mutex_lock(&sl);
	rq_push_locked(g);
	pthread_mutex_unlock(&sl);
}

// ---- switching. Every switch: GC lock, stack bottom, swap, GC unlock.
static void switch_out(G *g, int state) {
	Carrier *c = getself();
	GC_alloc_lock();
	GC_set_stackbottom(c->gch, &c->sb);
	g->state = state;
	c->cur = NULL;
	go2v_gswap(&g->sp, c->sched_sp);
	GC_alloc_unlock();
}

void go2v_gmain(G *g) {
	GC_alloc_unlock();
	g->fn(g->arg);
	switch_out(g, G_EXITED);
	__builtin_unreachable();
}

static char *stack_get(void) {
	pthread_mutex_lock(&sl);
	char *s = n_stack_cache ? stack_cache[--n_stack_cache] : NULL;
	pthread_mutex_unlock(&sl);
	if (s) return s;
	s = mmap(NULL, STACK_SIZE, PROT_READ | PROT_WRITE, MAP_PRIVATE | MAP_ANONYMOUS | MAP_NORESERVE | MAP_STACK, -1, 0);
	if (s == MAP_FAILED) abort();
	mprotect(s, GUARD, PROT_NONE);
	return s;
}
static void stack_put(char *s) {
	madvise(s + GUARD, STACK_SIZE - GUARD - KEEP_HOT, MADV_DONTNEED);
	pthread_mutex_lock(&sl);
	if (n_stack_cache < STACK_CACHE) { stack_cache[n_stack_cache++] = s; s = NULL; }
	pthread_mutex_unlock(&sl);
	if (s) munmap(s, STACK_SIZE);
}

static void run_g(Carrier *c, G *g) {
	GC_alloc_lock();
	GC_set_stackbottom(c->gch, &g->sb);
	g->state = G_RUNNING;
	c->cur = g;
	go2v_gswap(&c->sched_sp, g->sp);
	GC_alloc_unlock();
	if (g->unlock_after) {
		__atomic_store_n(g->unlock_after, 0, __ATOMIC_RELEASE);
		g->unlock_after = NULL;
	}
	if (g->state == G_RUNNABLE) { // yielded: back to the end of the queue
		ready(g);
		return;
	}
	if (g->state == G_EXITED) {
		GC_alloc_lock();
		if (g->aprev) g->aprev->anext = g->anext; else all_g = g->anext;
		if (g->anext) g->anext->aprev = g->aprev;
		GC_alloc_unlock();
		stack_put(g->stk);
		GC_free(g);
	}
}

static void *carrier_main(void *unused) {
	(void)unused;
	Carrier c;
	memset(&c, 0, sizeof c);
	self_c = &c;
	c.gch = GC_get_my_stackbottom(&c.sb);
	pthread_mutex_lock(&sl);
	for (;;) {
		long long idle_since = now_ns();
		while (!rq_head) {
			struct timespec ts;
			abs_ts(&ts, idle_since + IDLE_EXIT_NS);
			n_idle++;
			int r = pthread_cond_timedwait(&ccond, &sl, &ts);
			n_idle--;
			if (r == ETIMEDOUT && !rq_head && n_carriers > 1) {
				n_carriers--;
				pthread_mutex_unlock(&sl);
				return NULL;
			}
			if (r == ETIMEDOUT) idle_since = now_ns();
		}
		G *g = rq_head;
		last_deq_ns = now_ns();
		rq_head = g->next;
		if (!rq_head) rq_tail = NULL;
		pthread_mutex_unlock(&sl);
		run_g(&c, g);
		pthread_mutex_lock(&sl);
	}
}

// the monitor: fires timed waits, and adds a carrier when runnable work
// waits while no carrier makes progress
static void *monitor_main(void *unused) {
	(void)unused;
	int trace = getenv("GO2V_GSCHED_TRACE") != NULL;
	pthread_mutex_lock(&sl);
	for (;;) {
		long long t = now_ns();
		while (th_n > 0 && th[0]->deadline <= t) {
			W *w = th[0];
			volatile int *lk = &((volatile int *)w->sem)[0];
			// lock order is semaphore -> sl, so only try the semaphore here
			if (__atomic_exchange_n(lk, 1, __ATOMIC_ACQUIRE)) {
				pthread_mutex_unlock(&sl);
				sched_yield();
				pthread_mutex_lock(&sl);
				t = now_ns();
				continue;
			}
			th_del(w);
			int fire = !w->done;
			if (fire) {
				// unlink from the semaphore's waiter list
				void **hp = (void **)((char *)w->sem + 8);
				void **tp = (void **)((char *)w->sem + 16);
				if (w->prev) w->prev->next = w->next; else *hp = w->next;
				if (w->next) w->next->prev = w->prev; else *tp = w->prev;
				w->ok = 0;
				w->done = 1;
			}
			__atomic_store_n(lk, 0, __ATOMIC_RELEASE);
			if (fire) rq_push_locked(w->g);
		}
		long long dl = 0;
		// no carrier took a G for HANDOFF_NS while one waits: every carrier
		// is blocked (syscall, lock, long computation). A collection stops
		// all carriers too, so at most one carrier per HANDOFF_NS.
		if (rq_head) {
			long long since = rq_head->enq_ns > last_deq_ns ? rq_head->enq_ns : last_deq_ns;
			if (n_idle == 0 && t - since >= HANDOFF_NS) {
				n_carriers++;
				if (trace) fprintf(stderr, "gsched: carrier %d at %lld ms (rq head %p fn %p)\n", n_carriers, t / 1000000, (void *)rq_head, (void *)rq_head->fn);
				last_deq_ns = t; // the new carrier gets one grace period
				pthread_mutex_unlock(&sl);
				start_thread(carrier_main);
				pthread_mutex_lock(&sl);
				continue;
			}
			dl = since + HANDOFF_NS > t ? since + HANDOFF_NS : t + HANDOFF_NS;
		}
		if (th_n > 0 && (dl == 0 || th[0]->deadline < dl)) dl = th[0]->deadline;
		mon_deadline = dl;
		mon_sleeping = 1;
		if (dl) {
			struct timespec ts;
			abs_ts(&ts, dl);
			pthread_cond_timedwait(&mcond, &sl, &ts);
		} else {
			pthread_cond_wait(&mcond, &sl);
		}
		mon_sleeping = 0;
	}
	return NULL;
}

// go2v_gspawn replaces pthread_create at go2v's `go` sites (the thread is
// detached and never joined there, so *t is unused).
int go2v_gspawn(pthread_t *t, const pthread_attr_t *attr, void *(*fn)(void *), void *arg) {
	(void)attr;
	if (t) memset(t, 0, sizeof *t);
	G *g = GC_malloc_uncollectable(sizeof(G));
	memset(g, 0, sizeof *g);
	g->fn = fn;
	g->arg = arg;
	g->stk = stack_get();
	uintptr_t top = ((uintptr_t)g->stk + STACK_SIZE) & ~(uintptr_t)15;
	g->sb.mem_base = (void *)top;
	uint64_t *sp = (uint64_t *)(top - 16);
	sp[0] = (uint64_t)(uintptr_t)go2v_gentry; // ret target of the first swap
	sp[1] = 0;
	sp -= 7;
	sp[0] = 0x1F80 | ((uint64_t)0x037F << 32); // mxcsr, x87 control word
	sp[1] = 0;                                    // r15
	sp[2] = 0;                                    // r14
	sp[3] = 0;                                    // r13
	sp[4] = (uint64_t)(uintptr_t)g;               // r12
	sp[5] = 0;                                    // rbx
	sp[6] = 0;                                    // rbp
	g->sp = sp;
	g->state = G_RUNNABLE;
	GC_alloc_lock();
	if (!old_push && GC_get_push_other_roots() != push_g_stacks) {
		old_push = GC_get_push_other_roots();
		GC_set_push_other_roots(push_g_stacks);
	}
	g->anext = all_g;
	if (all_g) all_g->aprev = g;
	all_g = g;
	GC_alloc_unlock();
	pthread_mutex_lock(&sl);
	int need_carrier = 0, need_mon = 0;
	if (!mon_started) { mon_started = 1; need_mon = 1; }
	if (n_carriers == 0) { n_carriers = 1; need_carrier = 1; }
	rq_push_locked(g);
	pthread_mutex_unlock(&sl);
	if (need_mon) start_thread(monitor_main);
	if (need_carrier) start_thread(carrier_main);
	return 0;
}

// ---- blocking objects in place of V's sync.Semaphore (sem_t storage, 32
// bytes), sync.Mutex (pthread_mutex_t, 40) and sync.RwMutex
// (pthread_rwlock_t, 56). All zero is a valid empty semaphore / unlocked
// mutex. Waiters queue FIFO under a spinlock; head and tail sit at offsets 8
// and 16 in every layout (the monitor unlinks timed-out semaphore waiters).
typedef struct {
	volatile int lk;
	unsigned cnt;     // semaphore: count; mutex: 1 when locked; rw: readers
	W *head, *tail;
	int writer;       // rw: a writer holds it
} GSem;
_Static_assert(sizeof(GSem) <= 32, "GSem must fit in sem_t");

static inline void sem_lock(GSem *s) {
	while (__atomic_exchange_n(&s->lk, 1, __ATOMIC_ACQUIRE))
		while (__atomic_load_n(&s->lk, __ATOMIC_RELAXED)) __builtin_ia32_pause();
}
static inline void sem_unlock(GSem *s) { __atomic_store_n(&s->lk, 0, __ATOMIC_RELEASE); }

static void futex_wake(volatile int *p) { syscall(SYS_futex, p, FUTEX_WAKE_PRIVATE, 1, NULL, NULL, 0); }

static void unlink_w(GSem *s, W *w) {
	if (w->prev) w->prev->next = w->next; else s->head = w->next;
	if (w->next) w->next->prev = w->prev; else s->tail = w->prev;
}

// grant: pop the head waiter (s locked); returns it for wake_w after unlock
static W *pop_w(GSem *s) {
	W *w = s->head;
	s->head = w->next;
	if (s->head) s->head->prev = NULL; else s->tail = NULL;
	w->ok = 1;
	return w;
}
// called after sem_unlock: G -> run queue, OS thread -> futex
static void wake_w(W *w, G *g) {
	if (g) ready(g);
	else futex_wake(&w->done); // a stale address is harmless: waiters loop
}
// mark w granted (s locked) and remember what to wake
static G *grant_w(W *w) {
	G *g = w->g;
	if (g) w->done = 1; else __atomic_store_n(&w->done, 1, __ATOMIC_RELEASE);
	return g;
}

// w is linked at the tail and s is locked. Blocks until granted (returns 1)
// or timed out (0); timeout_ns < 0 waits forever. Returns with s unlocked.
static int wait_linked(GSem *s, W *w, long long timeout_ns) {
	Carrier *c = getself();
	G *g = c ? c->cur : NULL;
	if (g) {
		w->g = g;
		if (timeout_ns > 0) {
			w->deadline = now_ns() + timeout_ns;
			pthread_mutex_lock(&sl);
			th_add(w);
			if (mon_sleeping && (mon_deadline == 0 || w->deadline < mon_deadline)) pthread_cond_signal(&mcond);
			pthread_mutex_unlock(&sl);
		}
		g->unlock_after = &s->lk; // the carrier unlocks once our context is saved
		switch_out(g, G_PARKED);
		if (timeout_ns > 0) {
			pthread_mutex_lock(&sl); // the monitor touches w only under sl
			th_del(w);
			pthread_mutex_unlock(&sl);
		}
		return w->ok;
	}
	sem_unlock(s);
	long long dl = timeout_ns > 0 ? now_ns() + timeout_ns : 0;
	while (!__atomic_load_n(&w->done, __ATOMIC_ACQUIRE)) {
		struct timespec rel, *rp = NULL;
		if (dl) {
			long long left = dl - now_ns();
			if (left <= 0) {
				sem_lock(s);
				int done = w->done;
				if (!done) unlink_w(s, w);
				sem_unlock(s);
				if (!done) return 0;
				break;
			}
			rel.tv_sec = left / 1000000000LL;
			rel.tv_nsec = left % 1000000000LL;
			rp = &rel;
		}
		syscall(SYS_futex, &w->done, FUTEX_WAIT_PRIVATE, 0, rp, NULL, 0);
	}
	return w->ok;
}

static void link_w(GSem *s, W *w) {
	memset(w, 0, sizeof *w);
	w->hidx = -1;
	w->sem = s;
	w->prev = s->tail;
	if (s->tail) s->tail->next = w; else s->head = w;
	s->tail = w;
}

// -- semaphore
void go2v_gsem_init(void *sp, unsigned n) {
	GSem *s = sp;
	memset(s, 0, sizeof *s);
	s->cnt = n;
}
void go2v_gsem_destroy(void *sp) { (void)sp; }

void go2v_gsem_post(void *sp) {
	GSem *s = sp;
	sem_lock(s);
	if (!s->head) {
		s->cnt++;
		sem_unlock(s);
		return;
	}
	W *w = pop_w(s);
	G *g = grant_w(w);
	sem_unlock(s);
	wake_w(w, g);
}

// V's channels spin on try_wait before they block, which on a carrier only
// burns the time slice of the goroutine they wait for: yield instead when
// other goroutines are runnable.
static void yield_if_busy(void) {
	if (!__atomic_load_n(&rq_head, __ATOMIC_RELAXED)) return;
	Carrier *c = getself();
	if (c && c->cur) switch_out(c->cur, G_RUNNABLE);
}

int go2v_gsem_try_wait(void *sp) {
	GSem *s = sp;
	if (__atomic_load_n(&s->cnt, __ATOMIC_RELAXED) == 0) {
		yield_if_busy();
		return 0;
	}
	sem_lock(s);
	int ok = s->cnt > 0;
	if (ok) s->cnt--;
	sem_unlock(s);
	return ok;
}

static int sem_wait_impl(GSem *s, long long timeout_ns) {
	sem_lock(s);
	if (s->cnt > 0) {
		s->cnt--;
		sem_unlock(s);
		return 1;
	}
	if (timeout_ns == 0) {
		sem_unlock(s);
		return 0;
	}
	W w;
	link_w(s, &w);
	return wait_linked(s, &w, timeout_ns);
}

void go2v_gsem_wait(void *sp) { sem_wait_impl(sp, -1); }
int go2v_gsem_timed_wait(void *sp, long long timeout_ns) {
	if (timeout_ns > 1000000000000000000LL) return sem_wait_impl(sp, -1); // V's infinite
	return sem_wait_impl(sp, timeout_ns < 0 ? 0 : timeout_ns);
}

// go_time.Sleep: a G parks on a private semaphore with a deadline
void go2v_gsleep(long long ns) {
	if (ns <= 0) return;
	Carrier *c = getself();
	if (!c || !c->cur) {
		struct timespec ts = {ns / 1000000000LL, ns % 1000000000LL};
		while (nanosleep(&ts, &ts) && errno == EINTR) {}
		return;
	}
	GSem s;
	memset(&s, 0, sizeof s);
	sem_wait_impl(&s, ns);
}

// -- mutex (Go semantics: any goroutine may unlock; ownership is handed to
// the first waiter, FIFO)
void go2v_gmutex_init(void *mp) { memset(mp, 0, sizeof(GSem)); }
void go2v_gmutex_lock(void *mp) {
	GSem *m = mp;
	sem_lock(m);
	if (!m->cnt) {
		m->cnt = 1;
		sem_unlock(m);
		return;
	}
	W w;
	link_w(m, &w);
	wait_linked(m, &w, -1);
}
int go2v_gmutex_try_lock(void *mp) {
	GSem *m = mp;
	sem_lock(m);
	int ok = !m->cnt;
	if (ok) m->cnt = 1;
	sem_unlock(m);
	return ok;
}
void go2v_gmutex_unlock(void *mp) {
	GSem *m = mp;
	sem_lock(m);
	if (!m->head) {
		m->cnt = 0;
		sem_unlock(m);
		return;
	}
	W *w = pop_w(m); // stays locked: ownership moves to w
	G *g = grant_w(w);
	sem_unlock(m);
	wake_w(w, g);
}

// -- rwmutex: FIFO, a queued writer blocks later readers. W.deadline holds
// the waiter kind (1 writer, 0 reader); rw waits never time out.
void go2v_grw_init(void *rp) { memset(rp, 0, sizeof(GSem)); }
static void rw_grant(GSem *r, W **ws, G **gs, int *n) {
	while (r->head && !r->writer && *n < 64) { // more readers: the next unlock
		W *w = r->head;
		if (w->deadline) {
			if (r->cnt) break;
			r->writer = 1;
		} else {
			r->cnt++;
		}
		pop_w(r);
		w->deadline = 0;
		ws[*n] = w;
		gs[*n] = grant_w(w);
		(*n)++;
		if (r->writer) break;
	}
}
static void rw_finish(W **ws, G **gs, int n) { for (int i = 0; i < n; i++) wake_w(ws[i], gs[i]); }
void go2v_grw_rlock(void *rp) {
	GSem *r = rp;
	sem_lock(r);
	if (!r->writer && !r->head) {
		r->cnt++;
		sem_unlock(r);
		return;
	}
	W w;
	link_w(r, &w);
	w.deadline = 0;
	wait_linked(r, &w, -1);
}
void go2v_grw_lock(void *rp) {
	GSem *r = rp;
	sem_lock(r);
	if (!r->writer && !r->cnt && !r->head) {
		r->writer = 1;
		sem_unlock(r);
		return;
	}
	W w;
	link_w(r, &w);
	w.deadline = 1;
	wait_linked(r, &w, -1);
}
int go2v_grw_try_rlock(void *rp) {
	GSem *r = rp;
	sem_lock(r);
	int ok = !r->writer && !r->head;
	if (ok) r->cnt++;
	sem_unlock(r);
	return ok;
}
int go2v_grw_try_lock(void *rp) {
	GSem *r = rp;
	sem_lock(r);
	int ok = !r->writer && !r->cnt && !r->head;
	if (ok) r->writer = 1;
	sem_unlock(r);
	return ok;
}
void go2v_grw_runlock(void *rp) {
	GSem *r = rp;
	W *ws[64]; G *gs[64]; int n = 0;
	sem_lock(r);
	if (r->cnt) r->cnt--;
	rw_grant(r, ws, gs, &n);
	sem_unlock(r);
	rw_finish(ws, gs, n);
}
void go2v_grw_unlock(void *rp) {
	GSem *r = rp;
	W *ws[64]; G *gs[64]; int n = 0;
	sem_lock(r);
	if (r->writer) r->writer = 0;
	else if (r->cnt) r->cnt--; // V's RwMutex.unlock after rlock
	rw_grant(r, ws, gs, &n);
	sem_unlock(r);
	rw_finish(ws, gs, n);
}
