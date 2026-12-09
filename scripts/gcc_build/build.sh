#!/bin/bash
# build.sh SRC_DIR OUT_BIN : build a large go2v output with gcc -Os instead of
# tcc. One gcc run over the whole C file runs out of memory, so V 0.5.3 splits
# the C with -parallel-cc (VJOBS*4 units: V's own header plus unit_N.c), a
# stub compiler (fakecc) copies the units out instead of compiling them and
# records V's link line, and this script patches and compiles the units, then
# links with --gc-sections. V only splits when the program's native C
# headers are "safe" (angle-bracket includes, no static storage): go2v's
# shims keep to that (gcclo.c, go2v.os_random).
# Env: RESUME=1 (keep the C units of the last run and compile the units whose
# text changed or that have no .o yet),
# DROP_INIT=1 (long-running servers: release the init-only code pages after
# startup, see drop_init.c; off by default), V (default v), VJOBS (4),
# GC_INITIAL_HEAP_SIZE (10 GB; lower it on machines with 16 GB RAM), JOBS
# (parallel gcc, 3; each needs ~3-10 GB),
# STRIP (1: drop the symbol table; 0 keeps it for gdb and panic backtraces),
# GC_DIVISOR (Boehm free-space divisor baked into main; go2v_gc.h sets 2, V's
# default is 1).
# GSCHED (1, the default on x86-64: M:N goroutines, go2v's gsched.c; 0: one OS
# thread per goroutine).
# No unwind tables: V code does not unwind (saves ~18 MB).
set -e
S=$(cd "$(dirname "$0")" && pwd); SRC=$(cd "$1" && pwd); OUT=$(realpath -m "$2")
GSCHED=${GSCHED:-1}
V=${V:-v}
T=${WORK:-/tmp/gcc_build}; mkdir -p $T/c
if [ "$RESUME" != 1 ]; then rm -f $T/c/unit_* $T/c/v3_parallel_cc_*.h $T/link.args $T/unit.flags
cat > $T/fakecc <<EOS
#!/bin/bash
# V's thirdparty objects: compile with gcc. Program units: copy them to
# $T/c and hand V an empty object. The link: record it and fail (V then
# stops). A monolithic fallback compile (src.c) is refused.
src=; obj=; c=0; prev=
for a in "\$@"; do
  case "\$a" in -c) c=1;; esac
  [ "\$prev" = -o ] && obj="\$a"
  case "\$a" in */unit_*.c) src="\$a";; */src.c|src.c) exit 1;; esac
  prev="\$a"
done
if [ -n "\$src" ]; then
  cp "\$src" $T/c/; cp -n \$(dirname "\$src")/v3_parallel_cc_*.h $T/c/ 2>/dev/null || true
  [ -f $T/unit.flags ] || printf '%s\\n' "\$@" | grep -v -e unit_ -e '^-c\$' -e '^-o\$' > $T/unit.flags
  exec gcc -c -x c /dev/null -o "\$obj"
fi
if [ \$c = 0 ] && printf '%s\\n' "\$@" | grep -q 'unit_0\.o'; then printf '%s\\n' "\$@" > $T/link.args; exit 1; fi
exec gcc "\$@"
EOS
chmod +x $T/fakecc
(ulimit -s unlimited; cd $SRC && VJOBS=${VJOBS:-4} GC_INITIAL_HEAP_SIZE=${GC_INITIAL_HEAP_SIZE:-10000000000} \
  $V -enable-globals -w -no-memory-limit $([ "$GSCHED" = 1 ] || echo -d go2v_no_gsched) -parallel-cc -cc $T/fakecc -o $T/unused . ) || true
ls $T/link.args >/dev/null
fi
cd $T/c
# a unit edited by hand since its object was built is stale
for f in unit_*.c; do [ ! -f ${f%.c}.o ] || [ ! $f -nt ${f%.c}.o ] || rm -f ${f%.c}.o; done
# gcc gives empty structs size 0 (V maps with struct{} values then realloc 0
# bytes and panic); use the one-byte pad that the tcc build has
for f in v3_parallel_cc_*.h unit_0.c; do
  grep -q '^#define E_STRUCT_DECL$' $f || continue
  sed -i -E 's/^#define E_STRUCT_DECL$/#define E_STRUCT_DECL unsigned char _dummy_pad/; s/^#define E_STRUCT$/#define E_STRUCT 0/' $f
  [ $f = unit_0.c ] && rm -f unit_0.o || rm -f unit_*.o
done
# DROP_INIT=1: drop the init-only code pages after _vinit (drop_init.c). The
# GC heap pre-size before the inits is go2v's own init (go2v.v)
for f in $(grep -lP '^\t_vinit\(\);$' unit_*.c); do
  grep -q go2v_drop_init_text $f && continue
  sed -i 's/^\t_vinit();$/\t_vinit();\n\t{ extern void go2v_drop_init_text(void); go2v_drop_init_text(); }/' $f; rm -f ${f%.c}.o
done
gcc -O2 -DGO2V_DROP_INIT=${DROP_INIT:-0} -c $S/drop_init.c -o drop_init.o
TODO=$(for f in unit_*.c; do [ -f ${f%.c}.o ] || echo $f; done)
UF=$(grep -v -e '^-O' -e '^-g$' $T/unit.flags | tr '\n' ' ')
F="$UF -w -Os -fno-asynchronous-unwind-tables -fno-unwind-tables -fwrapv -fno-strict-aliasing -ffunction-sections -fdata-sections ${GC_DIVISOR:+-DGO2V_GC_DIVISOR=$GC_DIVISOR}"
# biggest unit first so it never shares memory with many others
[ -z "$TODO" ] || ls -S $TODO | xargs -P${JOBS:-3} -I{} sh -c "gcc $F -c {} -o \$(basename {} .c).o 2> \$(basename {} .c).err || { echo FAIL {}; head -5 \$(basename {} .c).err; }"
# V's link line minus its output, unit objects and compile-only flags
LINK=$(awk 'skip{skip=0;next} /^-I$/||/^-o$/{skip=1;next} /^unit_[0-9]+\.o$/||/^-D/||/^-I/||/^-std/||/^-W/||/^-w$/||/^-f/{next} {print}' $T/link.args | tr '\n' ' ')
# -no-pie: a PIE needs ~250k start-up relocations (6 MB .rela.dyn) that touch
# the data pages of every V const/vtable: non-PIE starts faster with 7 MB less RSS.
gcc -no-pie -o $OUT $([ "${STRIP:-1}" = 1 ] && echo -s) -Wl,--gc-sections -Wl,--no-eh-frame-hdr unit_*.o drop_init.o $LINK -ldl -lpthread -lm
ls -la $OUT
