// Package ledger keeps what each member owes, in cents.
package ledger

import "sync"

// Ledger is safe for concurrent use.
type Ledger struct {
	mu       sync.Mutex
	balances map[string]int
}

func New() *Ledger {
	return &Ledger{balances: map[string]int{}}
}

// Add changes the balance of a member.
func (l *Ledger) Add(member string, cents int) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.balances[member] += cents
}

func (l *Ledger) Balance(member string) int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.balances[member]
}
