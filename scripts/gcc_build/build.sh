#!/bin/bash
# build.sh SRC_DIR OUT_BIN : build a large go2v output with gcc -Os instead of
# tcc. One gcc run over the whole C file runs out of memory, so V splits the C
# with -parallel-cc (VJOBS chunks), a stub compiler (fakecc) refuses to compile
# the chunks, and this script patches and compiles them, then links with
# --gc-sections. For picoclaw this gives a 161 MB binary instead of 399 MB.
# Env: RESUME=1 (keep the C chunks of the last run, re-run the post-passes
# and compile the chunks whose text changed or that have no .o yet),
# DROP_INIT=1 (long-running servers: release the init-only code pages after
# startup, see drop_init.c; off by default), V (default v), VJOBS (16), GC_INITIAL_HEAP_SIZE (10 GB; lower it on
# machines with 16 GB RAM), JOBS (parallel gcc, 3; each needs ~3-10 GB),
# STRIP (1: drop the symbol table; 0 keeps it for gdb and panic backtraces),
# GC_DIVISOR (Boehm free-space divisor baked into main; go2v_gc.h sets 2, V's
# default is 1).
# GSCHED (1, the default on x86-64: M:N goroutines, see gsched.c; 0: one OS
# thread per goroutine).
# No unwind tables: V code does not unwind (saves ~18 MB).
set -e
S=$(cd "$(dirname "$0")" && pwd); SRC=$(cd "$1" && pwd); OUT=$(realpath -m "$2")
[ "$(uname -m)" = x86_64 ] || GSCHED=0; GSCHED=${GSCHED:-1}
V=${V:-v}; VROOT=$(dirname "$(readlink -f "$(command -v $V)")")
T=${WORK:-/tmp/gcc_build}; mkdir -p $T/c
if [ "$RESUME" != 1 ]; then rm -f $T/c/out_*
cat > $T/fakecc <<EOS
#!/bin/sh
# compile V's thirdparty objects with gcc; refuse the chunk compile/link
for a in "\$@"; do case "\$a" in *out_*.c|*out_*.o) exit 1;; esac; done
exec gcc "\$@"
EOS
chmod +x $T/fakecc
(ulimit -s unlimited; cd $SRC && VJOBS=${VJOBS:-16} GC_INITIAL_HEAP_SIZE=${GC_INITIAL_HEAP_SIZE:-10000000000} VTMP=$T/c \
  $V -enable-globals -w -dump-c-flags $T/cflags -parallel-cc -cc $T/fakecc -o $T/unused . ) || true
cd $T/c; ls out_x.c >/dev/null
fi
cd $T/c
# C post-passes. All are idempotent and run in both modes, so a RESUME build
# never links chunks that miss a pass; a chunk whose text changed loses its
# stale object and is compiled again.
# a chunk edited by hand since its object was built is stale too
for f in out_*.c; do [ ! -f ${f%.c}.o ] || [ ! $f -nt ${f%.c}.o ] || rm -f ${f%.c}.o; done
for f in out.h out_*.c; do md5sum $f; done > $T/sums.before
for f in out.h out_*.c; do echo "$f $(stat -c %Y $f)"; done > $T/mtimes.before
# gcc gives empty structs size 0 (V maps with struct{} values then realloc 0
# bytes and panic); use the one-byte pad that the tcc build has
sed -i -E 's/^#define E_STRUCT_DECL$/#define E_STRUCT_DECL unsigned char _dummy_pad/; s/^#define E_STRUCT$/#define E_STRUCT 0/' out.h
python3 $S/gccfix.py out_*.c
# TYPEIDX=1 turns V's remaining type_idx() if-chains into tables. Off by
# default: go2v's own code reads the type index of an any through
# go2v.any_tix, so only calls in V's runtime are left
[ "${TYPEIDX:-0}" = 0 ] || python3 $S/typeidx.py out_*.c
# DROP_INIT=1: drop the init-only code pages after _vinit (drop_init.c). The
# GC heap pre-size before the inits is go2v's own init (go2v.v)
grep -q go2v_drop_init_text out_x.c || sed -i 's/^\t_vinit(___argc, (voidptr)___argv);$/\t_vinit(___argc, (voidptr)___argv);\n\t{ extern void go2v_drop_init_text(void); go2v_drop_init_text(); }/' out_x.c
python3 $S/bigfn.py out_*.c
# GSCHED=1: goroutines are green threads on a few carrier threads (gsched.c).
# The pass rewrites chunks in place, so switching it off needs a non-RESUME build.
[ "$GSCHED" != 1 ] || python3 $S/gsched.py out_*.c
for f in out.h out_*.c; do md5sum $f; done | diff - $T/sums.before | awk '/^</{print $3}' > $T/changed
while read f; do [ "$f" = out.h ] && rm -f out_*.o || rm -f ${f%.c}.o; done < $T/changed
# the passes rewrite files they did not change: give those their old mtime
# back so the staleness check above stays meaningful on the next RESUME
while read f m; do grep -qx "$f" $T/changed || touch -d @$m $f; done < $T/mtimes.before
cd $T/c
gcc -O2 -DGO2V_DROP_INIT=${DROP_INIT:-0} -c $S/drop_init.c -o drop_init.o
TODO=$(for f in out_*.c; do [ -f ${f%.c}.o ] || echo $f; done)
INC="-I$VROOT/thirdparty/libgc/include -I$VROOT/thirdparty/stdatomic/nix"
for d in library include 3rdparty/everest/include 3rdparty/everest/include/everest 3rdparty/everest/include/everest/kremlib; do INC="$INC -I$VROOT/thirdparty/mbedtls/$d"; done
F="-w -Os -fno-asynchronous-unwind-tables -fno-unwind-tables -fwrapv -fno-strict-aliasing -ffunction-sections -fdata-sections -DGC_THREADS=1 -DTHREAD_LOCAL_ALLOC=1 -DGC_BUILTIN_ATOMIC=1 ${GC_DIVISOR:+-DGO2V_GC_DIVISOR=$GC_DIVISOR} $INC"
# HANDLE_FORK: os/exec forks from a multithreaded program and the child
# allocates before execve; without the GC's atfork handlers it can deadlock
[ -f gc.o ] || gcc $F -O2 -DHANDLE_FORK=1 -c $VROOT/thirdparty/libgc/gc.c -o gc.o
if [ "$GSCHED" = 1 ]; then gcc -O2 -w $INC -c $S/gsched.c -o gsched.o; else rm -f gsched.o; fi
# biggest chunk first so it never shares memory with many others
[ -z "$TODO" ] || ls -S $TODO | xargs -P${JOBS:-3} -I{} sh -c "gcc $F -c {} -o \$(basename {} .c).o 2> \$(basename {} .c).err || { echo FAIL {}; head -5 \$(basename {} .c).err; }"
# thirdparty objects and -l libraries from V's #flag lines
OBJS=$(tr -d '"' < $T/cflags | grep -E '\.o$' | grep -v 'out_' | tr '\n' ' ')
LIBS=$(tr -d '"' < $T/cflags | grep -E '^-l' | sort -u | tr '\n' ' ')
# tcc-built thirdparty objects can carry overlapping FDEs: skip eh_frame_hdr.
# -no-pie: a PIE needs ~250k start-up relocations (6 MB .rela.dyn) that touch
# the data pages of every V const/vtable: non-PIE starts faster with 7 MB less RSS.
gcc -no-pie -o $OUT $([ "${STRIP:-1}" = 1 ] && echo -s) $([ "$GSCHED" = 1 ] && echo -Wl,--wrap=select) -Wl,--gc-sections -Wl,--no-eh-frame-hdr out_*.o $(ls gsched.o 2>/dev/null) drop_init.o $OBJS gc.o $LIBS -ldl -lpthread -lm
ls -la $OUT
