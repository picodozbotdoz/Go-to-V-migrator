#!/usr/bin/env python3
"""c_dce.py IN.c OUT.c: drop C function definitions that nothing reaches.

V's C backend keeps many generated functions that no live code calls (auto
str() functions for every struct reachable from an interface, for one), and
tcc emits every definition it sees. This pass works on V's regular C layout:
a function definition starts at column 0 with a line ending in `) {`
(optionally followed by a comment) and
ends at the next line that is exactly `}`; one-line definitions
(`... f(...) { body }`) count too. Reachability is by identifier:
a function stays when its name appears in any top-level text outside
function bodies (globals, vtables, macros) or in the body of a function
that stays, starting from main. Prototypes do not count as uses. Mentions are conservative, so a function
is only dropped when no kept text names it at all.
"""
import re
import sys

PROTO = re.compile(r'^[A-Za-z_][^=;{]*?\b([A-Za-z_][A-Za-z0-9_]*)\([^;{]*\)\s*;\s*$')
DEF = re.compile(r'^[A-Za-z_][^=;]*?\b([A-Za-z_][A-Za-z0-9_]*)\([^;]*\)\s*\{\s*(/\*.*\*/\s*)?$')
ONELINE = re.compile(r'^[A-Za-z_][^=;{]*?\b([A-Za-z_][A-Za-z0-9_]*)\([^;{]*\)\s*\{(.*)\}\s*$')
IDENT = re.compile(r'[A-Za-z_][A-Za-z0-9_]*')


def main():
    src, dst = sys.argv[1], sys.argv[2]
    with open(src, errors='surrogateescape') as f:
        lines = f.readlines()
    funcs = {}  # name -> list of (start, end) line ranges (end inclusive)
    in_body = [False] * len(lines)
    roots = set()
    i, n = 0, len(lines)
    while i < n:
        line = lines[i]
        m = DEF.match(line) if line[:1] not in ' \t#/}' else None
        o = ONELINE.match(line) if not m and line[:1] not in ' \t#/}' else None
        if o:
            funcs.setdefault(o.group(1), []).append((i, i))
            i += 1
            continue
        if m:
            j = i + 1
            while j < n and lines[j].rstrip('\n') != '}':
                j += 1
            if j < n:
                funcs.setdefault(m.group(1), []).append((i, j))
                for k in range(i, j + 1):
                    in_body[k] = True
                i = j + 1
                continue
        ids = IDENT.findall(line)
        pm = PROTO.match(line) if line[:1] not in ' \t#/' else None
        if pm:
            # a prototype does not keep its own function alive
            ids = [x for x in ids if x != pm.group(1)]
        roots.update(ids)
        i += 1
    roots.add('main')
    keep = set()
    work = [r for r in roots if r in funcs]
    while work:
        name = work.pop()
        if name in keep:
            continue
        keep.add(name)
        for s, e in funcs[name]:
            for k in range(s + 1 if e > s else s, e + 1):
                text = lines[k] if e > s else lines[k].split('{', 1)[1]
                for ident in IDENT.findall(text):
                    if ident in funcs and ident not in keep:
                        work.append(ident)
    drop = [False] * n
    dropped = 0
    for name, ranges in funcs.items():
        if name in keep:
            continue
        dropped += 1
        for s, e in ranges:
            for k in range(s, e + 1):
                drop[k] = True
    with open(dst, 'w', errors='surrogateescape') as f:
        for k, line in enumerate(lines):
            if not drop[k]:
                f.write(line)
    print(f'c_dce: {len(funcs)} functions, kept {len(keep)}, dropped {dropped}', file=sys.stderr)


if __name__ == '__main__':
    main()
