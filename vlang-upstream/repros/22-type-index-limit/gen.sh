#!/bin/sh
# Writes main.v with 66000 struct declarations (V 0.5.2 panics at 65535 types).
cd "$(dirname "$0")"
i=0
: > main.v
while [ $i -lt 66000 ]; do echo "struct Sx$i { a int }" >> main.v; i=$((i+1)); done
printf 'fn main() {\n\tprintln(Sx65999{a: 1}.a)\n}\n' >> main.v
