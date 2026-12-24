// Package loan has the rules for lending books.
package loan

import (
	"errors"
	"sync"
	"time"
)

// Period is how long a member can keep a book.
const Period = 21 * 24 * time.Hour

var (
	ErrNotFound = errors.New("loan not found")
	ErrOnLoan   = errors.New("the book is on loan")
	ErrReturned = errors.New("the loan is already returned")
)

// Loan is one book that a member took home.
type Loan struct {
	ID         int
	Book       string
	Member     string
	Due        time.Time
	Returned   bool
	ReturnedAt time.Time
}

// DaysLate counts the days after the due date. A day that has started counts.
func (l Loan) DaysLate(now time.Time) int {
	end := now
	if l.Returned && !l.ReturnedAt.IsZero() {
		end = l.ReturnedAt
	}
	if !end.After(l.Due) {
		return 0
	}
	return int((end.Sub(l.Due)-1)/(24*time.Hour)) + 1
}

// Store keeps the loans.
type Store interface {
	// Add gives the loan its ID.
	Add(l Loan) Loan
	Get(id int) (Loan, bool)
	// Update replaces the loan with the same ID.
	Update(l Loan)
	All() []Loan
}

// Desk lends books and takes them back.
type Desk struct {
	mu    sync.Mutex
	store Store
	now   func() time.Time
}

func NewDesk(store Store, now func() time.Time) *Desk {
	return &Desk{store: store, now: now}
}

// Lend starts a loan. A book can only be in one open loan.
func (d *Desk) Lend(book, member string) (Loan, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	for _, l := range d.store.All() {
		if l.Book == book && !l.Returned {
			return Loan{}, ErrOnLoan
		}
	}
	return d.store.Add(Loan{Book: book, Member: member, Due: d.now().Add(Period)}), nil
}

// Renew moves the due date to a full period from now.
func (d *Desk) Renew(id int) (Loan, error) {
	return d.change(id, func(l *Loan) { l.Due = d.now().Add(Period) })
}

// Return ends a loan.
func (d *Desk) Return(id int) (Loan, error) {
	return d.change(id, func(l *Loan) {
		l.Returned = true
		l.ReturnedAt = d.now()
	})
}

// Loans returns every loan, also the ones that ended.
func (d *Desk) Loans() []Loan {
	return d.store.All()
}

func (d *Desk) change(id int, apply func(*Loan)) (Loan, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	l, ok := d.store.Get(id)
	if !ok {
		return Loan{}, ErrNotFound
	}
	if l.Returned {
		return Loan{}, ErrReturned
	}
	apply(&l)
	d.store.Update(l)
	return l, nil
}
