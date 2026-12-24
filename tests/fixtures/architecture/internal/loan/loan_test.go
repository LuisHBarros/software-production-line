package loan_test

import (
	"errors"
	"testing"
	"time"

	"example.com/library/internal/loan"
	"example.com/library/internal/memstore"
)

var monday = time.Date(2025, 3, 3, 10, 0, 0, 0, time.UTC)

func newDesk(now *time.Time) *loan.Desk {
	return loan.NewDesk(memstore.New(), func() time.Time { return *now })
}

func TestABookIsLentOnce(t *testing.T) {
	now := monday
	desk := newDesk(&now)
	first, err := desk.Lend("dune", "ana")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := desk.Lend("dune", "ben"); !errors.Is(err, loan.ErrOnLoan) {
		t.Errorf("second Lend: %v, want ErrOnLoan", err)
	}
	if _, err := desk.Return(first.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.Lend("dune", "ben"); err != nil {
		t.Errorf("Lend after Return: %v", err)
	}
}

func TestRenewMovesTheDueDate(t *testing.T) {
	now := monday
	desk := newDesk(&now)
	l, _ := desk.Lend("dune", "ana")
	now = now.Add(48 * time.Hour)
	l, err := desk.Renew(l.ID)
	if err != nil {
		t.Fatal(err)
	}
	if want := now.Add(loan.Period); !l.Due.Equal(want) {
		t.Errorf("due %v, want %v", l.Due, want)
	}
}

func TestAnEndedLoanDoesNotChange(t *testing.T) {
	now := monday
	desk := newDesk(&now)
	l, _ := desk.Lend("dune", "ana")
	if _, err := desk.Return(l.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := desk.Return(l.ID); !errors.Is(err, loan.ErrReturned) {
		t.Errorf("second Return: %v, want ErrReturned", err)
	}
	if _, err := desk.Renew(l.ID); !errors.Is(err, loan.ErrReturned) {
		t.Errorf("Renew: %v, want ErrReturned", err)
	}
	if _, err := desk.Return(99); !errors.Is(err, loan.ErrNotFound) {
		t.Errorf("unknown loan: %v, want ErrNotFound", err)
	}
}

func TestDaysLate(t *testing.T) {
	for _, tt := range []struct {
		name string
		loan loan.Loan
		now  time.Time
		want int
	}{
		{"on time", loan.Loan{Due: monday}, monday, 0},
		{"one hour", loan.Loan{Due: monday}, monday.Add(time.Hour), 1},
		{"one day", loan.Loan{Due: monday}, monday.Add(24 * time.Hour), 1},
		{"returned", loan.Loan{Due: monday, Returned: true, ReturnedAt: monday.Add(25 * time.Hour)},
			monday.Add(240 * time.Hour), 2},
	} {
		if got := tt.loan.DaysLate(tt.now); got != tt.want {
			t.Errorf("%s: %d days, want %d", tt.name, got, tt.want)
		}
	}
}
