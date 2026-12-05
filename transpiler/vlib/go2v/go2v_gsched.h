// go2v_gsched.h: included by go2v.v when the goroutine scheduler (gsched.c)
// is built in. V's sync.Semaphore, sync.Mutex and sync.RwMutex (under every
// channel operation, select, WaitGroup, `lock` block and go_sync mutex) call
// these libc functions on their sem_t / pthread_mutex_t / pthread_rwlock_t
// storage; the macros send those calls in V's C to gsched.c, which parks the
// goroutine instead of its carrier thread. V's net module waits for a socket
// with select(): go2v_select parks the goroutine on the scheduler's epoll.
// time.sleep (nanosleep) parks the goroutine with a deadline.
// The libc headers come first, so their prototypes are not renamed.
#include <pthread.h>
#include <semaphore.h>
#include <sys/select.h>
#include <time.h>

int go2v_sem_init(void *, int, unsigned);
int go2v_sem_destroy(void *);
int go2v_sem_post(void *);
int go2v_sem_wait(void *);
int go2v_sem_trywait(void *);
int go2v_sem_timedwait(void *, const struct timespec *);
int go2v_mutex_init(void *, const void *);
int go2v_mutex_destroy(void *);
int go2v_mutex_lock(void *);
int go2v_mutex_unlock(void *);
int go2v_mutex_trylock(void *);
int go2v_rwlock_init(void *, const void *);
int go2v_rwlock_destroy(void *);
int go2v_rwlock_rdlock(void *);
int go2v_rwlock_wrlock(void *);
int go2v_rwlock_tryrdlock(void *);
int go2v_rwlock_trywrlock(void *);
int go2v_rwlock_unlock(void *);
int go2v_select(int, fd_set *, fd_set *, fd_set *, struct timeval *);
int go2v_gspawn(void *, void *, void *, void *);
int go2v_nanosleep(const struct timespec *, struct timespec *);

#define sem_init(s, p, n) go2v_sem_init(s, p, n)
#define sem_destroy(s) go2v_sem_destroy(s)
#define sem_post(s) go2v_sem_post(s)
#define sem_wait(s) go2v_sem_wait(s)
#define sem_trywait(s) go2v_sem_trywait(s)
#define sem_timedwait(s, t) go2v_sem_timedwait(s, t)
#define pthread_mutex_init(m, a) go2v_mutex_init(m, a)
#define pthread_mutex_destroy(m) go2v_mutex_destroy(m)
#define pthread_mutex_lock(m) go2v_mutex_lock(m)
#define pthread_mutex_unlock(m) go2v_mutex_unlock(m)
#define pthread_mutex_trylock(m) go2v_mutex_trylock(m)
#define pthread_rwlock_init(r, a) go2v_rwlock_init(r, a)
#define pthread_rwlock_destroy(r) go2v_rwlock_destroy(r)
#define pthread_rwlock_rdlock(r) go2v_rwlock_rdlock(r)
#define pthread_rwlock_wrlock(r) go2v_rwlock_wrlock(r)
#define pthread_rwlock_tryrdlock(r) go2v_rwlock_tryrdlock(r)
#define pthread_rwlock_trywrlock(r) go2v_rwlock_trywrlock(r)
#define pthread_rwlock_unlock(r) go2v_rwlock_unlock(r)
#define select(n, r, w, e, t) go2v_select(n, r, w, e, t)
#define nanosleep(q, r) go2v_nanosleep(q, r)
