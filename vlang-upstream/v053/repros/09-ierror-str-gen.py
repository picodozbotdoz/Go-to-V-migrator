import sys
N=int(sys.argv[1]); STR=len(sys.argv)>2
s=['module main','']
# a chain of N plain structs (the "type graph")
for i in range(N):
    nxt = f'\tnext &P{i+1} = unsafe {{ nil }}\n' if i+1<N else ''
    s.append(f'struct P{i} {{\n\tv int\n{nxt}}}\n')
for i in range(N):
    s.append(f'struct E{i} {{\n\tp P0\n}}\n\nfn (e E{i}) msg() string {{\n\treturn "e{i}"\n}}\n\nfn (e E{i}) code() int {{\n\treturn {i}\n}}\n')
    if STR: s.append(f'fn (e E{i}) str() string {{\n\treturn e.msg()\n}}\n')
s.append('fn pick(i int) IError {')
for i in range(N): s.append(f'\tif i == {i} {{\n\t\treturn E{i}{{}}\n\t}}')
s.append('\treturn none\n}\n\nfn main() {\n\terr := pick(3)\n\tprintln("${err}")\n}')
open(f'e_{N}{"_str" if STR else ""}.v','w').write('\n'.join(s))
