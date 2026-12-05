import sys,re
# mark huge functions (reflect/init registration) optimize("O0"): gcc -Os is superlinear on them
for fn in sys.argv[1:]:
    L=open(fn,errors='surrogateescape').readlines(); s=None; marks=[]
    for i,l in enumerate(L):
        if l[:1] not in ' \t#/}' and l.rstrip().endswith(') {'): s=None if l.startswith('__attribute__') else i  # marked already: idempotent
        elif l.rstrip('\n')=='}' and s is not None:
            if i-s>1500: marks.append(s)
            s=None
    for s in marks: L[s]='__attribute__((optimize("O0"))) '+L[s]
    open(fn,'w',errors='surrogateescape').writelines(L); print(fn,len(marks))
