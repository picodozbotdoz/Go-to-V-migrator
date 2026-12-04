# measure.py N CMD... : run CMD N times (stdout/stderr dropped); print the
# median and min wall time in ms, the median CPU time (user+sys) in ms and
# the max peak RSS in MB (ru_maxrss).
import os, subprocess, sys, time, statistics
n = int(sys.argv[1]); cmd = sys.argv[2:]
walls, cpus, rss = [], [], 0
for _ in range(n):
    t = time.perf_counter()
    p = subprocess.Popen(cmd, stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    _, st, ru = os.wait4(p.pid, 0)
    walls.append((time.perf_counter() - t) * 1000)
    cpus.append((ru.ru_utime + ru.ru_stime) * 1000)
    rss = max(rss, ru.ru_maxrss)
    if os.waitstatus_to_exitcode(st) != 0:
        print('rc', os.waitstatus_to_exitcode(st), file=sys.stderr)
print(f'median_ms={statistics.median(walls):.1f} min_ms={min(walls):.1f} cpu_ms={statistics.median(cpus):.1f} peak_rss_mb={rss/1024:.1f}')
