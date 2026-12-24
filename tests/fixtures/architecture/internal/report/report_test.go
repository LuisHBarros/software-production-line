package report

import (
	"net/http/httptest"
	"testing"
	"time"

	"example.com/library/internal/loan"
	"example.com/library/internal/memstore"
)

func TestOverdue(t *testing.T) {
	now := time.Date(2025, 3, 3, 10, 0, 0, 0, time.UTC)
	store := memstore.New()
	store.Add(loan.Loan{Book: "dune", Member: "ana", Due: now.Add(-48 * time.Hour)})
	store.Add(loan.Loan{Book: "emma", Member: "ben", Due: now.Add(time.Hour)})
	store.Add(loan.Loan{Book: "ulysses", Member: "eva", Due: now.Add(-time.Hour)})

	w := httptest.NewRecorder()
	Overdue(store, func() time.Time { return now }).ServeHTTP(w, httptest.NewRequest("GET", "/overdue", nil))
	want := "1\tdune\tana\t2\n3\tulysses\teva\t1\n"
	if got := w.Body.String(); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
