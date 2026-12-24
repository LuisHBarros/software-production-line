package memstore

import (
	"testing"

	"example.com/library/internal/loan"
)

func TestStore(t *testing.T) {
	s := New()
	l := s.Add(loan.Loan{Book: "dune", Member: "ana"})
	s.Add(loan.Loan{Book: "emma", Member: "ben"})

	l.Member = "eva"
	s.Update(l)
	if got, ok := s.Get(l.ID); !ok || got != l {
		t.Errorf("Get(%d) = %v, %v, want %v", l.ID, got, ok, l)
	}
	if _, ok := s.Get(99); ok {
		t.Error("Get(99) found a loan")
	}
	if got := len(s.All()); got != 2 {
		t.Errorf("%d loans, want 2", got)
	}
}
