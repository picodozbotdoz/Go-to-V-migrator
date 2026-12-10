import sys
K=int(sys.argv[1]); M=int(sys.argv[2])
s=['module main','']
for j in range(K):
    s.append(f'interface Node{j} {{\n\tm() int\n}}\n')
    for i in range(M):
        f = f'\tnext Node{j+1} = Node{j+1}(N{j+1}x0{{}})\n' if j+1<K else '\tv int\n'
        s.append(f'struct N{j}x{i} {{\n{f}}}\n\nfn (t N{j}x{i}) m() int {{\n\treturn {i}\n}}\n')
s.append('struct Wrap {\n\tv Node0\n}\n')
s.append('fn main() {\n\tmut keep := []voidptr{}')
for j in range(K):
    for i in range(M): s.append(f'\tkeep << voidptr(&Node{j}(N{j}x{i}{{}}))')
s.append('\tw1 := Wrap{Node0(N0x0{})}\n\tw2 := Wrap{Node0(N0x1{})}\n\tprintln(w1 == w2)\n\tprintln(keep.len)\n}')
open(f'eq_{K}.v','w').write('\n'.join(s))
