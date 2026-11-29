package main

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

type TokenKind int

const (
	NUM TokenKind = iota
	OP
	LPAREN
	RPAREN
	EOF
)

type Token struct {
	Kind TokenKind
	Text string
	Pos  int
}

func (k TokenKind) String() string {
	switch k {
	case NUM:
		return "NUM"
	case OP:
		return "OP"
	case LPAREN:
		return "("
	case RPAREN:
		return ")"
	}
	return "EOF"
}

func tokenize(src string) ([]Token, error) {
	var toks []Token
	i := 0
	for i < len(src) {
		c := src[i]
		switch {
		case c == ' ':
			i++
		case c >= '0' && c <= '9' || c == '.':
			start := i
			for i < len(src) && (src[i] >= '0' && src[i] <= '9' || src[i] == '.') {
				i++
			}
			toks = append(toks, Token{NUM, src[start:i], start})
		case strings.ContainsRune("+-*/", rune(c)):
			toks = append(toks, Token{OP, string(c), i})
			i++
		case c == '(':
			toks = append(toks, Token{LPAREN, "(", i})
			i++
		case c == ')':
			toks = append(toks, Token{RPAREN, ")", i})
			i++
		default:
			return nil, fmt.Errorf("unexpected %q at %d", string(c), i)
		}
	}
	toks = append(toks, Token{Kind: EOF, Pos: len(src)})
	return toks, nil
}

type Parser struct {
	toks []Token
	pos  int
}

var ErrDivZero = errors.New("division by zero")

func (p *Parser) peek() Token { return p.toks[p.pos] }

func (p *Parser) next() Token {
	t := p.toks[p.pos]
	p.pos++
	return t
}

func (p *Parser) expr() (float64, error) {
	left, err := p.term()
	if err != nil {
		return 0, err
	}
	for p.peek().Kind == OP && (p.peek().Text == "+" || p.peek().Text == "-") {
		op := p.next().Text
		right, err := p.term()
		if err != nil {
			return 0, err
		}
		if op == "+" {
			left += right
		} else {
			left -= right
		}
	}
	return left, nil
}

func (p *Parser) term() (float64, error) {
	left, err := p.factor()
	if err != nil {
		return 0, err
	}
	for p.peek().Kind == OP && (p.peek().Text == "*" || p.peek().Text == "/") {
		op := p.next().Text
		right, err := p.factor()
		if err != nil {
			return 0, err
		}
		if op == "*" {
			left *= right
		} else {
			if right == 0 {
				return 0, ErrDivZero
			}
			left /= right
		}
	}
	return left, nil
}

func (p *Parser) factor() (float64, error) {
	t := p.next()
	switch t.Kind {
	case NUM:
		v, err := strconv.ParseFloat(t.Text, 64)
		if err != nil {
			return 0, fmt.Errorf("bad number %s", t.Text)
		}
		return v, nil
	case LPAREN:
		v, err := p.expr()
		if err != nil {
			return 0, err
		}
		if p.next().Kind != RPAREN {
			return 0, errors.New("expected )")
		}
		return v, nil
	case OP:
		if t.Text == "-" {
			v, err := p.factor()
			return -v, err
		}
	}
	return 0, fmt.Errorf("unexpected token %v at %d", t.Kind, t.Pos)
}

func eval(src string) (float64, error) {
	toks, err := tokenize(src)
	if err != nil {
		return 0, err
	}
	p := &Parser{toks: toks}
	v, err := p.expr()
	if err != nil {
		return 0, err
	}
	if p.peek().Kind != EOF {
		return 0, fmt.Errorf("trailing input at %d", p.peek().Pos)
	}
	return v, nil
}

func main() {
	for _, src := range []string{"1 + 2 * 3", "(1 + 2) * 3", "10 / 4", "-3 + 5", "2 * (3 + 4) - 1", "1 / 0", "2 $ 3", "(1 + 2", "1 2", "3.5 * 2"} {
		v, err := eval(src)
		if err != nil {
			fmt.Printf("%-16s error: %v\n", src, err)
			continue
		}
		fmt.Printf("%-16s = %v\n", src, v)
	}
	toks, _ := tokenize("(1+2)")
	for _, t := range toks {
		fmt.Print(t.Kind, " ")
	}
	fmt.Println()
}
