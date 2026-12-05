import sys, re
# V lowers x.type_idx() and type names of an interface value to functions
# that test every implementer in turn (`if (sidx == _I_T_index) return N;`):
# for go2v.Any in picoclaw that is ~9700 compares per type switch arm, the
# top CPU hotspot of the gateway. Rewrite each such chain as a table lookup.
HEAD = re.compile(r'^(?:__attribute__\(\(optimize\("O0"\)\)\) )?(u32|char \*) (v_typeof_interface(?:_idx)?_\w+)\(u32 sidx\) \{$')
ARM = re.compile(r'^\tif \(sidx == (\w+)\) return (.+);$')
RET = re.compile(r'^\treturn (.+);$')
for fn in sys.argv[1:]:
    L = open(fn, errors='surrogateescape').read().split('\n'); out = []; i = 0; n = 0
    while i < len(L):
        m = HEAD.match(L[i])
        if m:
            arms = []; j = i + 1
            while j < len(L) and ARM.match(L[j]): arms.append(ARM.match(L[j]).groups()); j += 1
            r = RET.match(L[j]) if j < len(L) else None
            if len(arms) >= 16 and r and L[j + 1] == '}':
                # the table uses 0/NULL for "no arm": an arm returning one would
                # silently fall through to the default, so refuse to rewrite
                if any(v in ('0', 'NULL', '((char*)0)') for _, v in arms):
                    sys.exit(f'typeidx.py: {m.group(2)} has an arm returning 0/NULL; cannot tabulate')
                ty, name = m.groups()
                out.append(f'{ty} {name}(u32 sidx) {{')
                out.append(f'\tstatic {"const u32" if ty == "u32" else "char * const"} tab[] = {{')
                seen = set()  # the first matching arm wins, as in the chain
                for k, v in arms:
                    if k not in seen:
                        seen.add(k); out.append(f'\t\t[{k}] = {v},')
                out.append('\t};')
                out.append(f'\tif (sidx < sizeof(tab) / sizeof(tab[0]) && tab[sidx]) return tab[sidx];')
                out.append(f'\treturn {r.group(1)};'); out.append('}')
                i = j + 2; n += 1; continue
        out.append(L[i]); i += 1
    open(fn, 'w', errors='surrogateescape').write('\n'.join(out)); print(fn, 'tables', n)
