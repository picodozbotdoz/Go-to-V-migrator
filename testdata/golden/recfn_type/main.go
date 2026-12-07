// Self-returning func types (state machines: toml lexer, ssh_config
// parser). V rejects an alias that names itself.
package main

import "fmt"

type lexer struct {
	input string
	pos   int
	out   []string
}

type stateFn func(*lexer) stateFn

func lexText(l *lexer) stateFn {
	if l.pos >= len(l.input) {
		return nil
	}
	if l.input[l.pos] == '#' {
		return lexHash
	}
	l.out = append(l.out, "t:"+string(l.input[l.pos]))
	l.pos++
	return lexText
}

func lexHash(l *lexer) stateFn {
	l.out = append(l.out, "hash")
	l.pos++
	return lexText
}

type parserFn func() parserFn

type machine struct {
	n     int
	state stateFn
}

func main() {
	l := &lexer{input: "ab#c"}
	for st := stateFn(lexText); st != nil; {
		st = st(l)
	}
	fmt.Println(l.out)
	m := &machine{state: lexText}
	fmt.Println(m.state != nil, m.n)
	var count int
	var p parserFn
	p = func() parserFn {
		count++
		if count < 3 {
			return p
		}
		return nil
	}
	for f := p; f != nil; f = f() {
	}
	fmt.Println(count)
	sp := &sshParser{toks: []string{"Host", "x", "Port", "22"}}
	for st := sp.parseStart; st != nil; {
		st = st()
	}
	fmt.Println(sp.out)
}

type sshParserStateFn func() sshParserStateFn

type sshParser struct {
	toks []string
	i    int
	out  []string
}

func (p *sshParser) parseStart() sshParserStateFn {
	if p.i >= len(p.toks) {
		return nil
	}
	p.out = append(p.out, "key="+p.toks[p.i])
	p.i++
	return p.parseValue
}

func (p *sshParser) parseValue() sshParserStateFn {
	p.out = append(p.out, "val="+p.toks[p.i])
	p.i++
	return p.parseStart
}
