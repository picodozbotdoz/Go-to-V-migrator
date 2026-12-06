#!/usr/bin/env python3
"""fnalias.py out.h out_*.c: make multi-return structs that differ only in
how a fn type is spelled one C type, and give PMap
method instances V never emitted the name of their same-signature twin.

V 0.5.2 names a generic instance's fn-typed result either by its alias
(go_context__CancelFunc) or as anon_fn_, so one function returns
multi_return_X_go_context__CancelFunc where its caller expects
multi_return_X_anon_fn_ (gcc: incompatible types). Both fn typedefs have
the same signature, so the structs are layout-identical: every struct of a
class of such structs is renamed to the class's first definition in out.h
(also inside derived names such as _result_multi_return_..), and the then
repeated struct bodies are dropped.

V also emits the methods of go2v.PMap[K, F] once per fn signature: with
PMap[u64, CancelFunc] and PMap[u64, Go2vFnFn] (both `fn ()`) only one
instance's methods exist and the other's calls are undeclared. Those get a
#define to the emitted twin (same layout; the pointer types differ, which
gcc 13 only warns about). Idempotent."""
import re, sys

hdr, srcs = sys.argv[1], sys.argv[2:]
h = open(hdr, errors='surrogateescape').read()

# fn typedefs: name -> normalized signature
fnsig = {}
for m in re.finditer(r'^typedef ([^;()\n]+?)\s*\(\*([A-Za-z0-9_]+)\)\s*\(([^;\n]*)\);$', h, re.M):
    fnsig[m.group(2)] = 'FN:' + re.sub(r'\s+', ' ', m.group(1).strip() + '(' + m.group(3) + ')')

def norm(t):
    t = t.strip()
    return fnsig.get(t, t)

structs = []  # (pos, name, normalized field tuple)
for m in re.finditer(r'^struct (multi_return_[A-Za-z0-9_]+) \{\n((?:\t[^\n]*\n)*?)\};$', h, re.M):
    fields = []
    for l in m.group(2).split('\n'):
        l = l.strip()
        if not l:
            continue
        fm = re.match(r'^(.*\S)\s+arg\d+;$', l)
        if not fm:
            fields = None
            break
        fields.append(norm(fm.group(1)))
    if fields is not None:
        structs.append((m.start(), m.group(1), tuple(fields)))

classes = {}
for pos, name, f in structs:
    if any(x.startswith('FN:') for x in f):
        classes.setdefault(f, []).append((pos, name))
ren = {}
for f, ms in classes.items():
    if len(ms) > 1:
        ms.sort()
        for _, n in ms[1:]:
            ren[n] = ms[0][1]

def pmap_twins(h, srcs):
    decl = set(re.findall(r'\b(go2v__PMap_T_\w+)\(', h))
    decl |= set(re.findall(r'^#define (go2v__PMap_T_\w+) ', h, re.M))
    structs = sorted(set(re.findall(r'^typedef struct (go2v__PMap_T_\w+) ', h, re.M)), key=len, reverse=True)
    used = set()
    for fn in srcs:
        used |= set(re.findall(r'\b(go2v__PMap_T_\w+)\(', open(fn, errors='surrogateescape').read()))
    defs = []
    for u in sorted(used - decl):
        p = next((q for q in structs if u.startswith(q + '_')), None)
        if p is None:
            continue
        rest = u[len(p) + 1:]
        cands = [q + '_' + rest for q in structs if q != p and q + '_' + rest in decl]
        if len(cands) == 1:
            defs.append('#define %s %s' % (u, cands[0]))
    return defs

if not ren:
    defs = pmap_twins(h, srcs)
    if defs:
        open(hdr, 'a', errors='surrogateescape').write('\n' + '\n'.join(defs) + '\n')
    print('fnalias: 0 structs,', len(defs), 'pmap twins')
    sys.exit(0)

pat = re.compile(r'\b(\w*?)(' + '|'.join(sorted(map(re.escape, ren), key=len, reverse=True)) + r')\b')
def sub(s):
    return pat.sub(lambda m: m.group(1) + ren[m.group(2)], s)

def dedup_bodies(s):
    # drop a struct body defined a second time (identical after renaming)
    seen, out, i = set(), [], 0
    for m in re.finditer(r'^struct ([A-Za-z0-9_]+) \{\n(?:[^\n]*\n)*?\};\n', s, re.M):
        nm = m.group(1)
        if nm in seen:
            out.append(s[i:m.start()])
            i = m.end()
        else:
            seen.add(nm)
    out.append(s[i:])
    return ''.join(out)

h2 = dedup_bodies(sub(h))
open(hdr, 'w', errors='surrogateescape').write(h2)
n = 0
for fn in srcs:
    s = open(fn, errors='surrogateescape').read()
    s2 = sub(s)
    if s2 != s:
        n += 1
        open(fn, 'w', errors='surrogateescape').write(s2)
defs = pmap_twins(h2, srcs)
if defs:
    open(hdr, 'a', errors='surrogateescape').write('\n' + '\n'.join(defs) + '\n')
print('fnalias:', len(ren), 'structs,', n, 'files,', len(defs), 'pmap twins')
