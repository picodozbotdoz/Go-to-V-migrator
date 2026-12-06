import re,sys
# patch V C-bug shapes gcc rejects (tcc accepts them): &rvalue casts, == on array/struct aliases
for fn in sys.argv[1:]:
    s=open(fn,errors='surrogateescape').read()
    out=[];i=0;pat=re.compile(r'\*\(\(([A-Za-z0-9_]+) \*\)\(&([A-Za-z0-9_]+)\(')
    n=0
    while True:
        m=pat.search(s,i)
        if not m: out.append(s[i:]);break
        # find matching paren of call
        j=m.end();d=1
        while d: 
            c=s[j]; d+= (c=='(')-(c==')'); j+=1
        if s[j:j+2]=='))':
            out.append(s[i:m.start()]); out.append('({ __auto_type _g2v = %s; *((%s *)&_g2v); })'%(s[m.start()+len('*(('+m.group(1)+' *)(&'):j],m.group(1))); i=j+2;n+=1
        else:
            out.append(s[i:m.end()]); i=m.end()
    s=''.join(out)
    s2,k=re.subn(r'(_alias_eq\(([A-Za-z0-9_]+) a, \2 b\) \{\n\treturn) a == b;',r'\1 memcmp(&a, &b, sizeof(a)) == 0;',s)
    # V generic bug: go2v.new_cell[T] for some struct T (seen with mcp/hooks
    # request types) emits `_t2->v = /* autoref */&v;` though the field is T
    s2,c=re.subn(r'(go2v__new_cell_T_[A-Za-z0-9_]+\(([A-Za-z0-9_]+) v\) \{\n[^\n]*\n\t_t2->v = )/\* autoref \*/&v;',r'\1v;',s2)
    # V cgen state leak (whole-program only; not reproducible in isolation):
    # `xs[i][k] = v` on [][N]T sometimes comes out as `(...)[k](v) });`
    s2,e=re.subn(r'(\(\*\(Array_fixed_[A-Za-z0-9_]+\*\)builtin__array_get\([^;\n]*?\)\)\[[^\]\n]+\])\((.*)\) \}\);\n',r'\1 = \2;\n',s2)
    open(fn,'w',errors='surrogateescape').write(s2); print(fn,n,k,c,e)
