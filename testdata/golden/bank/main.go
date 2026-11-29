package main

import (
	"fmt"
	"sort"
	"strings"
)

type InsufficientFunds struct {
	Need, Have int
}

func (e InsufficientFunds) Error() string {
	return fmt.Sprintf("insufficient funds: need %d, have %d", e.Need, e.Have)
}

type Account struct {
	ID      string
	Owner   string
	Balance int
	History []string
}

func (a *Account) Deposit(n int) error {
	if n <= 0 {
		return fmt.Errorf("invalid amount %d", n)
	}
	a.Balance += n
	a.History = append(a.History, fmt.Sprintf("+%d", n))
	return nil
}

func (a *Account) Withdraw(n int) error {
	if n > a.Balance {
		return InsufficientFunds{n, a.Balance}
	}
	a.Balance -= n
	a.History = append(a.History, fmt.Sprintf("-%d", n))
	return nil
}

type Bank struct {
	accounts map[string]*Account
	log      []string
}

func NewBank() *Bank {
	return &Bank{accounts: make(map[string]*Account)}
}

func (b *Bank) Open(id, owner string) *Account {
	acc := &Account{ID: id, Owner: owner}
	b.accounts[id] = acc
	b.log = append(b.log, "open "+id)
	return acc
}

func (b *Bank) Get(id string) (*Account, error) {
	acc, ok := b.accounts[id]
	if !ok {
		return nil, fmt.Errorf("no account %q", id)
	}
	return acc, nil
}

func (b *Bank) Transfer(from, to string, n int) error {
	src, err := b.Get(from)
	if err != nil {
		return err
	}
	dst, err := b.Get(to)
	if err != nil {
		return err
	}
	if err := src.Withdraw(n); err != nil {
		return fmt.Errorf("transfer %s->%s: %v", from, to, err)
	}
	if err := dst.Deposit(n); err != nil {
		return err
	}
	b.log = append(b.log, fmt.Sprintf("transfer %d %s->%s", n, from, to))
	return nil
}

func (b *Bank) Report() string {
	ids := make([]string, 0, len(b.accounts))
	for id := range b.accounts {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	var sb strings.Builder
	for _, id := range ids {
		a := b.accounts[id]
		sb.WriteString(fmt.Sprintf("%s(%s): %d [%s]\n", a.ID, a.Owner, a.Balance, strings.Join(a.History, " ")))
	}
	return sb.String()
}

func main() {
	bank := NewBank()
	bank.Open("a1", "alice").Deposit(100)
	bank.Open("b2", "bob")
	errs := 0
	steps := []struct {
		from, to string
		amt      int
	}{{"a1", "b2", 30}, {"b2", "a1", 50}, {"a1", "zz", 1}, {"b2", "a1", 10}, {"a1", "b2", -5}}
	for _, s := range steps {
		if err := bank.Transfer(s.from, s.to, s.amt); err != nil {
			fmt.Println("error:", err)
			errs++
		}
	}
	fmt.Print(bank.Report())
	fmt.Println(errs, len(bank.log), bank.log)
	acc, _ := bank.Get("a1")
	err := acc.Withdraw(1000)
	if fe, ok := err.(InsufficientFunds); ok {
		fmt.Println("short by", fe.Need-fe.Have)
	}
}
