// Package memstore keeps the loans in memory.
package memstore

import (
	"sync"

	"example.com/library/internal/loan"
)

// Store is a loan.Store that is safe for concurrent use.
type Store struct {
	mu    sync.Mutex
	last  int
	loans map[int]loan.Loan
}

func New() *Store {
	return &Store{loans: map[int]loan.Loan{}}
}

func (s *Store) Add(l loan.Loan) loan.Loan {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.last++
	l.ID = s.last
	s.loans[l.ID] = l
	return l
}

func (s *Store) Get(id int) (loan.Loan, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.loans[id]
	return l, ok
}

func (s *Store) Update(l loan.Loan) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.loans[l.ID] = l
}

func (s *Store) All() []loan.Loan {
	s.mu.Lock()
	defer s.mu.Unlock()
	loans := make([]loan.Loan, 0, len(s.loans))
	for _, l := range s.loans {
		loans = append(loans, l)
	}
	return loans
}
