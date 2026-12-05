#!/usr/bin/env python3
"""gsched.py out_*.c : C post-pass for GSCHED=1 builds (see gsched.c).

- Detached `go`/`spawn` sites (pthread_create followed by pthread_detach of
  the same handle) start a green goroutine: go2v_gspawn, no detach.
- V's sync.Semaphore methods forward to the green semaphore (the old body is
  kept under a dead static name, so inlined copies cannot survive).
- V's sync.Mutex and sync.RwMutex (go_sync.Mutex/RWMutex and V `lock`
  blocks) park goroutines too.
- V's channel spin counts drop to 1.
- go_time.sleep parks the goroutine instead of the carrier thread.
Idempotent: rewritten text no longer matches the patterns.
"""
import re
import sys

DECL = ('int go2v_gspawn(void*, void*, void*, void*); void go2v_gsem_init(void*, unsigned); '
        'void go2v_gsem_post(void*); void go2v_gsem_wait(void*); int go2v_gsem_try_wait(void*); '
        'int go2v_gsem_timed_wait(void*, long long); void go2v_gsem_destroy(void*); void go2v_gsleep(long long); '
        'void go2v_gmutex_init(void*); void go2v_gmutex_lock(void*); void go2v_gmutex_unlock(void*); int go2v_gmutex_try_lock(void*); '
        'void go2v_grw_init(void*); void go2v_grw_rlock(void*); void go2v_grw_lock(void*); int go2v_grw_try_rlock(void*); '
        'int go2v_grw_try_lock(void*); void go2v_grw_runlock(void*); void go2v_grw_unlock(void*);\n')

SPAWN = re.compile(r'(\t+int (_t\d+)_thr_res = )pthread_create\(&(thread__t\d+), ([^\n]*)\);\n'
                   r'(\t+if \(\2_thr_res\)[^\n]*\n)(\t+)pthread_detach\(\3\);\n')

# V definition header -> forwarding body
SEM = {
    r'((?:inline )?void sync__Semaphore_init\(sync__Semaphore\* sem, u32 n\)) \{':
        'go2v_gsem_init(sem, n); }',
    r'((?:inline )?void sync__Semaphore_post\(sync__Semaphore\* sem\)) \{':
        'go2v_gsem_post(sem); }',
    r'((?:inline )?void sync__Semaphore_wait\(sync__Semaphore\* sem\)) \{':
        'go2v_gsem_wait(sem); }',
    r'((?:inline )?bool sync__Semaphore_try_wait\(sync__Semaphore\* sem\)) \{':
        'return go2v_gsem_try_wait(sem); }',
    r'((?:inline )?bool sync__Semaphore_timed_wait\(sync__Semaphore\* sem, time__Duration timeout\)) \{':
        'return go2v_gsem_timed_wait(sem, timeout); }',
    r'((?:inline )?void sync__Semaphore_destroy\(sync__Semaphore\* sem\)) \{':
        'go2v_gsem_destroy(sem); }',
    r'((?:inline )?void sync__Mutex_init\(sync__Mutex\* m\)) \{':
        'go2v_gmutex_init(m); }',
    r'((?:inline )?void sync__Mutex_lock\(sync__Mutex\* m\)) \{':
        'go2v_gmutex_lock(m); }',
    r'((?:inline )?void sync__Mutex_unlock\(sync__Mutex\* m\)) \{':
        'go2v_gmutex_unlock(m); }',
    r'((?:inline )?bool sync__Mutex_try_lock\(sync__Mutex\* m\)) \{':
        'return go2v_gmutex_try_lock(m); }',
    r'((?:inline )?void sync__Mutex_destroy\(sync__Mutex\* m\)) \{':
        '(void)m; }',
    r'((?:inline )?void sync__RwMutex_init\(sync__RwMutex\* m\)) \{':
        'go2v_grw_init(m); }',
    r'((?:inline )?void sync__RwMutex_rlock\(sync__RwMutex\* m\)) \{':
        'go2v_grw_rlock(m); }',
    r'((?:inline )?void sync__RwMutex_lock\(sync__RwMutex\* m\)) \{':
        'go2v_grw_lock(m); }',
    r'((?:inline )?bool sync__RwMutex_try_rlock\(sync__RwMutex\* m\)) \{':
        'return go2v_grw_try_rlock(m); }',
    r'((?:inline )?bool sync__RwMutex_try_wlock\(sync__RwMutex\* m\)) \{':
        'return go2v_grw_try_lock(m); }',
    r'((?:inline )?void sync__RwMutex_runlock\(sync__RwMutex\* m\)) \{':
        'go2v_grw_runlock(m); }',
    r'((?:inline )?void sync__RwMutex_unlock\(sync__RwMutex\* m\)) \{':
        'go2v_grw_unlock(m); }',
    r'((?:inline )?void sync__RwMutex_destroy\(sync__RwMutex\* m\)) \{':
        '(void)m; }',
    r'(void go_time__sleep\(go_time__Duration_ d\)) \{':
        'go2v_gsleep(d); }',
}


def dead(header):
    # same parameters, private name: `T name(params) {` -> `static T name_v(params) {`
    h = re.sub(r'^inline ', '', header)
    return 'static __attribute__((unused)) ' + re.sub(r' (\w+)\(', r' \1_gsched_old(', h, count=1)


def main():
    for path in sys.argv[1:]:
        src = open(path).read()
        out = SPAWN.sub(lambda m: f'{m.group(1)}go2v_gspawn(&{m.group(3)}, {m.group(4)});\n{m.group(5)}', src)
        # V's channels spin (750 CAS + 4000 try_wait) before they block; on a
        # carrier that only delays the goroutine they wait for
        out = re.sub(r'^(const u32 _const_sync__spinloops(?:_sem)?) = \d+;', r'\1 = 1;', out, flags=re.M)
        for pat, body in SEM.items():
            out = re.sub('^' + pat + r'[ \t]*$', lambda m, b=body: f'{m.group(1)} {{ {b}\n{dead(m.group(1))} {{', out, flags=re.M)
        if out != src:
            if 'int go2v_gspawn(void*' not in out:
                out = DECL + out
            open(path, 'w').write(out)


if __name__ == '__main__':
    main()
