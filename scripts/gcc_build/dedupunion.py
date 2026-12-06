#!/usr/bin/env python3
"""dedupunion.py out.h: drop repeated members inside the anonymous unions of
V interface structs. V 0.5.2 can register one implementer twice (seen with
generic instances over mcp.Params types), which gcc rejects as a duplicate
member; the pointer members are identical, so one copy is enough."""
import sys

p = sys.argv[1]
lines = open(p).read().split('\n')
out, seen, depth = [], None, 0
for l in lines:
    s = l.strip()
    if s == 'union {':
        seen = set()
    elif seen is not None and s.startswith('}'):
        seen = None
    elif seen is not None and s.endswith(';'):
        if s in seen:
            continue
        seen.add(s)
    out.append(l)
open(p, 'w').write('\n'.join(out))
