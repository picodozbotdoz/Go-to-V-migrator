import re,sys
# patch V C-bug shapes gcc rejects (tcc accepts them): &rvalue casts, == on array/struct aliases
import os
_h=os.path.join(os.path.dirname(sys.argv[1]) if len(sys.argv)>1 else '.','out.h')
ifaces=set(re.findall(r'\bv_typeof_interface_(\w+)\(',open(_h,errors='replace').read())) if os.path.exists(_h) else set()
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
    # `xs[i][k] = v` / `m[k] = v` sometimes come out as `(*(T*)get(..))[k]v });`
    def leakfix(m):
        ind,line=m.group(1),m.group(2)
        d=0
        for j,ch in enumerate(line):
            d+= (ch=='(')-(ch==')')
            if d==0: break
        j+=1
        if line[j:j+1]=='[':
            k=line.find(']',j)
            if k<0: return m.group(0)
            j=k+1
        rest=line[j:].lstrip(' ')
        if not rest or rest.startswith('=') or not re.match(r'[A-Za-z_(*&]',rest): return m.group(0)
        return ind+line[:j]+' = '+rest+';'
    s2,e=re.subn(r'^(\s*)(\(\*\([A-Za-z0-9_]+\*+\)builtin__(?:array_get|map_get_and_set)\(.*) \}\);$',leakfix,s2,flags=re.M)
    # same leak on a field's fixed array: `d->f[i]go2v__non_nil_T_X(...) });`
    s2,e5=re.subn(r'^(\s*)([A-Za-z_]\w*(?:(?:->|\.)\w+)*\[[^\[\]\n]*\])([A-Za-z_]\w*\(.*\)) \}\);$',r'\1\2 = \3;',s2,flags=re.M)
    e+=e5
    # C arrays cannot be initialized from an array lvalue (fixed-array map
    # values): `T v = *(T*)x;` -> memcpy
    s2,e2=re.subn(r'^(\s*)((?:[A-Za-z0-9_]+__)?(?:Go2vFixT_|Array_fixed_)[A-Za-z0-9_]+) ([A-Za-z0-9_]+) = (\(?\*\(\2\*\).*);$',r'\1\2 \3; memcpy(&\3, &(\4), sizeof(\3));',s2,flags=re.M)
    # V types a generic fn's argument by its first interface instance and
    # casts it: I_WordPart_as_I_ArithmExpr(cell_of_ArithmExpr->v)
    s2,e3=re.subn(r'\bI_\w+?_as_I_(\w+)\((\(\(\(go2v__Cell_T_\1\*\)\(\w+\)\)\)->v)\)',r'\2',s2)
    # V generic bug (whole-program state leak): x.type_name()/type_idx() in a
    # generic go2v helper over interface I reads another interface's table:
    # `v_typeof_interface_WordPart( (x)._typ )` inside fn(go_reflect__Type x).
    # iface_id then took every &RType for a Go2vPtrBox and collided PMap keys.
    def fixtn(m):
        ty,body=m.group(1),m.group(2)
        if ty not in ifaces: return m.group(0)
        return m.group(0)[:len(m.group(0))-len(body)]+re.sub(r'\bv_typeof_interface_(idx_)?\w+\( \(x\)\._typ',lambda q:'v_typeof_interface_%s%s( (x)._typ'%(q.group(1) or '',ty),body)
    s2,e4=re.subn(r'^\S[^\n]* go2v__\w+\((\w+) x\) \{\n((?:(?!\}\n)[^\n]*\n|\}\S[^\n]*\n)*?)(?=\}\n)',fixtn,s2,flags=re.M)
    open(fn,'w',errors='surrogateescape').write(s2); print(fn,n,k,c,e,e2,e3,e4)
